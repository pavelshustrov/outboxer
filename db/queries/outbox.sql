-- name: CreateOutboxEvent :one
INSERT INTO outbox (name, payload) VALUES ($1, $2) RETURNING id, name, payload, reserved_until, retries, created_at;

-- name: GetNextJob :one
WITH next_job AS (
    SELECT id
    FROM outbox
    WHERE reserved_until < NOW()
    ORDER BY id
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
UPDATE outbox o
SET
    reserved_until = $1,
    retries = retries + 1
FROM next_job
WHERE o.id = next_job.id
RETURNING o.id, o.name, o.payload, o.reserved_until, o.retries, o.created_at;

-- name: DeleteJob :exec
DELETE FROM outbox WHERE id = $1;

-- name: CreateFailedJob :exec
INSERT INTO failed_jobs (name, payload, reason, attempts) VALUES ($1, $2, $3, $4);
