package batch

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
)

func TestProcessor_Process_Concurrency(t *testing.T) {
	p := &Processor{Concurrency: 3, Logger: logr.Discard()}
	jobs := []Job{
		{ID: "1", Data: nil},
		{ID: "2", Data: nil},
		{ID: "3", Data: nil},
		{ID: "4", Data: nil},
		{ID: "5", Data: nil},
	}
	var concurrent int32
	results := p.Process(context.Background(), jobs, func(ctx context.Context, job Job) Result {
		n := atomic.AddInt32(&concurrent, 1)
		defer atomic.AddInt32(&concurrent, -1)
		if n > 3 {
			t.Errorf("expected at most 3 concurrent, saw %d", n)
		}
		time.Sleep(10 * time.Millisecond)
		return Result{JobID: job.ID, Success: true}
	})
	if len(results) != 5 {
		t.Errorf("expected 5 results, got %d", len(results))
	}
	for _, r := range results {
		if !r.Success {
			t.Errorf("expected success for job %s", r.JobID)
		}
	}
}

func TestProcessor_Process_ZeroConcurrency(t *testing.T) {
	p := &Processor{Concurrency: 0, Logger: logr.Discard()}
	jobs := []Job{{ID: "1"}}
	results := p.Process(context.Background(), jobs, func(ctx context.Context, job Job) Result {
		return Result{JobID: job.ID, Success: true}
	})
	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}
}

func TestProcessor_Process_ContextCancel(t *testing.T) {
	p := &Processor{Concurrency: 2, Logger: logr.Discard()}
	jobs := make([]Job, 10)
	for i := range jobs {
		jobs[i] = Job{ID: string(rune('0' + i))}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately
	results := p.Process(ctx, jobs, func(ctx context.Context, job Job) Result {
		return Result{JobID: job.ID, Success: true}
	})
	// Some or none may complete
	if len(results) > 10 {
		t.Errorf("expected at most 10 results, got %d", len(results))
	}
}

func TestProcessor_Process_WorkerError(t *testing.T) {
	p := &Processor{Concurrency: 1, Logger: logr.Discard()}
	errMsg := "worker failed"
	results := p.Process(context.Background(), []Job{{ID: "1"}}, func(ctx context.Context, job Job) Result {
		return Result{JobID: job.ID, Success: false, Error: errors.New(errMsg)}
	})
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Success || results[0].Error.Error() != errMsg {
		t.Errorf("expected failure with message %q, got %+v", errMsg, results[0])
	}
}

func TestProcessor_ProcessWithRetry_SuccessAfterRetry(t *testing.T) {
	p := &Processor{Concurrency: 1, Logger: logr.Discard()}
	attempts := int32(0)
	results := p.ProcessWithRetry(context.Background(), []Job{{ID: "1"}}, 2, 1*time.Millisecond, func(ctx context.Context, job Job) Result {
		a := atomic.AddInt32(&attempts, 1)
		if a < 2 {
			return Result{JobID: job.ID, Success: false, Error: errors.New("fail")}
		}
		return Result{JobID: job.ID, Success: true}
	})
	if len(results) != 2 {
		t.Errorf("expected 2 results (1 fail + 1 success), got %d", len(results))
	}
	if atomic.LoadInt32(&attempts) != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
}

func TestProcessor_ProcessWithRetry_AllFail(t *testing.T) {
	p := &Processor{Concurrency: 1, Logger: logr.Discard()}
	results := p.ProcessWithRetry(context.Background(), []Job{{ID: "1"}}, 1, 1*time.Millisecond, func(ctx context.Context, job Job) Result {
		return Result{JobID: job.ID, Success: false, Error: errors.New("fail")}
	})
	// 1 initial + 1 retry = 2 attempts, 2 results
	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Success {
			t.Error("expected all failures")
		}
	}
}
