package user_created

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/pavelshustrov/outboxer/internal/services/outbox"
)

const JobName = "user_created"

// Job handles user_created events by logging the user creation.
type Job struct {
	outbox.DefaultJob
}

// New creates a new user_created job handler.
func New() *Job {
	return &Job{}
}

// Name returns the job name used for registration.
func (j *Job) Name() string {
	return JobName
}

// Handle processes user_created events.
// It unmarshals the payload and logs the user information.
func (j *Job) Handle(ctx context.Context, payload string) error {
	var p Payload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	slog.InfoContext(ctx, "user created event processed",
		"user_id", p.UserID,
		"username", p.Username,
	)

	return nil
}
