# outboxer

A Go boilerplate demonstrating the **transactional outbox pattern** — reliable event publishing
without distributed transactions. Database writes and event dispatch are atomic: both succeed or
neither does.

## Prerequisites

- Go 1.24+
- Docker & Docker Compose

## Quick Start

```bash
# 1. Start Postgres
docker compose up -d

# 2. Create .env from the example (edit if needed)
make env

# 3. Run the HTTP server
make run-server

# 4. Run the outbox worker (separate terminal)
make run-outbox
```

The server listens on `:8080` by default.

```bash
# Health check
curl localhost:8080/health

# Create a user (also enqueues a user.created outbox event)
curl -X POST localhost:8080/users \
  -H 'Content-Type: application/json' \
  -d '{"username": "alice"}'
```

## Configuration

Copy `.env.example` to `.env` and adjust. All supported variables are documented there.

## Patterns & Conventions

See [CLAUDE.md](CLAUDE.md) for the full guide: transaction pattern, repository pattern,
job handler pattern, code style, and what not to do.
