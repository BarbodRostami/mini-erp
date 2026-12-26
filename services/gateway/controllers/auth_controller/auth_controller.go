// Package authcontroller exposes the gateway authentication HTTP endpoints.
package authcontroller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-playground/validator/v10"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

const maxBodyBytes = 1 << 20

// LoginService is the subset of auth.Service used by the login handler.
type LoginService interface {
	Login(ctx context.Context, username, password string) (auth.LoginResult, error)
}

// Handler serves authentication endpoints.
type Handler struct {
	service  LoginService
	validate *validator.Validate
}

// New creates an auth Handler.
func New(service LoginService) *Handler {
	return &Handler{
		service:  service,
		validate: xerror.NewValidator(),
	}
}

type loginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required,min=6"`
}

type loginResponse struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	TokenType    string       `json:"token_type"`
	ExpiresIn    int          `json:"expires_in"`
	User         userResponse `json:"user"`
}

type userResponse struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type meResponse struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	IsActive    bool   `json:"is_active"`
}

// Login handles POST /v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(&req); err != nil {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	result, err := h.service.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			xerror.Write(w, r, xerror.Unauthorized())
		case errors.Is(err, auth.ErrInactiveUser):
			xerror.Write(w, r, xerror.Forbidden())
		default:
			xerror.Write(w, r, xerror.Internal(err))
		}
		return
	}

	body, err := json.Marshal(loginResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    result.ExpiresIn,
		User: userResponse{
			ID:          result.User.ID.String(),
			Username:    result.User.Username,
			DisplayName: result.User.DisplayName,
			Role:        result.User.Role,
		},
	})
	if err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// Me درخواست GET /v1/me را مدیریت می‌کند. کاربر احراز هویت‌شده را از context
// درخواست که توسط middlewares.AuthMiddleware پر شده برمی‌گرداند.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	body, err := json.Marshal(meResponse{
		ID:          user.ID.String(),
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Role:        user.Role,
		IsActive:    user.IsActive,
	})
	if err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
