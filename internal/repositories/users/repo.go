package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/dbgen"
)

// Package-specific errors
var (
	// ErrUserNotFound indicates the requested user does not exist.
	ErrUserNotFound = errors.New("user not found")

	// ErrUsernameConflict indicates the username already exists.
	ErrUsernameConflict = errors.New("username already exists")
)

type Repo struct{}

func NewRepo() *Repo {
	return &Repo{}
}

func (repo *Repo) Create(ctx context.Context, username string) (int64, error) {
	queries := dbgen.New(database.TxFromContext(ctx))
	user, err := queries.CreateUser(ctx, username)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return 0, fmt.Errorf("%w: %s", ErrUsernameConflict, username)
		}
		return 0, fmt.Errorf("create user error: %w", err)
	}
	return user.ID, nil
}

func (repo *Repo) GetByID(ctx context.Context, id int64) (*dbgen.User, error) {
	queries := dbgen.New(database.TxFromContext(ctx))
	user, err := queries.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %d", ErrUserNotFound, id)
		}
		return nil, fmt.Errorf("get user by id error: %w", err)
	}
	return &user, nil
}

func (repo *Repo) GetByUsername(ctx context.Context, username string) (*dbgen.User, error) {
	queries := dbgen.New(database.TxFromContext(ctx))
	user, err := queries.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", ErrUserNotFound, username)
		}
		return nil, fmt.Errorf("get user by username error: %w", err)
	}
	return &user, nil
}
