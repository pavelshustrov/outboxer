package postgres

import (
	"context"
	"errors"
)

type Repo struct {
}

type Job struct {
}

var (
	ErrNoJobFound = errors.New("no job found")
)

func GetNextJob(ctx context.Context) (*Job, error) {
	var (
		rawSQL = `
		WITH next_job AS (
			select id 
			from outbox
			where reserved_until < now()
			order by id
			limit 1
			for update skip locked
		)
		update outbox o
		set 
			reserved_until = now() + interval '5 minutes',
			retries = retries + 1
		from next_job
		where o.id = next_job.id
		returning o.id, o.retries, o.name, o.payload
		`
	)

	var _ = rawSQL

	return nil, nil
}

func DeleteJob(ctx context.Context, id int) error {
	return nil
}
