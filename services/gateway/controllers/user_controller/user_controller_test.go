package usercontroller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/passwordhash"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

const testRequestID = "req-user-1"

type updateCall struct {
	id          uuid.UUID
	displayName string
	role        string
	isActive    bool
}

type fakeUserStore struct {
	authstore.Store

	users    map[uuid.UUID]authstore.User
	sessions map[uuid.UUID]authstore.Session

	getErrors map[uuid.UUID]error
	getCalls  []uuid.UUID

	listUsers []authstore.User
	listErr   error
	listCalls int
	gotLimit  int
	gotOffset int

	createCalls []authstore.User
	createdUser authstore.User
	createErr   error

	updateCalls []updateCall
	updatedUser authstore.User
	updateErr   error
}

var _ Store = (*fakeUserStore)(nil)

func (s *fakeUserStore) GetSessionByID(_ context.Context, id uuid.UUID) (authstore.Session, error) {
	session, ok := s.sessions[id]
	if !ok {
		return authstore.Session{}, authstore.ErrNotFound
	}
	return session, nil
}

func (s *fakeUserStore) GetUserByID(_ context.Context, id uuid.UUID) (authstore.User, error) {
	s.getCalls = append(s.getCalls, id)
	if err, ok := s.getErrors[id]; ok {
		return authstore.User{}, err
	}
	user, ok := s.users[id]
	if !ok {
		return authstore.User{}, authstore.ErrNotFound
	}
	return user, nil
}

func (s *fakeUserStore) ListUsers(_ context.Context, limit, offset int) ([]authstore.User, error) {
	s.listCalls++
	s.gotLimit = limit
	s.gotOffset = offset
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.listUsers, nil
}

func (s *fakeUserStore) CreateUser(_ context.Context, user authstore.User) (authstore.User, error) {
	s.createCalls = append(s.createCalls, user)
	if s.createErr != nil {
		return authstore.User{}, s.createErr
	}
	if s.createdUser.ID != uuid.Nil {
		s.users[s.createdUser.ID] = s.createdUser
		return s.createdUser, nil
	}
	now := time.Now().UTC()
	user.ID = uuid.New()
	user.CreatedAt = now
	user.UpdatedAt = now
	s.users[user.ID] = user
	return user, nil
}

func (s *fakeUserStore) UpdateUser(_ context.Context, id uuid.UUID, displayName, role string, isActive bool) (authstore.User, error) {
	s.updateCalls = append(s.updateCalls, updateCall{id: id, displayName: displayName, role: role, isActive: isActive})
	if s.updateErr != nil {
		return authstore.User{}, s.updateErr
	}
	if s.updatedUser.ID != uuid.Nil {
		s.users[s.updatedUser.ID] = s.updatedUser
		return s.updatedUser, nil
	}
	user, ok := s.users[id]
	if !ok {
		return authstore.User{}, authstore.ErrNotFound
	}
	user.DisplayName = displayName
	user.Role = role
	user.IsActive = isActive
	user.UpdatedAt = time.Now().UTC()
	s.users[id] = user
	return user, nil
}

type userFixture struct {
	handler     http.Handler
	store       *fakeUserStore
	signer      *auth.Signer
	admin       authstore.User
	viewer      authstore.User
	adminToken  string
	viewerToken string
}

