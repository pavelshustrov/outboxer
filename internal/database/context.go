package database

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type txCtxType struct{}

func TxFromContext(ctx context.Context) pgx.Tx {
	tx, _ := ctx.Value(txCtxType{}).(pgx.Tx)
	return tx
}

func WithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txCtxType{}, tx)
}
