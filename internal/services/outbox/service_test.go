package outbox_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/pavelshustrov/outboxer/internal/repositories/jobs"
	"github.com/pavelshustrov/outboxer/internal/services/outbox"
)

// Mock job repository
type mockJobRepo struct {
	mock.Mock
}

func (m *mockJobRepo) GetNextJob(ctx context.Context, reserveUntil time.Time) (*jobs.Job, error) {
	args := m.Called(ctx, reserveUntil)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*jobs.Job), args.Error(1)
}

func (m *mockJobRepo) DeleteJob(ctx context.Context, jobID int64) error {
	args := m.Called(ctx, jobID)
	return args.Error(0)
}

func (m *mockJobRepo) CreateFailedJob(ctx context.Context, name, payload, reason string, attempts int32) error {
	args := m.Called(ctx, name, payload, reason, attempts)
	return args.Error(0)
}

// Mock transactor
type mockTransactor struct {
	mock.Mock
}

func (m *mockTransactor) RunInTx(ctx context.Context, f func(context.Context) error) error {
	// For testing, just execute the function directly
	return f(ctx)
}

// Test job implementation
type testJob struct {
	name             string
	handleFunc       func(ctx context.Context, payload string) error
	executionTimeout time.Duration
	maxAttempts      int
}

func (j *testJob) Name() string {
	return j.name
}

func (j *testJob) Handle(ctx context.Context, payload string) error {
	if j.handleFunc != nil {
		return j.handleFunc(ctx, payload)
	}
	return nil
}

func (j *testJob) ExecutionTimeout() time.Duration {
	if j.executionTimeout > 0 {
		return j.executionTimeout
	}
	return 30 * time.Second
}

func (j *testJob) MaxAttempts() int {
	if j.maxAttempts > 0 {
		return j.maxAttempts
	}
	return 30
}

func TestNewService_Validation(t *testing.T) {
	mockRepo := &mockJobRepo{}
	mockTx := &mockTransactor{}

	tests := []struct {
		name    string
		opts    outbox.Options
		wantErr string
	}{
		{
			name: "workers too low",
			opts: outbox.Options{
				Workers:    0,
				IdleTime:   500 * time.Millisecond,
				ReserveFor: 5 * time.Minute,
				JobRepo:    mockRepo,
				Transactor: mockTx,
			},
			wantErr: "workers must be between 1 and 32",
		},
		{
			name: "workers too high",
			opts: outbox.Options{
				Workers:    33,
				IdleTime:   500 * time.Millisecond,
				ReserveFor: 5 * time.Minute,
				JobRepo:    mockRepo,
				Transactor: mockTx,
			},
			wantErr: "workers must be between 1 and 32",
		},
		{
			name: "idle time too low",
			opts: outbox.Options{
				Workers:    1,
				IdleTime:   50 * time.Millisecond,
				ReserveFor: 5 * time.Minute,
				JobRepo:    mockRepo,
				Transactor: mockTx,
			},
			wantErr: "idle time must be between 100ms and 10s",
		},
		{
			name: "idle time too high",
			opts: outbox.Options{
				Workers:    1,
				IdleTime:   11 * time.Second,
				ReserveFor: 5 * time.Minute,
				JobRepo:    mockRepo,
				Transactor: mockTx,
			},
			wantErr: "idle time must be between 100ms and 10s",
		},
		{
			name: "reserve for too low",
			opts: outbox.Options{
				Workers:    1,
				IdleTime:   500 * time.Millisecond,
				ReserveFor: 500 * time.Millisecond,
				JobRepo:    mockRepo,
				Transactor: mockTx,
			},
			wantErr: "reserve for must be between 1s and 10m",
		},
		{
			name: "reserve for too high",
			opts: outbox.Options{
				Workers:    1,
				IdleTime:   500 * time.Millisecond,
				ReserveFor: 11 * time.Minute,
				JobRepo:    mockRepo,
				Transactor: mockTx,
			},
			wantErr: "reserve for must be between 1s and 10m",
		},
		{
			name: "missing job repo",
			opts: outbox.Options{
				Workers:    1,
				IdleTime:   500 * time.Millisecond,
				ReserveFor: 5 * time.Minute,
				Transactor: mockTx,
			},
			wantErr: "job repository is required",
		},
		{
			name: "missing transactor",
			opts: outbox.Options{
				Workers:    1,
				IdleTime:   500 * time.Millisecond,
				ReserveFor: 5 * time.Minute,
				JobRepo:    mockRepo,
			},
			wantErr: "transactor is required",
		},
		{
			name: "valid options",
			opts: outbox.Options{
				Workers:    4,
				IdleTime:   500 * time.Millisecond,
				ReserveFor: 5 * time.Minute,
				JobRepo:    mockRepo,
				Transactor: mockTx,
			},
			wantErr: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, err := outbox.NewService(tt.opts)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, service)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, service)
			}
		})
	}
}

