package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"outboxer/internal/handlers"
	"outboxer/internal/repositories/users"
	userservice "outboxer/internal/services/users"
)

type mockUserService struct {
	mock.Mock
}

func (m *mockUserService) CreateUser(ctx context.Context, username string) (*userservice.CreateUserResult, error) {
	args := m.Called(ctx, username)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userservice.CreateUserResult), args.Error(1)
}

func TestCreateUser(t *testing.T) {
	t.Run("201 success", func(t *testing.T) {
		svc := &mockUserService{}
		svc.On("CreateUser", mock.Anything, "testuser").Return(&userservice.CreateUserResult{
			UserID:   1,
			Username: "testuser",
		}, nil)

		handler := handlers.NewUserHandler(svc)
		body, _ := json.Marshal(handlers.CreateUserRequest{Username: "testuser"})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		rec := httptest.NewRecorder()

		handler.CreateUser(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)

		var result userservice.CreateUserResult
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&result))
		assert.Equal(t, int64(1), result.UserID)
		assert.Equal(t, "testuser", result.Username)
	})

	t.Run("400 empty username", func(t *testing.T) {
		svc := &mockUserService{}
		handler := handlers.NewUserHandler(svc)

		body, _ := json.Marshal(handlers.CreateUserRequest{Username: ""})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		rec := httptest.NewRecorder()

		handler.CreateUser(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "username is required")
	})

	t.Run("400 bad JSON", func(t *testing.T) {
		svc := &mockUserService{}
		handler := handlers.NewUserHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader([]byte("not json")))
		rec := httptest.NewRecorder()

		handler.CreateUser(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "invalid request body")
	})

	t.Run("409 conflict", func(t *testing.T) {
		svc := &mockUserService{}
		svc.On("CreateUser", mock.Anything, "taken").Return(nil, users.ErrUsernameConflict)

		handler := handlers.NewUserHandler(svc)
		body, _ := json.Marshal(handlers.CreateUserRequest{Username: "taken"})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		rec := httptest.NewRecorder()

		handler.CreateUser(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Contains(t, rec.Body.String(), "username already exists")
	})

	t.Run("405 wrong method", func(t *testing.T) {
		svc := &mockUserService{}
		handler := handlers.NewUserHandler(svc)

		req := httptest.NewRequest(http.MethodGet, "/users", nil)
		rec := httptest.NewRecorder()

		handler.CreateUser(rec, req)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})

	t.Run("500 internal error", func(t *testing.T) {
		svc := &mockUserService{}
		svc.On("CreateUser", mock.Anything, "testuser").Return(nil, assert.AnError)

		handler := handlers.NewUserHandler(svc)
		body, _ := json.Marshal(handlers.CreateUserRequest{Username: "testuser"})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		rec := httptest.NewRecorder()

		handler.CreateUser(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "failed to create user")
	})
}