func newUserFixture(t *testing.T) *userFixture {
	t.Helper()

	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := auth.NewSigner(key, auth.DefaultAccessTokenTTL)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	now := time.Now().UTC()
	admin := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: "argon2id-hash-must-not-leak",
		DisplayName:  "Administrator",
		Role:         authstore.RoleAdmin,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	viewer := authstore.User{
		ID:           uuid.New(),
		Username:     "viewer",
		PasswordHash: "argon2id-hash-viewer-must-not-leak",
		DisplayName:  "Viewer",
		Role:         authstore.RoleViewer,
		IsActive:     true,
		CreatedAt:    now.Add(time.Minute),
		UpdatedAt:    now.Add(time.Minute),
	}
	adminSession := authstore.Session{
		ID:               uuid.New(),
		UserID:           admin.ID,
		RefreshTokenHash: "refresh-admin",
		ExpiresAt:        now.Add(time.Hour),
		CreatedAt:        now,
	}
	viewerSession := authstore.Session{
		ID:               uuid.New(),
		UserID:           viewer.ID,
		RefreshTokenHash: "refresh-viewer",
		ExpiresAt:        now.Add(time.Hour),
		CreatedAt:        now,
	}

	store := &fakeUserStore{
		users:     map[uuid.UUID]authstore.User{admin.ID: admin, viewer.ID: viewer},
		sessions:  map[uuid.UUID]authstore.Session{adminSession.ID: adminSession, viewerSession.ID: viewerSession},
		getErrors: map[uuid.UUID]error{},
	}

	h := New(store)
	router := chi.NewRouter()
	router.Use(requestid.Middleware)
	router.Group(func(r chi.Router) {
		r.Use(middlewares.AuthMiddleware(store, signer.PublicKey()))
		r.Use(middlewares.RequireRole(authstore.RoleAdmin))
		r.Get("/v1/users", h.List)
		r.Post("/v1/users", h.Create)
		r.Patch("/v1/users/{id}", h.Update)
	})

	adminToken, err := signer.IssueAccessToken(admin, adminSession.ID)
	if err != nil {
		t.Fatalf("issue admin token: %v", err)
	}
	viewerToken, err := signer.IssueAccessToken(viewer, viewerSession.ID)
	if err != nil {
		t.Fatalf("issue viewer token: %v", err)
	}

	return &userFixture{
		handler:     router,
		store:       store,
		signer:      signer,
		admin:       admin,
		viewer:      viewer,
		adminToken:  adminToken,
		viewerToken: viewerToken,
	}
}

func (f *userFixture) do(t *testing.T, method, path, body, token, reqID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if reqID != "" {
		req.Header.Set(requestid.Header, reqID)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

type errorEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func assertControllerError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode xerror.Code, reqID string) errorEnvelope {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v; body=%s", err, rec.Body.String())
	}
	if env.Success {
		t.Fatal("expected success=false")
	}
	if env.Code != wantStatus || env.Code != xerror.Status(wantCode) {
		t.Fatalf("code = %d, want %d", env.Code, wantStatus)
	}
	if env.Message != xerror.Message(wantCode) {
		t.Fatalf("message = %q, want %q", env.Message, xerror.Message(wantCode))
	}
	if env.RequestID != reqID {
		t.Fatalf("request_id = %q, want %q", env.RequestID, reqID)
	}
	return env
}

type userBody struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

func assertUserResponseFields(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("decode user object: %v", err)
	}
	if len(fields) != 6 {
		t.Fatalf("user response has %d fields, want 6: %s", len(fields), raw)
	}
	for _, key := range []string{"id", "username", "display_name", "role", "is_active", "created_at"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("user response missing field %q: %s", key, raw)
		}
	}
	if strings.Contains(string(raw), "password") {
		t.Fatalf("user response leaked password field: %s", raw)
	}
}

