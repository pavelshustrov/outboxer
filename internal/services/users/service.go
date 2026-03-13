package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pavelshustrov/outboxer/internal/metrics"
	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	"github.com/pavelshustrov/outboxer/internal/services/outbox/jobs/user_created"
)

// userRepository defines the interface for user data operations.
type userRepository interface {
	Create(ctx context.Context, username string) (int64, error)
}

// jobRepository defines the interface for outbox job operations.
type jobRepository interface {
	CreateJob(ctx context.Context, name string, payload []byte) (int64, error)
}

// transactor defines the interface for transaction management.
type transactor interface {
	RunInTx(ctx context.Context, fn func(context.Context) error) error
}

// Service handles user business logic.
type Service struct {
	userRepo   userRepository
	jobRepo    jobRepository
	transactor transactor
}

// CreateUserResult contains the result of user creation.
type CreateUserResult struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
}

// NewService creates a new user service.
func NewService(userRepo userRepository, jobRepo jobRepository, transactor transactor) *Service {
	return &Service{
		userRepo:   userRepo,
		jobRepo:    jobRepo,
		transactor: transactor,
	}
}

// CreateUser creates a new user and publishes a user_created event.
// Both operations are performed in a single transaction to ensure atomicity.
func (s *Service) CreateUser(ctx context.Context, username string) (*CreateUserResult, error) {
	start := time.Now()
	m := metrics.FromContext(ctx)
	var userID int64

	err := s.transactor.RunInTx(ctx, func(txCtx context.Context) error {
		// Create the user record
		id, err := s.userRepo.Create(txCtx, username)
		if err != nil {
			if errors.Is(err, users.ErrUsernameConflict) {
				return fmt.Errorf("username already taken: %w", err)
			}
			return fmt.Errorf("failed to create user: %w", err)
		}
		userID = id

		// Create the outbox event
		payload := user_created.Payload{
			UserID:   userID,
			Username: username,
		}

		payloadJSON, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("failed to marshal payload: %w", err)
		}

		if _, err := s.jobRepo.CreateJob(txCtx, user_created.JobName, payloadJSON); err != nil {
			return fmt.Errorf("failed to create job: %w", err)
		}

		return nil
	})

	m.Timing("business.operation.duration", time.Since(start))

	if err != nil {
		m.WithTags("error").Increment("business.operation.count")
		return nil, err
	}

	m.WithTags("success").Increment("business.operation.count")

	return &CreateUserResult{
		UserID:   userID,
		Username: username,
	}, nil
}
