package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pavelshustrov/outboxer/internal/api"
	"github.com/pavelshustrov/outboxer/internal/metrics"
	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	userservice "github.com/pavelshustrov/outboxer/internal/services/users"
)

// userService defines the interface for user operations.
type userService interface {
	CreateUser(ctx context.Context, username string) (*userservice.CreateUserResult, error)
}

// Server implements api.StrictServerInterface.
type Server struct {
	userService userService
}

var _ api.StrictServerInterface = (*Server)(nil)

// NewServer creates a new strict server implementation.
func NewServer(userService userService) *Server {
	return &Server{userService: userService}
}

// CreateUser handles POST /users.
func (s *Server) CreateUser(ctx context.Context, request api.CreateUserRequestObject) (api.CreateUserResponseObject, error) {
	if request.Body.Username == "" {
		return api.CreateUser400JSONResponse{Error: "username is required"}, nil
	}

	ctx = metrics.WithMetrics(ctx, metrics.FromContext(ctx).WithTags("user.create"))

	result, err := s.userService.CreateUser(ctx, request.Body.Username)
	if err != nil {
		if errors.Is(err, users.ErrUsernameConflict) {
			return api.CreateUser409JSONResponse{Error: "username already exists"}, nil
		}
		return api.CreateUser500JSONResponse{Error: "failed to create user"}, nil
	}

	return api.CreateUser201JSONResponse{
		UserId:   result.UserID,
		Username: result.Username,
	}, nil
}

// GetHealth handles GET /health.
func (s *Server) GetHealth(_ context.Context, _ api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: "ok"}, nil
}

// ServeSpec serves the embedded OpenAPI specification.
func ServeSpec(w http.ResponseWriter, _ *http.Request) {
	swagger, err := api.GetSwagger()
	if err != nil {
		http.Error(w, "failed to load spec", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(swagger)
}
