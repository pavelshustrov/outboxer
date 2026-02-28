FROM golang:1.24-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -o /bin/server ./cmd/server
RUN CGO_ENABLED=0 go build -o /bin/outbox ./cmd/outbox

FROM alpine:3.21 AS server

COPY --from=builder /bin/server /bin/server
COPY --from=builder /app/db/migrations /db/migrations

ENTRYPOINT ["/bin/server"]

FROM alpine:3.21 AS outbox

COPY --from=builder /bin/outbox /bin/outbox
COPY --from=builder /app/db/migrations /db/migrations

ENTRYPOINT ["/bin/outbox"]
