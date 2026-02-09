/*
Owned by abhicodes11.
*/

package batch

import (
	"context"
	"sync"
	"time"

	"github.com/go-logr/logr"
)

// Job represents a single unit of work (e.g. deploy to one node).
type Job struct {
	ID   string
	Data interface{}
}

// Result holds the outcome of a single job.
type Result struct {
	JobID   string
	Success bool
	Error   error
	Data    interface{}
}

// Processor runs jobs in batches with a worker pool.
type Processor struct {
	Concurrency int
	Timeout     time.Duration
	Logger      logr.Logger
}

// Process runs the given jobs with concurrency limit and timeout.
// worker receives each job and returns a Result. Context cancellation stops processing.
func (p *Processor) Process(ctx context.Context, jobs []Job, worker func(ctx context.Context, job Job) Result) []Result {
	if p.Concurrency <= 0 {
		p.Concurrency = 1
	}
	if p.Logger.GetSink() == nil {
		p.Logger = logr.Discard()
	}

	results := make([]Result, 0, len(jobs))
	var resultsMu sync.Mutex

	jobCh := make(chan Job, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var wg sync.WaitGroup
	for i := 0; i < p.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job, ok := <-jobCh:
					if !ok {
						return
					}
					jobCtx := ctx
					if p.Timeout > 0 {
						var cancel context.CancelFunc
						jobCtx, cancel = context.WithTimeout(ctx, p.Timeout)
						defer cancel()
					}
					res := worker(jobCtx, job)
					resultsMu.Lock()
					results = append(results, res)
					resultsMu.Unlock()
					p.Logger.V(1).Info("job completed", "jobID", job.ID, "success", res.Success)
				}
			}
		}()
	}
	wg.Wait()

	return results
}

// ProcessWithRetry runs jobs with exponential backoff retry for failed jobs.
func (p *Processor) ProcessWithRetry(ctx context.Context, jobs []Job, maxRetries int, baseBackoff time.Duration, worker func(ctx context.Context, job Job) Result) []Result {
	allResults := make([]Result, 0, len(jobs))
	remaining := make([]Job, len(jobs))
	copy(remaining, jobs)

	for attempt := 0; attempt <= maxRetries && len(remaining) > 0; attempt++ {
		if attempt > 0 {
			backoff := baseBackoff * time.Duration(1<<uint(attempt-1))
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			select {
			case <-ctx.Done():
				for _, j := range remaining {
					allResults = append(allResults, Result{JobID: j.ID, Success: false, Error: ctx.Err()})
				}
				return allResults
			case <-time.After(backoff):
			}
		}

		attemptResults := p.Process(ctx, remaining, worker)
		remaining = remaining[:0]
		for _, r := range attemptResults {
			allResults = append(allResults, r)
			if !r.Success {
				for i := range jobs {
					if jobs[i].ID == r.JobID {
						remaining = append(remaining, jobs[i])
						break
					}
				}
			}
		}
	}

	return allResults
}
