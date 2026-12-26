// Package authcontroller نقاط انتهایی HTTP احراز هویت gateway را ارائه می‌کند.
package authcontroller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

const maxBodyBytes = 1 << 20

// Service زیرمجموعه‌ای از auth.Service است که کنترلرهای HTTP استفاده می‌کنند.
type Service interface {
	Login(ctx context.Context, username, password string) (auth.LoginResult, error)
	Refresh(ctx context.Context, refreshToken string) (auth.LoginResult, error)
	Logout(ctx context.Context, sessionID uuid.UUID) error
	ChangePassword(ctx context.Context, userID, currentSessionID uuid.UUID, currentPassword, newPassword string) error
}

// Handler نقاط انتهایی احراز هویت را سرو می‌کند.
type Handler struct {
	service  Service
	validate *validator.Validate
}

// New یک Handler احراز هویت می‌سازد.
func New(service Service) *Handler {
	return &Handler{
		service:  service,
		validate: xerror.NewValidator(),
	}
}

type loginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required,min=6"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=6"`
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

type statusResponse struct {
	Status string `json:"status"`
}

// Login درخواست POST /v1/auth/login را مدیریت می‌کند.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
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

	writeJSON(w, r, newLoginResponse(result))
}

// Refresh درخواست POST /v1/auth/refresh را مدیریت می‌کند و توکن‌های جدید را
// با چرخش توکن تازه‌سازی برمی‌گرداند.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	result, err := h.service.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidRefreshToken) {
			xerror.Write(w, r, xerror.Unauthorized())
			return
		}
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	writeJSON(w, r, newLoginResponse(result))
}

// Logout درخواست POST /v1/auth/logout را مدیریت می‌کند و نشست فعلی را باطل
// می‌کند.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := middlewares.SessionIDFromContext(r.Context())
	if !ok || sessionID == uuid.Nil {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	if err := h.service.Logout(r.Context(), sessionID); err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	writeJSON(w, r, statusResponse{Status: "ok"})
}

// ChangePassword درخواست PUT /v1/me/password را مدیریت می‌کند، رمز عبور فعلی
// را بررسی و رمز جدید را ذخیره می‌کند و سایر نشست‌های کاربر را باطل می‌کند.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	user, ok := middlewares.UserFromContext(r.Context())
	if !ok || user.ID == uuid.Nil {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}
	sessionID, ok := middlewares.SessionIDFromContext(r.Context())
	if !ok || sessionID == uuid.Nil {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	err := h.service.ChangePassword(r.Context(), user.ID, sessionID, req.CurrentPassword, req.NewPassword)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCurrentPassword):
			xerror.Write(w, r, xerror.InvalidCurrentPassword())
		case errors.Is(err, authstore.ErrNotFound):
			xerror.Write(w, r, xerror.Unauthorized())
		default:
			xerror.Write(w, r, xerror.Internal(err))
		}
		return
	}

	writeJSON(w, r, statusResponse{Status: "ok"})
}

// Me درخواست GET /v1/me را مدیریت می‌کند. کاربر احراز هویت‌شده را از context
// درخواست که توسط middlewares.AuthMiddleware پر شده برمی‌گرداند.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	writeJSON(w, r, meResponse{
		ID:          user.ID.String(),
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Role:        user.Role,
		IsActive:    user.IsActive,
	})
}

func newLoginResponse(result auth.LoginResult) loginResponse {
	return loginResponse{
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
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(dst); err != nil {
		xerror.Write(w, r, xerror.BadRequest())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, r *http.Request, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
