CREATE TABLE failed_jobs (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    payload JSONB NOT NULL,
    reason TEXT NOT NULL,
    attempts INT NOT NULL DEFAULT 0,
    failed_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_failed_jobs_name ON failed_jobs(name);
CREATE INDEX idx_failed_jobs_failed_at ON failed_jobs(failed_at);
