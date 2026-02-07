package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"outboxer/internal/database"
	"outboxer/internal/repositories/users"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	os.Setenv("DATABASE_URL", "postgres://user:password@localhost:5432/outboxer")
	ctx := context.Background()

	dbpool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer dbpool.Close()

	transactor := database.NewTransactor(dbpool)

	repo := users.NewRepo()

	if err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		idA, err := repo.Create(ctx, "c")
		if err != nil {
			return err
		}

		idB, err := repo.Create(ctx, "c")
		if err != nil {
			return err
		}

		fmt.Println(idA)
		fmt.Println(idB)

		return nil
	}); err != nil {
		log.Fatal(err)
	}
}
