package tool

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ext_video_check_batch_size     = 10
	ext_video_check_workers        = 2
	ext_video_check_batch_budget   = 60 * time.Second
	ext_video_check_cleanup_limit  = 100
	ext_video_check_response_limit = 8 << 10
	ext_video_check_endpoint       = "https://www.youtube.com/oembed"
	Ext_video_check_key_prefix     = "youtube:"
)

// Ext_video_check_key returns the external check table key for a video ID.
func Ext_video_check_key(video_id string) string {
	return Ext_video_check_key_prefix + video_id
}

// Ext_video_check_video_id returns the video ID stored in a check key.
func Ext_video_check_video_id(key string) (string, bool) {
	if !strings.HasPrefix(key, Ext_video_check_key_prefix) {
		return "", false
	}
	video_id := strings.TrimPrefix(key, Ext_video_check_key_prefix)
	if video_id == "" {
		return "", false
	}
	return video_id, true
}

// Ext_video_check_probe asks YouTube oEmbed whether the video is still
// available. Only a 200 response is treated as alive; unavailable responses
// count as failures toward the existing dead threshold, so a transient change
// does not flip the notice immediately.
func Ext_video_check_probe(ctx context.Context, client *http.Client, video_id string, endpoint string) Ext_host_check_probe_result {
	request_url := endpoint + "?url=" + url.QueryEscape(Youtube_video_url(video_id)) + "&format=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, request_url, nil)
	if err != nil {
		return Ext_host_check_probe_result{Code: "request"}
	}
	req.Header.Set("User-Agent", ext_host_check_user_agent)

	resp, err := client.Do(req)
	if err != nil {
		return Ext_host_check_probe_result{
			Blocked: Ext_host_check_is_blocked(err),
			Code:    Ext_host_check_error_code(err),
		}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, ext_video_check_response_limit))

	if resp.StatusCode == http.StatusOK {
		return Ext_host_check_probe_result{Alive: true, Code: "200"}
	}
	return Ext_host_check_probe_result{Code: strconv.Itoa(resp.StatusCode)}
}

// Ext_video_check_candidates returns video keys that were never checked or were
// last checked more than a day ago.
func Ext_video_check_candidates(db *sql.DB, now time.Time, limit int) ([]string, error) {
	cutoff := now.Add(-ext_host_check_interval).Format(ext_host_check_time_format)
	rows := Query_DB(
		db,
		`select candidate.key from (
			select distinct title as key from back where type = 'external_video' and title != ''
		) candidate
		left join external_host_check c on c.host = candidate.key
		where c.host is null or c.last_checked = '' or c.last_checked < ?
		order by case when c.host is null then 0 else 1 end, coalesce(c.last_checked, '') asc
		limit ?`,
		cutoff,
		limit,
	)
	defer rows.Close()

	keys := []string{}
	for rows.Next() {
		key := ""
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		if _, ok := Ext_video_check_video_id(key); ok {
			keys = append(keys, key)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return keys, nil
}

// Ext_video_check_batch checks at most ext_video_check_batch_size videos and
// stores the result in the shared external check table.
func Ext_video_check_batch(db *sql.DB, client *http.Client, now time.Time) (int, error) {
	keys, err := Ext_video_check_candidates(db, now, ext_video_check_batch_size)
	if err != nil {
		return 0, err
	}
	if len(keys) == 0 {
		return 0, nil
	}

	dead_days := Ext_host_check_dead_days(db)
	ctx, cancel := context.WithTimeout(context.Background(), ext_video_check_batch_budget)
	defer cancel()

	outcomes := make([]ext_host_check_outcome, 0, len(keys))
	var outcomes_lock sync.Mutex
	sem := make(chan struct{}, ext_video_check_workers)
	var wait sync.WaitGroup

	for _, key := range keys {
		video_id, ok := Ext_video_check_video_id(key)
		if !ok {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}

		wait.Add(1)
		go func(key string, video_id string) {
			defer wait.Done()
			defer func() { <-sem }()

			result := Ext_video_check_probe(ctx, client, video_id, ext_video_check_endpoint)
			outcomes_lock.Lock()
			outcomes = append(outcomes, ext_host_check_outcome{host: key, result: result})
			outcomes_lock.Unlock()
		}(key, video_id)
	}
	wait.Wait()

	if len(outcomes) == 0 {
		return 0, ctx.Err()
	}

	if err := DB_transaction(db, func(tx *sql.Tx) error {
		for _, outcome := range outcomes {
			if err := Ext_host_check_save(tx, outcome.host, outcome.result, now, dead_days); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(outcomes), nil
}

// Ext_video_check_cleanup removes status rows for videos that no longer appear
// in the backlink index.
func Ext_video_check_cleanup(db *sql.DB) (int, error) {
	rows := Query_DB(
		db,
		`select host from external_host_check
		where host like '`+Ext_video_check_key_prefix+`%'
		and host not in (select distinct title from back where type = 'external_video' and title != '')
		limit ?`,
		ext_video_check_cleanup_limit,
	)
	defer rows.Close()

	keys := []string{}
	for rows.Next() {
		key := ""
		if err := rows.Scan(&key); err != nil {
			return 0, err
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(keys) == 0 {
		return 0, nil
	}

	removed := 0
	if err := DB_transaction(db, func(tx *sql.Tx) error {
		for _, key := range keys {
			if _, err := tx.Exec(DB_change("delete from external_host_check where host = ?"), key); err != nil {
				return err
			}
			removed++
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return removed, nil
}
