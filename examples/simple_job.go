package examples

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"outboxer/internal/services/outbox"
)

// EmailPayload represents the data for an email job
type EmailPayload struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// EmailJob is an example job that sends emails
type EmailJob struct {
	outbox.DefaultJob
}

func (j *EmailJob) Name() string {
	return "email.send"
}

func (j *EmailJob) Handle(ctx context.Context, payload string) error {
	var email EmailPayload
	if err := json.Unmarshal([]byte(payload), &email); err != nil {
		return err
	}

	slog.Info("sending email",
		"to", email.To,
		"subject", email.Subject,
	)

	// Simulate email sending
	time.Sleep(100 * time.Millisecond)

	slog.Info("email sent successfully", "to", email.To)
	return nil
}

// NotificationJob is an example job that sends notifications
type NotificationJob struct {
	outbox.DefaultJob
}

func (j *NotificationJob) Name() string {
	return "notification.send"
}

func (j *NotificationJob) Handle(ctx context.Context, payload string) error {
	slog.Info("sending notification", "payload", payload)
	time.Sleep(50 * time.Millisecond)
	slog.Info("notification sent")
	return nil
}

func (j *NotificationJob) ExecutionTimeout() time.Duration {
	return 10 * time.Second
}

func (j *NotificationJob) MaxAttempts() int {
	return 5
}
