package tool

import (
	"database/sql"
	"log"
	"sync"
)

var Alarm_document_recipient_cap = 10000

const (
	alarm_document_batch_size = 50
	alarm_document_queue_size = 8
)

type Alarm_document_job struct {
	Sender     string
	Display    string
	Doc_name   string
	Message    string
	Recipients []string
}

var alarm_document_queue = make(chan Alarm_document_job, alarm_document_queue_size)
var alarm_document_worker_once sync.Once
var alarm_document_pending_lock sync.Mutex
var alarm_document_pending = map[string]bool{}

func Start_alarm_document_worker() {
	alarm_document_worker_once.Do(func() {
		go func() {
			for job := range alarm_document_queue {
				job := job
				Run_safe_goroutine("alarm_document_worker", func() {
					defer func() {
						alarm_document_pending_lock.Lock()
						delete(alarm_document_pending, job.Sender+"\x00"+job.Doc_name)
						alarm_document_pending_lock.Unlock()
					}()

					db := DB_shared_connect()
					sent, err := Send_alarm_document_job(db, job)
					DB_close(db)

					if err != nil {
						log.Printf("[ALARM] document notification failed: doc=%q recipients=%d sent=%d: %v",
							job.Doc_name, len(job.Recipients), sent, err)
					} else {
						log.Printf("[ALARM] document notification sent: doc=%q recipients=%d", job.Doc_name, sent)
					}
				})
			}
		}()
	})
}

func Queue_alarm_document_job(job Alarm_document_job) bool {
	key := job.Sender + "\x00" + job.Doc_name

	alarm_document_pending_lock.Lock()
	if alarm_document_pending[key] {
		alarm_document_pending_lock.Unlock()
		return false
	}
	alarm_document_pending[key] = true
	alarm_document_pending_lock.Unlock()

	select {
	case alarm_document_queue <- job:
		return true
	default:
		alarm_document_pending_lock.Lock()
		delete(alarm_document_pending, key)
		alarm_document_pending_lock.Unlock()
		return false
	}
}

func Send_alarm_document_job(db *sql.DB, job Alarm_document_job) (int, error) {
	sent := 0
	for start := 0; start < len(job.Recipients); start += alarm_document_batch_size {
		end := start + alarm_document_batch_size
		if end > len(job.Recipients) {
			end = len(job.Recipients)
		}
		batch := job.Recipients[start:end]

		if err := DB_transaction(db, func(tx *sql.Tx) error {
			for _, target := range batch {
				Send_alarm_as(tx, job.Display, target, job.Message)
			}
			return nil
		}); err != nil {
			return sent, err
		}
		sent += len(batch)
	}
	return sent, nil
}
