CREATE TABLE outbox (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    payload JSONB NOT NULL,
    reserved_until TIMESTAMP NOT NULL DEFAULT NOW(),
    retries INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_outbox_fetch
    ON outbox (reserved_until, id);
