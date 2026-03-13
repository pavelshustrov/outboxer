package users_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	userservice "github.com/pavelshustrov/outboxer/internal/services/users"
)

// Mock user repository
type mockUserRepo struct {
	mock.Mock
}

func (m *mockUserRepo) Create(ctx context.Context, username string) (int64, error) {
	args := m.Called(ctx, username)
	return args.Get(0).(int64), args.Error(1)
}

// Mock job repository
type mockJobRepo struct {
	mock.Mock
}

func (m *mockJobRepo) CreateJob(ctx context.Context, name string, payload []byte) (int64, error) {
	args := m.Called(ctx, name, payload)
	return args.Get(0).(int64), args.Error(1)
}

// Mock transactor
type mockTransactor struct{}

func (m *mockTransactor) RunInTx(ctx context.Context, f func(context.Context) error) error {
	return f(ctx)
}

func TestCreateUser(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		userRepo := &mockUserRepo{}
		jobRepo := &mockJobRepo{}
		tx := &mockTransactor{}

		userRepo.On("Create", mock.Anything, "testuser").Return(int64(1), nil)
		jobRepo.On("CreateJob", mock.Anything, "user_created", mock.AnythingOfType("[]uint8")).Return(int64(1), nil)

		svc := userservice.NewService(userRepo, jobRepo, tx)
		result, err := svc.CreateUser(context.Background(), "testuser")

		require.NoError(t, err)
		assert.Equal(t, int64(1), result.UserID)
		assert.Equal(t, "testuser", result.Username)

		userRepo.AssertExpectations(t)
		jobRepo.AssertExpectations(t)
	})

	t.Run("username conflict", func(t *testing.T) {
		userRepo := &mockUserRepo{}
		jobRepo := &mockJobRepo{}
		tx := &mockTransactor{}

		userRepo.On("Create", mock.Anything, "taken").Return(int64(0), users.ErrUsernameConflict)

		svc := userservice.NewService(userRepo, jobRepo, tx)
		result, err := svc.CreateUser(context.Background(), "taken")

		require.Error(t, err)
		assert.True(t, errors.Is(err, users.ErrUsernameConflict))
		assert.Nil(t, result)
	})

	t.Run("repo error", func(t *testing.T) {
		userRepo := &mockUserRepo{}
		jobRepo := &mockJobRepo{}
		tx := &mockTransactor{}

		userRepo.On("Create", mock.Anything, "fail").Return(int64(0), errors.New("db error"))

		svc := userservice.NewService(userRepo, jobRepo, tx)
		result, err := svc.CreateUser(context.Background(), "fail")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to create user")
		assert.Nil(t, result)
	})

	t.Run("job creation failure", func(t *testing.T) {
		userRepo := &mockUserRepo{}
		jobRepo := &mockJobRepo{}
		tx := &mockTransactor{}

		userRepo.On("Create", mock.Anything, "testuser").Return(int64(1), nil)
		jobRepo.On("CreateJob", mock.Anything, "user_created", mock.AnythingOfType("[]uint8")).Return(int64(0), errors.New("job error"))

		svc := userservice.NewService(userRepo, jobRepo, tx)
		result, err := svc.CreateUser(context.Background(), "testuser")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to create job")
		assert.Nil(t, result)
	})

	t.Run("payload contains correct data", func(t *testing.T) {
		userRepo := &mockUserRepo{}
		jobRepo := &mockJobRepo{}
		tx := &mockTransactor{}

		userRepo.On("Create", mock.Anything, "testuser").Return(int64(42), nil)
		jobRepo.On("CreateJob", mock.Anything, "user_created", mock.MatchedBy(func(payload []byte) bool {
			return assert.Contains(t, string(payload), `"user_id":42`) &&
				assert.Contains(t, string(payload), `"username":"testuser"`)
		})).Return(int64(1), nil)

		svc := userservice.NewService(userRepo, jobRepo, tx)
		result, err := svc.CreateUser(context.Background(), "testuser")

		require.NoError(t, err)
		assert.Equal(t, int64(42), result.UserID)

		userRepo.AssertExpectations(t)
		jobRepo.AssertExpectations(t)
	})
}
