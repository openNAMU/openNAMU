package tool

import (
	"database/sql"
	"log"
	"sync"
)

// Alarm_document_recipient_cap is the hard limit for a single document
// notification. It is a variable so tests can lower it without seeding
// thousands of accounts.
var Alarm_document_recipient_cap = 10000

const (
	alarm_document_batch_size = 50
	alarm_document_queue_size = 8
)

// Alarm_document_job is one background document notification.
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

// Start_alarm_document_worker starts the single background sender. It is
// idempotent and is called once at server startup.
func Start_alarm_document_worker() {
	alarm_document_worker_once.Do(func() {
		go func() {
			for job := range alarm_document_queue {
				db := DB_connect()
				sent, err := Send_alarm_document_job(db, job)
				DB_close(db)

				if err != nil {
					log.Printf("[ALARM] document notification failed: doc=%q recipients=%d sent=%d: %v",
						job.Doc_name, len(job.Recipients), sent, err)
				} else {
					log.Printf("[ALARM] document notification sent: doc=%q recipients=%d", job.Doc_name, sent)
				}

				alarm_document_pending_lock.Lock()
				delete(alarm_document_pending, job.Sender+"\x00"+job.Doc_name)
				alarm_document_pending_lock.Unlock()
			}
		}()
	})
}

// Queue_alarm_document_job enqueues a job. It returns false when the queue is
// full or an identical sender+document job is already queued or running, so a
// resubmitted confirmation form cannot duplicate the notices.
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

// Send_alarm_document_job inserts the notices in bounded transactions. It is
// exported so tests can exercise the sender without starting the worker.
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