func TestListUsersSuccess(t *testing.T) {
	f := newUserFixture(t)
	f.store.listUsers = []authstore.User{f.admin, f.viewer}

	rec := f.do(t, http.MethodGet, "/v1/users", "", f.adminToken, "req-list-1")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if f.store.listCalls != 1 || f.store.gotLimit != 50 || f.store.gotOffset != 0 {
		t.Fatalf("list calls = %d limit=%d offset=%d, want 1/50/0", f.store.listCalls, f.store.gotLimit, f.store.gotOffset)
	}

	var raw struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(raw.Items) != 2 {
		t.Fatalf("items = %d, want 2: %s", len(raw.Items), rec.Body.String())
	}
	for _, item := range raw.Items {
		assertUserResponseFields(t, item)
	}

	var body struct {
		Items []userBody `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode list body: %v", err)
	}
	if body.Items[0].ID != f.admin.ID.String() || body.Items[0].Username != "admin" ||
		body.Items[0].DisplayName != "Administrator" || body.Items[0].Role != authstore.RoleAdmin ||
		!body.Items[0].IsActive || !body.Items[0].CreatedAt.Equal(f.admin.CreatedAt) {
		t.Fatalf("unexpected first user: %+v", body.Items[0])
	}
	if body.Items[1].ID != f.viewer.ID.String() || body.Items[1].Username != "viewer" ||
		body.Items[1].Role != authstore.RoleViewer || !body.Items[1].CreatedAt.Equal(f.viewer.CreatedAt) {
		t.Fatalf("unexpected second user: %+v", body.Items[1])
	}
	if strings.Contains(rec.Body.String(), "argon2id-hash") || strings.Contains(rec.Body.String(), "password_hash") {
		t.Fatalf("list response leaked password hash: %s", rec.Body.String())
	}
}

func TestListUsersPagination(t *testing.T) {
	cases := []struct {
		query      string
		wantLimit  int
		wantOffset int
		wantEmpty  bool
	}{
		{query: "", wantLimit: 50, wantOffset: 0, wantEmpty: true},
		{query: "?limit=10&offset=20", wantLimit: 10, wantOffset: 20},
		{query: "?limit=500&offset=-5", wantLimit: 100, wantOffset: 0},
		{query: "?limit=0", wantLimit: 50, wantOffset: 0},
	}

	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			f := newUserFixture(t)
			rec := f.do(t, http.MethodGet, "/v1/users"+tc.query, "", f.adminToken, "req-list-page")

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			if f.store.gotLimit != tc.wantLimit || f.store.gotOffset != tc.wantOffset {
				t.Fatalf("limit=%d offset=%d, want %d/%d", f.store.gotLimit, f.store.gotOffset, tc.wantLimit, tc.wantOffset)
			}
			if tc.wantEmpty && !strings.Contains(rec.Body.String(), `"items":[]`) {
				t.Fatalf("expected empty items array, got %s", rec.Body.String())
			}
		})
	}
}

func TestListUsersInvalidPagination(t *testing.T) {
	for _, query := range []string{"?limit=abc", "?offset=xyz"} {
		t.Run(query, func(t *testing.T) {
			f := newUserFixture(t)
			rec := f.do(t, http.MethodGet, "/v1/users"+query, "", f.adminToken, "req-list-bad")

			assertControllerError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "req-list-bad")
			if f.store.listCalls != 0 {
				t.Fatalf("list calls = %d, want 0", f.store.listCalls)
			}
		})
	}
}

func TestListUsersStoreError(t *testing.T) {
	f := newUserFixture(t)
	f.store.listErr = errors.New("raw list database detail")

	rec := f.do(t, http.MethodGet, "/v1/users", "", f.adminToken, "req-list-err")

	assertControllerError(t, rec, http.StatusInternalServerError, xerror.CodeInternal, "req-list-err")
	if strings.Contains(rec.Body.String(), "raw list database detail") {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}

func TestCreateUserSuccess(t *testing.T) {
	f := newUserFixture(t)
	createdAt := time.Now().UTC()
	f.store.createdUser = authstore.User{
		ID:           uuid.New(),
		Username:     "newuser",
		PasswordHash: "argon2id-hash-must-not-leak",
		DisplayName:  "کاربر جدید",
		Role:         authstore.RoleAccountant,
		IsActive:     true,
		CreatedAt:    createdAt,
		UpdatedAt:    createdAt,
	}

	body := `{"username":"  NewUser ","password":"secret123","display_name":"کاربر جدید","role":"accountant"}`
	rec := f.do(t, http.MethodPost, "/v1/users", body, f.adminToken, "req-create-1")

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if len(f.store.createCalls) != 1 {
		t.Fatalf("create calls = %d, want 1", len(f.store.createCalls))
	}
	got := f.store.createCalls[0]
	if got.Username != "newuser" || got.DisplayName != "کاربر جدید" || got.Role != authstore.RoleAccountant || !got.IsActive {
		t.Fatalf("unexpected created user input: %+v", got)
	}
	if got.PasswordHash == "" || got.PasswordHash == "secret123" {
		t.Fatalf("password was not hashed: %q", got.PasswordHash)
	}
	ok, err := passwordhash.Verify("secret123", got.PasswordHash)
	if err != nil || !ok {
		t.Fatalf("password hash does not verify: ok=%v err=%v", ok, err)
	}

	assertUserResponseFields(t, json.RawMessage(rec.Body.String()))
	var gotResp userBody
	if err := json.Unmarshal(rec.Body.Bytes(), &gotResp); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if gotResp.ID != f.store.createdUser.ID.String() || gotResp.Username != "newuser" ||
		gotResp.DisplayName != "کاربر جدید" || gotResp.Role != authstore.RoleAccountant ||
		!gotResp.IsActive || !gotResp.CreatedAt.Equal(createdAt) {
		t.Fatalf("unexpected create response: %+v", gotResp)
	}
	if strings.Contains(rec.Body.String(), "secret123") || strings.Contains(rec.Body.String(), "argon2id-hash") {
		t.Fatalf("create response leaked password data: %s", rec.Body.String())
	}
}

func TestCreateUserConflict(t *testing.T) {
	f := newUserFixture(t)
	f.store.createErr = fmt.Errorf("wrapped: %w", authstore.ErrConflict)

	body := `{"username":"newuser","password":"secret123","display_name":"New","role":"viewer"}`
	rec := f.do(t, http.MethodPost, "/v1/users", body, f.adminToken, "req-create-conflict")

	assertControllerError(t, rec, http.StatusConflict, xerror.CodeConflict, "req-create-conflict")
	if len(f.store.createCalls) != 1 {
		t.Fatalf("create calls = %d, want 1", len(f.store.createCalls))
	}
	if strings.Contains(rec.Body.String(), "wrapped:") {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}

func TestCreateUserValidationErrors(t *testing.T) {
	const (
		requiredMsg  = "این فیلد الزامی است."
		roleOneOfMsg = "مقدار این فیلد باید یکی از مقادیر مجاز (admin، accountant، viewer) باشد."
		usernameMin  = "طول این فیلد نباید کمتر از 3 کاراکتر باشد."
		passwordMin  = "طول این فیلد نباید کمتر از 6 کاراکتر باشد."
	)
	cases := []struct {
		name         string
		body         string
		wantFields   map[string]string
		expectFields bool
	}{
		{
			name: "missing all fields",
			body: `{}`,
			wantFields: map[string]string{
				"username": requiredMsg,
				"password": requiredMsg,
				"role":     roleOneOfMsg,
			},
			expectFields: true,
		},
		{
			name: "short username",
			body: `{"username":"ab","password":"secret123","role":"viewer"}`,
			wantFields: map[string]string{
				"username": usernameMin,
			},
			expectFields: true,
		},
		{
			name: "short username after normalization",
			body: `{"username":"  ab  ","password":"secret123","role":"viewer"}`,
			wantFields: map[string]string{
				"username": usernameMin,
			},
			expectFields: true,
		},
		{
			name: "short password",
			body: `{"username":"newuser","password":"12345","role":"viewer"}`,
			wantFields: map[string]string{
				"password": passwordMin,
			},
			expectFields: true,
		},
		{
			name: "invalid role",
			body: `{"username":"newuser","password":"secret123","role":"owner"}`,
			wantFields: map[string]string{
				"role": roleOneOfMsg,
			},
			expectFields: true,
		},
		{
			name: "invalid json",
			body: `{"username":`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserFixture(t)
			rec := f.do(t, http.MethodPost, "/v1/users", tc.body, f.adminToken, "req-create-val")

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			if len(f.store.createCalls) != 0 {
				t.Fatalf("create calls = %d, want 0", len(f.store.createCalls))
			}
			if !tc.expectFields {
				env := assertControllerError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "req-create-val")
				if len(env.Fields) != 0 {
					t.Fatalf("expected no fields, got %v", env.Fields)
				}
				return
			}
			env := assertControllerError(t, rec, http.StatusBadRequest, xerror.CodeValidation, "req-create-val")
			if len(env.Fields) != len(tc.wantFields) {
				t.Fatalf("fields = %v, want %v", env.Fields, tc.wantFields)
			}
			for field, want := range tc.wantFields {
				if env.Fields[field] != want {
					t.Fatalf("fields[%q] = %q, want %q", field, env.Fields[field], want)
				}
			}
		})
	}
}

func TestCreateUserInternalError(t *testing.T) {
	f := newUserFixture(t)
	f.store.createErr = errors.New("raw insert database detail")

	body := `{"username":"newuser","password":"secret123","display_name":"New","role":"viewer"}`
	rec := f.do(t, http.MethodPost, "/v1/users", body, f.adminToken, "req-create-err")

	assertControllerError(t, rec, http.StatusInternalServerError, xerror.CodeInternal, "req-create-err")
	if strings.Contains(rec.Body.String(), "raw insert database detail") {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}

func TestUpdateUserSuccess(t *testing.T) {
	f := newUserFixture(t)

	body := `{"display_name":"Updated Name","role":"accountant","is_active":false}`
	rec := f.do(t, http.MethodPatch, "/v1/users/"+f.viewer.ID.String(), body, f.adminToken, "req-update-1")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(f.store.updateCalls) != 1 {
		t.Fatalf("update calls = %d, want 1", len(f.store.updateCalls))
	}
	call := f.store.updateCalls[0]
	if call.id != f.viewer.ID || call.displayName != "Updated Name" || call.role != authstore.RoleAccountant || call.isActive {
		t.Fatalf("unexpected update call: %+v", call)
	}

	assertUserResponseFields(t, json.RawMessage(rec.Body.String()))
	var got userBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode update response: %v", err)
	}
	if got.ID != f.viewer.ID.String() || got.DisplayName != "Updated Name" ||
		got.Role != authstore.RoleAccountant || got.IsActive {
		t.Fatalf("unexpected update response: %+v", got)
	}
	if strings.Contains(rec.Body.String(), "argon2id-hash") {
		t.Fatalf("update response leaked password hash: %s", rec.Body.String())
	}
}

func TestUpdateUserPartialFieldsPreservesOthers(t *testing.T) {
	f := newUserFixture(t)

	rec := f.do(t, http.MethodPatch, "/v1/users/"+f.viewer.ID.String(), `{"display_name":"Only Name"}`, f.adminToken, "req-update-partial")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(f.store.updateCalls) != 1 {
		t.Fatalf("update calls = %d, want 1", len(f.store.updateCalls))
	}
	call := f.store.updateCalls[0]
	if call.displayName != "Only Name" || call.role != f.viewer.Role || call.isActive != f.viewer.IsActive {
		t.Fatalf("unexpected partial update call: %+v", call)
	}
}

func TestUpdateUserCannotDeactivateSelf(t *testing.T) {
	for _, body := range []string{`{"is_active":false}`, `{"display_name":"Still Admin","is_active":false}`} {
		t.Run(body, func(t *testing.T) {
			f := newUserFixture(t)
			rec := f.do(t, http.MethodPatch, "/v1/users/"+f.admin.ID.String(), body, f.adminToken, "req-self-off")

			assertControllerError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "req-self-off")
			if len(f.store.updateCalls) != 0 {
				t.Fatalf("update calls = %d, want 0", len(f.store.updateCalls))
			}
		})
	}
}

func TestUpdateUserInvalidID(t *testing.T) {
	for _, id := range []string{"not-a-uuid", uuid.Nil.String()} {
		t.Run(id, func(t *testing.T) {
			f := newUserFixture(t)
			rec := f.do(t, http.MethodPatch, "/v1/users/"+id, `{"display_name":"X"}`, f.adminToken, "req-update-badid")

			assertControllerError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "req-update-badid")
			if len(f.store.updateCalls) != 0 {
				t.Fatalf("update calls = %d, want 0", len(f.store.updateCalls))
			}
		})
	}
}

func TestUpdateUserNotFound(t *testing.T) {
	f := newUserFixture(t)
	missingID := uuid.New()

	rec := f.do(t, http.MethodPatch, "/v1/users/"+missingID.String(), `{"display_name":"X"}`, f.adminToken, "req-update-404")

	assertControllerError(t, rec, http.StatusNotFound, xerror.CodeNotFound, "req-update-404")
	if len(f.store.updateCalls) != 0 {
		t.Fatalf("update calls = %d, want 0", len(f.store.updateCalls))
	}
}

func TestUpdateUserValidationErrors(t *testing.T) {
	const roleOneOfMsg = "مقدار این فیلد باید یکی از مقادیر مجاز (admin، accountant، viewer) باشد."
	f := newUserFixture(t)

	for _, tc := range []struct {
		name      string
		body      string
		wantField string
		wantMsg   string
		wantCode  xerror.Code
	}{
		{name: "invalid role", body: `{"role":"owner"}`, wantField: "role", wantMsg: roleOneOfMsg, wantCode: xerror.CodeValidation},
		{name: "empty role", body: `{"role":""}`, wantField: "role", wantMsg: roleOneOfMsg, wantCode: xerror.CodeValidation},
		{name: "invalid json", body: `{"role":`, wantCode: xerror.CodeBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.do(t, http.MethodPatch, "/v1/users/"+f.viewer.ID.String(), tc.body, f.adminToken, "req-update-val")
			env := assertControllerError(t, rec, http.StatusBadRequest, tc.wantCode, "req-update-val")
			if tc.wantField != "" && env.Fields[tc.wantField] != tc.wantMsg {
				t.Fatalf("fields = %v, want %s=%q", env.Fields, tc.wantField, tc.wantMsg)
			}
		})
	}
	if len(f.store.updateCalls) != 0 {
		t.Fatalf("update calls = %d, want 0", len(f.store.updateCalls))
	}
}

func TestUpdateUserStoreErrors(t *testing.T) {
	t.Run("get error", func(t *testing.T) {
		f := newUserFixture(t)
		f.store.getErrors[f.viewer.ID] = errors.New("raw get user detail")

		rec := f.do(t, http.MethodPatch, "/v1/users/"+f.viewer.ID.String(), `{"display_name":"X"}`, f.adminToken, "req-update-geterr")

		assertControllerError(t, rec, http.StatusInternalServerError, xerror.CodeInternal, "req-update-geterr")
		if strings.Contains(rec.Body.String(), "raw get user detail") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}
	})

	t.Run("update error", func(t *testing.T) {
		f := newUserFixture(t)
		f.store.updateErr = errors.New("raw update user detail")

		rec := f.do(t, http.MethodPatch, "/v1/users/"+f.viewer.ID.String(), `{"display_name":"X"}`, f.adminToken, "req-update-err")

		assertControllerError(t, rec, http.StatusInternalServerError, xerror.CodeInternal, "req-update-err")
		if strings.Contains(rec.Body.String(), "raw update user detail") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}
	})

	t.Run("update not found", func(t *testing.T) {
		f := newUserFixture(t)
		f.store.updateErr = fmt.Errorf("wrapped: %w", authstore.ErrNotFound)

		rec := f.do(t, http.MethodPatch, "/v1/users/"+f.viewer.ID.String(), `{"display_name":"X"}`, f.adminToken, "req-update-gone")

		assertControllerError(t, rec, http.StatusNotFound, xerror.CodeNotFound, "req-update-gone")
	})
}

func TestUsersRoutesRequireAdmin(t *testing.T) {
	validCreate := `{"username":"newuser","password":"secret123","display_name":"New","role":"viewer"}`

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: "/v1/users"},
		{method: http.MethodPost, path: "/v1/users", body: validCreate},
		{method: http.MethodPatch, path: "/v1/users/:id", body: `{"display_name":"X"}`},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			t.Run("non-admin forbidden", func(t *testing.T) {
				f := newUserFixture(t)
				path := strings.Replace(tc.path, ":id", f.viewer.ID.String(), 1)
				rec := f.do(t, tc.method, path, tc.body, f.viewerToken, "req-users-forbidden")

				assertControllerError(t, rec, http.StatusForbidden, xerror.CodeForbidden, "req-users-forbidden")
				if f.store.listCalls != 0 || len(f.store.createCalls) != 0 || len(f.store.updateCalls) != 0 {
					t.Fatalf("store must not be called for non-admin: list=%d create=%d update=%d",
						f.store.listCalls, len(f.store.createCalls), len(f.store.updateCalls))
				}
			})

			t.Run("missing token unauthorized", func(t *testing.T) {
				f := newUserFixture(t)
				path := strings.Replace(tc.path, ":id", f.viewer.ID.String(), 1)
				rec := f.do(t, tc.method, path, tc.body, "", "req-users-noauth")

				assertControllerError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "req-users-noauth")
				if f.store.listCalls != 0 || len(f.store.createCalls) != 0 || len(f.store.updateCalls) != 0 {
					t.Fatalf("store must not be called without auth: list=%d create=%d update=%d",
						f.store.listCalls, len(f.store.createCalls), len(f.store.updateCalls))
				}
			})
		})
	}
}
