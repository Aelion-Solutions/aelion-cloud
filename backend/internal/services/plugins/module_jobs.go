package plugins

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	moduleJobTimeout = 2 * time.Minute
	// moduleRetryDelay keeps every start from waiting for the same broken download.
	moduleRetryDelay = time.Minute
)

// moduleJobs are downloads and uploads that several starts can wait for.
type moduleJobs struct {
	mu   sync.Mutex
	jobs map[string]*moduleJob
}

type moduleJob struct {
	done  chan struct{}
	value any
	err   error
	until time.Time // an error counts until then, set before done is closed
}

func (j *moduleJob) expired(now time.Time) bool {
	select {
	case <-j.done:
		return !now.Before(j.until)
	default:
		return false
	}
}

// inBackground runs fn once per key, however many callers wait for it. A caller
// whose context ends stops waiting, but the work goes on. An error is remembered
// for the given time.
func inBackground[T any](ctx context.Context, jobs *moduleJobs, key string, remember time.Duration, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if ctx.Err() != nil {
		return zero, errModuleTimeout
	}
	jobs.mu.Lock()
	if jobs.jobs == nil {
		jobs.jobs = map[string]*moduleJob{}
	}
	now := time.Now()
	for k, j := range jobs.jobs {
		if j.expired(now) {
			delete(jobs.jobs, k)
		}
	}
	job := jobs.jobs[key]
	if job == nil {
		job = &moduleJob{done: make(chan struct{})}
		jobs.jobs[key] = job
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), moduleJobTimeout)
			defer cancel()
			defer close(job.done)
			defer func() {
				if p := recover(); p != nil {
					job.err = fmt.Errorf("internal error: %v", p)
				}
				if job.err != nil {
					job.until = time.Now().Add(remember)
				}
			}()
			job.value, job.err = fn(ctx)
		}()
	}
	jobs.mu.Unlock()

	select {
	case <-job.done:
		if job.err != nil {
			return zero, job.err
		}
		return job.value.(T), nil
	case <-ctx.Done():
		return zero, errModuleTimeout
	}
}
