package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/dbgen"
)

// Package-specific errors
var (
	// ErrNoJobsAvailable indicates no jobs are ready for processing.
	ErrNoJobsAvailable = errors.New("no jobs available")
)

type Job struct {
	ID       int64
	Name     string
	Payload  string
	Attempts int32
}

type Repo struct{}

func NewRepo() *Repo {
	return &Repo{}
}

func (repo *Repo) GetNextJob(ctx context.Context, reserveUntil time.Time) (*Job, error) {
	queries := dbgen.New(database.TxFromContext(ctx))

	reservedUntil := pgtype.Timestamp{
		Time:  reserveUntil,
		Valid: true,
	}

	job, err := queries.GetNextJob(ctx, reservedUntil)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNoJobsAvailable
		}
		return nil, fmt.Errorf("get next job error: %w", err)
	}

	return &Job{
		ID:       job.ID,
		Name:     job.Name,
		Payload:  string(job.Payload),
		Attempts: job.Retries,
	}, nil
}

func (repo *Repo) DeleteJob(ctx context.Context, jobID int64) error {
	queries := dbgen.New(database.TxFromContext(ctx))
	if err := queries.DeleteJob(ctx, jobID); err != nil {
		return fmt.Errorf("delete job error: %w", err)
	}
	return nil
}

func (repo *Repo) CreateFailedJob(ctx context.Context, name, payload, reason string, attempts int32) error {
	queries := dbgen.New(database.TxFromContext(ctx))
	if err := queries.CreateFailedJob(ctx, dbgen.CreateFailedJobParams{
		Name:     name,
		Payload:  []byte(payload),
		Reason:   reason,
		Attempts: attempts,
	}); err != nil {
		return fmt.Errorf("create failed job error: %w", err)
	}
	return nil
}

func (repo *Repo) CreateJob(ctx context.Context, name string, payload []byte) (int64, error) {
	queries := dbgen.New(database.TxFromContext(ctx))
	job, err := queries.CreateOutboxEvent(ctx, dbgen.CreateOutboxEventParams{
		Name:    name,
		Payload: payload,
	})
	if err != nil {
		return 0, fmt.Errorf("create job error: %w", err)
	}
	return job.ID, nil
}
