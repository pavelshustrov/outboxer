package jobs

import (
	"context"
	"errors"
	"log"
	"time"
)

type jobRepo interface {
	GetNextJob(ctx context.Context) (interface{}, error)
	DeleteJob(ctx context.Context, id int) error
}

type jobProcessor interface {
	Process(ctx context.Context, job interface{}) error
}

type Worker struct {
	timeout time.Duration

	jobRepo      jobRepo
	jobProcessor jobProcessor
}

func (w *Worker) Start(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		job, err := w.jobRepo.GetNextJob(ctx)
		if err != nil {
			switch {
			case errors.Is(err, context.Canceled):
				return nil
			default:
				log.Println("jobRepo.GetNextJob error:", err.Error())

				select {
				case <-ctx.Done():
					return nil
				case <-time.After(w.timeout):
					continue
				}
			}
		}

		err = w.jobProcessor.Process(ctx, job)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}

			if errors.Is(err, nil) {

			}
		}

		if err := w.jobRepo.DeleteJob(ctx, 42); err != nil {
			return err
		}
	}
}
