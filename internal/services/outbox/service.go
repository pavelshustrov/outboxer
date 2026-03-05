package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"outboxer/internal/metrics"
	"outboxer/internal/repositories/jobs"
)

type jobsRepository interface {
	GetNextJob(ctx context.Context, reserveUntil time.Time) (*jobs.Job, error)
	DeleteJob(ctx context.Context, jobID int64) error
	CreateFailedJob(ctx context.Context, name, payload, reason string, attempts int32) error
}

type transactor interface {
	RunInTx(ctx context.Context, f func(context.Context) error) error
}

type Options struct {
	Workers    int
	IdleTime   time.Duration
	ReserveFor time.Duration
	JobRepo    jobsRepository
	Transactor transactor
}

type Service struct {
	workers    int
	idleTime   time.Duration
	reserveFor time.Duration
	jobRepo    jobsRepository
	transactor transactor

	mu       sync.RWMutex
	registry map[string]Job
}

func NewService(opts Options) (*Service, error) {
	if opts.Workers < 1 || opts.Workers > 32 {
		return nil, fmt.Errorf("workers must be between 1 and 32, got %d", opts.Workers)
	}
	if opts.IdleTime < 100*time.Millisecond || opts.IdleTime > 10*time.Second {
		return nil, fmt.Errorf("idle time must be between 100ms and 10s, got %v", opts.IdleTime)
	}
	if opts.ReserveFor < 1*time.Second || opts.ReserveFor > 10*time.Minute {
		return nil, fmt.Errorf("reserve for must be between 1s and 10m, got %v", opts.ReserveFor)
	}
	if opts.JobRepo == nil {
		return nil, errors.New("job repository is required")
	}
	if opts.Transactor == nil {
		return nil, errors.New("transactor is required")
	}

	return &Service{
		workers:    opts.Workers,
		idleTime:   opts.IdleTime,
		reserveFor: opts.ReserveFor,
		jobRepo:    opts.JobRepo,
		transactor: opts.Transactor,
		registry:   make(map[string]Job),
	}, nil
}

func (s *Service) RegisterJob(job Job) error {
	if job == nil {
		return errors.New("job cannot be nil")
	}
	if job.Name() == "" {
		return errors.New("job name cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.registry[job.Name()]; exists {
		return fmt.Errorf("job %s already registered", job.Name())
	}

	s.registry[job.Name()] = job
	return nil
}

func (s *Service) MustRegisterJob(job Job) {
	if err := s.RegisterJob(job); err != nil {
		panic(err)
	}
}

func (s *Service) Run(ctx context.Context) error {
	g, ctx := errgroup.WithContext(ctx)

	for i := 0; i < s.workers; i++ {
		workerID := i
		g.Go(func() error {
			return s.worker(ctx, workerID)
		})
	}

	return g.Wait()
}

func (s *Service) worker(ctx context.Context, workerID int) error {
	logger := slog.With("worker_id", workerID)
	logger.Info("worker started")
	defer logger.Info("worker stopped")

	ticker := time.NewTicker(s.idleTime)
	defer ticker.Stop()

	m := metrics.FromContext(ctx)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			m.Increment("outbox.poll.count")
			if err := s.processNextJob(ctx, logger); err != nil {
				if errors.Is(err, jobs.ErrNoJobsAvailable) {
					// No jobs available, continue polling
					continue
				}
				logger.Error("error processing job", "error", err)
			}
		}
	}
}

func (s *Service) processNextJob(ctx context.Context, logger *slog.Logger) error {
	var job *jobs.Job
	var err error

	// Get next job in transaction
	err = s.transactor.RunInTx(ctx, func(txCtx context.Context) error {
		reserveUntil := time.Now().Add(s.reserveFor)
		job, err = s.jobRepo.GetNextJob(txCtx, reserveUntil)
		return err
	})

	if err != nil {
		return err
	}

	logger = logger.With(
		"job_id", job.ID,
		"job_name", job.Name,
		"attempt", job.Attempts,
	)

	// Find handler
	s.mu.RLock()
	handler, exists := s.registry[job.Name]
	s.mu.RUnlock()

	if !exists {
		logger.Error("no handler registered for job")
		return s.moveToFailedJobs(ctx, job, "no handler registered")
	}

	// Execute job with timeout
	jobCtx, cancel := context.WithTimeout(ctx, handler.ExecutionTimeout())
	defer cancel()

	start := time.Now()
	logger.Info("executing job")
	err = handler.Handle(jobCtx, job.Payload)
	duration := time.Since(start)

	ctx = metrics.WithMetrics(ctx, metrics.FromContext(ctx).WithTags(job.Name))
	m := metrics.FromContext(ctx)
	m.Timing("outbox.job.duration", duration)

	if err == nil {
		// Success - delete job
		logger.Info("job completed successfully")
		m.WithTags("success").Increment("outbox.job.processed")
		return s.transactor.RunInTx(ctx, func(txCtx context.Context) error {
			return s.jobRepo.DeleteJob(txCtx, job.ID)
		})
	}

	// Handle error
	logger.Error("job execution failed", "error", err)
	m.WithTags("error").Increment("outbox.job.processed")

	if job.Attempts >= int32(handler.MaxAttempts()) {
		logger.Warn("job exceeded max attempts, moving to failed jobs")
		m.Increment("outbox.job.dead_lettered")
		return s.moveToFailedJobs(ctx, job, err.Error())
	}

	// Job will be retried automatically when reservation expires
	logger.Info("job will be retried")
	m.Increment("outbox.job.retried")
	return nil
}

func (s *Service) moveToFailedJobs(ctx context.Context, job *jobs.Job, reason string) error {
	return s.transactor.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.jobRepo.CreateFailedJob(txCtx, job.Name, job.Payload, reason, job.Attempts); err != nil {
			return err
		}
		return s.jobRepo.DeleteJob(txCtx, job.ID)
	})
}
