package database

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
)

type transactor interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Transactor struct {
	pool transactor
}

func NewTransactor(pool transactor) *Transactor {
	return &Transactor{
		pool: pool,
	}
}

func (t *Transactor) RunInTx(ctx context.Context, f func(context.Context) error) (err error) {
	tx := TxFromContext(ctx)
	if tx != nil {
		return f(ctx)
	}

	tx, err = t.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("could not start transaction: %w", err)
	}

	defer func() {
		if err != nil {
			if err := tx.Rollback(ctx); err != nil {
				slog.Error("could not rollback transaction", "error", err)
			}
		}
	}()

	err = f(WithTx(ctx, tx))
	if err != nil {
		return fmt.Errorf("could not execute function: %w", err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("transaction commit failed: %w", err)
	}

	return err
}
