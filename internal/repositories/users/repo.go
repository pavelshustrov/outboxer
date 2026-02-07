package users

import (
	"context"
	"fmt"
	"outboxer/internal/database"
)

type Repo struct {
}

func NewRepo() *Repo {
	return &Repo{}
}

func (repo *Repo) Create(ctx context.Context, username string) (uint64, error) {
	var id uint64
	err := database.TxFromContext(ctx).QueryRow(ctx, `insert into "users"("username") values($1) returning id`, username).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create user error: %w", err)
	}

	return id, nil
}
