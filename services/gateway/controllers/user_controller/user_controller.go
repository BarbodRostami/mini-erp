// Package usercontroller نقاط انتهایی مدیریت کاربران توسط ادمین را ارائه می‌کند.
package usercontroller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/passwordhash"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

const (
	maxBodyBytes     = 1 << 20
	defaultListLimit = 50
	maxListLimit     = 100
)

// Store زیرمجموعه‌ای از authstore.Store است که مدیریت کاربران به آن نیاز دارد.
type Store interface {
	ListUsers(ctx context.Context, limit, offset int) ([]authstore.User, error)
	CreateUser(ctx context.Context, user authstore.User) (authstore.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (authstore.User, error)
	UpdateUser(ctx context.Context, id uuid.UUID, displayName, role string, isActive bool) (authstore.User, error)
}

// Handler نقاط انتهایی مدیریت کاربران را سرو می‌کند.
type Handler struct {
	store    Store
	validate *validator.Validate
}

// New یک Handler مدیریت کاربران می‌سازد.
func New(store Store) *Handler {
	return &Handler{
		store:    store,
		validate: xerror.NewValidator(),
	}
}

type createUserRequest struct {
	Username    string `json:"username" validate:"required,min=3"`
	Password    string `json:"password" validate:"required,min=6"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role" validate:"oneof=admin accountant viewer"`
}

type updateUserRequest struct {
	DisplayName *string `json:"display_name"`
	Role        *string `json:"role" validate:"omitempty,oneof=admin accountant viewer"`
	IsActive    *bool   `json:"is_active"`
}

type userResponse struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

type listUsersResponse struct {
	Items []userResponse `json:"items"`
}

// List درخواست GET /v1/users را مدیریت می‌کند و کاربران را با صفحه‌بندی
// limit/offset برمی‌گرداند. password_hash هرگز در پاسخ قرار نمی‌گیرد.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := parsePagination(r)
	if !ok {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	users, err := h.store.ListUsers(r.Context(), limit, offset)
	if err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	items := make([]userResponse, 0, len(users))
	for _, user := range users {
		items = append(items, newUserResponse(user))
	}
	writeJSON(w, r, http.StatusOK, listUsersResponse{Items: items})
}

// Create درخواست POST /v1/users را مدیریت می‌کند، نام کاربری را نرمال‌سازی
// می‌کند، رمز عبور را با argon2id هش می‌کند و کاربر جدید را با وضعیت 201
// برمی‌گرداند. تعارض نام کاربری پاسخ 409 می‌دهد.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Username = normalizeUsername(req.Username)
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	hash, err := passwordhash.Hash(req.Password)
	if err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	user, err := h.store.CreateUser(r.Context(), authstore.User{
		Username:     req.Username,
		PasswordHash: hash,
		DisplayName:  req.DisplayName,
		Role:         req.Role,
		IsActive:     true,
	})
	if err != nil {
		if errors.Is(err, authstore.ErrConflict) {
			xerror.Write(w, r, xerror.Conflict())
			return
		}
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	writeJSON(w, r, http.StatusCreated, newUserResponse(user))
}

// Update درخواست PATCH /v1/users/{id} را مدیریت می‌کند. فقط فیلدهای ارسالی
// به‌روزرسانی می‌شوند. ادمین نمی‌تواند حساب خودش را غیرفعال کند.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	var req updateUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	rawID := chi.URLParam(r, "id")
	if rawID == "" {
		rawID = r.PathValue("id")
	}
	id, err := uuid.Parse(rawID)
	if err != nil || id == uuid.Nil {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	currentUser, ok := middlewares.UserFromContext(r.Context())
	if !ok || currentUser.ID == uuid.Nil {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	user, err := h.store.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, authstore.ErrNotFound) {
			xerror.Write(w, r, xerror.NotFound())
			return
		}
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	displayName := user.DisplayName
	role := user.Role
	isActive := user.IsActive
	if req.DisplayName != nil {
		displayName = *req.DisplayName
	}
	if req.Role != nil {
		role = *req.Role
	}
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	if id == currentUser.ID && req.IsActive != nil && !*req.IsActive {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	updated, err := h.store.UpdateUser(r.Context(), id, displayName, role, isActive)
	if err != nil {
		if errors.Is(err, authstore.ErrNotFound) {
			xerror.Write(w, r, xerror.NotFound())
			return
		}
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	writeJSON(w, r, http.StatusOK, newUserResponse(updated))
}

func newUserResponse(user authstore.User) userResponse {
	return userResponse{
		ID:          user.ID.String(),
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Role:        user.Role,
		IsActive:    user.IsActive,
		CreatedAt:   user.CreatedAt,
	}
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func parsePagination(r *http.Request) (limit, offset int, ok bool) {
	limit = defaultListLimit
	offset = 0

	query := r.URL.Query()
	if raw := query.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, false
		}
		limit = value
	}
	if raw := query.Get("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, false
		}
		offset = value
	}

	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(dst); err != nil {
		xerror.Write(w, r, xerror.BadRequest())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
