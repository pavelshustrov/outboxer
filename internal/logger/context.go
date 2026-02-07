package logger

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type loggerCtxType struct{}

func TxFromContext(ctx context.Context) interface{} {
	tx, _ := ctx.Value(loggerCtxType{}).(pgx.Tx)
	return tx
}

func WithTx(ctx context.Context, logger interface{}) context.Context {
	return context.WithValue(ctx, loggerCtxType{}, logger)
}
