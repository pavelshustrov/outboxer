package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"outboxer/internal/repositories/users"
	userservice "outboxer/internal/services/users"
)

// userService defines the interface for user operations.
type userService interface {
	CreateUser(ctx context.Context, username string) (*userservice.CreateUserResult, error)
}

// UserHandler handles user-related HTTP requests.
type UserHandler struct {
	userService userService
}

// CreateUserRequest represents the request body for creating a user.
type CreateUserRequest struct {
	Username string `json:"username"`
}

// NewUserHandler creates a new user handler.
func NewUserHandler(userService userService) *UserHandler {
	return &UserHandler{
		userService: userService,
	}
}

// CreateUser handles POST /users requests.
func (h *UserHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	// Validate HTTP method
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Decode request body
	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate username
	if req.Username == "" {
		respondError(w, http.StatusBadRequest, "username is required")
		return
	}

	// Create user
	result, err := h.userService.CreateUser(r.Context(), req.Username)
	if err != nil {
		if errors.Is(err, users.ErrUsernameConflict) {
			respondError(w, http.StatusConflict, "username already exists")
			return
		}
		respondError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	// Return success response
	respondJSON(w, http.StatusCreated, result)
}