func TestRegisterJob(t *testing.T) {
	mockRepo := &mockJobRepo{}
	mockTx := &mockTransactor{}

	service, err := outbox.NewService(outbox.Options{
		Workers:    1,
		IdleTime:   500 * time.Millisecond,
		ReserveFor: 5 * time.Minute,
		JobRepo:    mockRepo,
		Transactor: mockTx,
	})
	require.NoError(t, err)

	t.Run("register valid job", func(t *testing.T) {
		job := &testJob{name: "test.job"}
		err := service.RegisterJob(job)
		require.NoError(t, err)
	})

	t.Run("register nil job", func(t *testing.T) {
		err := service.RegisterJob(nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "job cannot be nil")
	})

	t.Run("register job with empty name", func(t *testing.T) {
		job := &testJob{name: ""}
		err := service.RegisterJob(job)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "job name cannot be empty")
	})

	t.Run("register duplicate job", func(t *testing.T) {
		job := &testJob{name: "duplicate.job"}
		err := service.RegisterJob(job)
		require.NoError(t, err)

		// Try to register again
		err = service.RegisterJob(job)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already registered")
	})
}

func TestMustRegisterJob(t *testing.T) {
	mockRepo := &mockJobRepo{}
	mockTx := &mockTransactor{}

	service, err := outbox.NewService(outbox.Options{
		Workers:    1,
		IdleTime:   500 * time.Millisecond,
		ReserveFor: 5 * time.Minute,
		JobRepo:    mockRepo,
		Transactor: mockTx,
	})
	require.NoError(t, err)

	t.Run("valid job", func(t *testing.T) {
		job := &testJob{name: "must.job"}
		require.NotPanics(t, func() {
			service.MustRegisterJob(job)
		})
	})

	t.Run("invalid job panics", func(t *testing.T) {
		require.Panics(t, func() {
			service.MustRegisterJob(nil)
		})
	})
}

func TestService_JobExecution(t *testing.T) {
	t.Run("successful job execution", func(t *testing.T) {
		mockRepo := &mockJobRepo{}
		mockTx := &mockTransactor{}

		service, err := outbox.NewService(outbox.Options{
			Workers:    1,
			IdleTime:   100 * time.Millisecond,
			ReserveFor: 5 * time.Minute,
			JobRepo:    mockRepo,
			Transactor: mockTx,
		})
		require.NoError(t, err)

		executed := false
		job := &testJob{
			name: "test.success",
			handleFunc: func(ctx context.Context, payload string) error {
				executed = true
				assert.Equal(t, `{"test":"data"}`, payload)
				return nil
			},
		}
		service.MustRegisterJob(job)

		// Mock repository responses
		mockRepo.On("GetNextJob", mock.Anything, mock.Anything).Return(&jobs.Job{
			ID:       1,
			Name:     "test.success",
			Payload:  `{"test":"data"}`,
			Attempts: 1,
		}, nil).Once()
		mockRepo.On("DeleteJob", mock.Anything, int64(1)).Return(nil).Once()
		mockRepo.On("GetNextJob", mock.Anything, mock.Anything).Return(nil, errors.New("no jobs")).Maybe()

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		service.Run(ctx)

		assert.True(t, executed)
		mockRepo.AssertExpectations(t)
	})

	t.Run("job execution failure with retry", func(t *testing.T) {
		mockRepo := &mockJobRepo{}
		mockTx := &mockTransactor{}

		service, err := outbox.NewService(outbox.Options{
			Workers:    1,
			IdleTime:   100 * time.Millisecond,
			ReserveFor: 5 * time.Minute,
			JobRepo:    mockRepo,
			Transactor: mockTx,
		})
		require.NoError(t, err)

		job := &testJob{
			name:        "test.retry",
			maxAttempts: 30,
			handleFunc: func(ctx context.Context, payload string) error {
				return errors.New("temporary error")
			},
		}
		service.MustRegisterJob(job)

		// Mock repository - job fails but not at max attempts yet
		mockRepo.On("GetNextJob", mock.Anything, mock.Anything).Return(&jobs.Job{
			ID:       2,
			Name:     "test.retry",
			Payload:  `{"retry":"me"}`,
			Attempts: 5,
		}, nil).Once()
		mockRepo.On("GetNextJob", mock.Anything, mock.Anything).Return(nil, errors.New("no jobs")).Maybe()

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		service.Run(ctx)

		mockRepo.AssertExpectations(t)
	})

	t.Run("job exceeds max attempts moves to failed", func(t *testing.T) {
		mockRepo := &mockJobRepo{}
		mockTx := &mockTransactor{}

		service, err := outbox.NewService(outbox.Options{
			Workers:    1,
			IdleTime:   100 * time.Millisecond,
			ReserveFor: 5 * time.Minute,
			JobRepo:    mockRepo,
			Transactor: mockTx,
		})
		require.NoError(t, err)

		job := &testJob{
			name:        "test.failed",
			maxAttempts: 3,
			handleFunc: func(ctx context.Context, payload string) error {
				return errors.New("permanent error")
			},
		}
		service.MustRegisterJob(job)

		// Mock repository - job at max attempts
		mockRepo.On("GetNextJob", mock.Anything, mock.Anything).Return(&jobs.Job{
			ID:       3,
			Name:     "test.failed",
			Payload:  `{"failed":"job"}`,
			Attempts: 3,
		}, nil).Once()
		mockRepo.On("CreateFailedJob", mock.Anything, "test.failed", `{"failed":"job"}`, "permanent error", int32(3)).Return(nil).Once()
		mockRepo.On("DeleteJob", mock.Anything, int64(3)).Return(nil).Once()
		mockRepo.On("GetNextJob", mock.Anything, mock.Anything).Return(nil, errors.New("no jobs")).Maybe()

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		service.Run(ctx)

		mockRepo.AssertExpectations(t)
	})
}
