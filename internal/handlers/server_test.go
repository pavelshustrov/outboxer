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

	"github.com/pavelshustrov/outboxer/internal/api"
	"github.com/pavelshustrov/outboxer/internal/handlers"
	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	userservice "github.com/pavelshustrov/outboxer/internal/services/users"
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

func newTestMux(svc *mockUserService) *http.ServeMux {
	server := handlers.NewServer(svc)
	strictHandler := api.NewStrictHandler(server, nil)
	mux := http.NewServeMux()
	api.HandlerFromMux(strictHandler, mux)
	return mux
}

func TestCreateUser(t *testing.T) {
	t.Run("201 success", func(t *testing.T) {
		svc := &mockUserService{}
		svc.On("CreateUser", mock.Anything, "testuser").Return(&userservice.CreateUserResult{
			UserID:   1,
			Username: "testuser",
		}, nil)

		mux := newTestMux(svc)
		body, _ := json.Marshal(api.CreateUserRequest{Username: "testuser"})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)

		var result api.CreateUserResponse
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&result))
		assert.Equal(t, int64(1), result.UserId)
		assert.Equal(t, "testuser", result.Username)
	})

	t.Run("400 empty username", func(t *testing.T) {
		svc := &mockUserService{}
		mux := newTestMux(svc)

		body, _ := json.Marshal(api.CreateUserRequest{Username: ""})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "username is required")
	})

	t.Run("409 conflict", func(t *testing.T) {
		svc := &mockUserService{}
		svc.On("CreateUser", mock.Anything, "taken").Return(nil, users.ErrUsernameConflict)

		mux := newTestMux(svc)
		body, _ := json.Marshal(api.CreateUserRequest{Username: "taken"})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Contains(t, rec.Body.String(), "username already exists")
	})

	t.Run("500 internal error", func(t *testing.T) {
		svc := &mockUserService{}
		svc.On("CreateUser", mock.Anything, "testuser").Return(nil, assert.AnError)

		mux := newTestMux(svc)
		body, _ := json.Marshal(api.CreateUserRequest{Username: "testuser"})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "failed to create user")
	})
}

func TestGetHealth(t *testing.T) {
	svc := &mockUserService{}
	mux := newTestMux(svc)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var result api.HealthResponse
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&result))
	assert.Equal(t, "ok", result.Status)
}
