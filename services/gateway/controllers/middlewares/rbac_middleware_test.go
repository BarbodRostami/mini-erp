package middlewares

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

func serveRequireRole(t *testing.T, roles []string, withUser bool, userRole string) (*httptest.ResponseRecorder, bool) {
	t.Helper()

	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		user, ok := UserFromContext(r.Context())
		if !ok || user.Role != userRole {
			t.Fatalf("next handler context user = %+v (ok=%v), want role %q", user, ok, userRole)
		}
		w.WriteHeader(http.StatusOK)
	})

	handler := requestid.Middleware(RequireRole(roles...)(next))
	req := httptest.NewRequest(http.MethodGet, "/v1/users", nil)
	if withUser {
		ctx := context.WithValue(req.Context(), userContextKey, authstore.User{
			ID:       uuid.New(),
			Username: "admin",
			Role:     userRole,
			IsActive: true,
		})
		req = req.WithContext(ctx)
	}
	req.Header.Set(requestid.Header, testRequestID)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec, called
}

func TestRequireRoleAllowsMatchingRole(t *testing.T) {
	rec, called := serveRequireRole(t, []string{authstore.RoleAdmin}, true, authstore.RoleAdmin)

	if rec.Code != http.StatusOK || !called {
		t.Fatalf("status = %d called=%v, want 200 and next called: %s", rec.Code, called, rec.Body.String())
	}
}

func TestRequireRoleAllowsOneOfMultipleRoles(t *testing.T) {
	roles := []string{authstore.RoleAdmin, authstore.RoleAccountant}
	rec, called := serveRequireRole(t, roles, true, authstore.RoleAccountant)

	if rec.Code != http.StatusOK || !called {
		t.Fatalf("status = %d called=%v, want 200 and next called: %s", rec.Code, called, rec.Body.String())
	}
}

func TestRequireRoleRejectsDisallowedRole(t *testing.T) {
	rec, called := serveRequireRole(t, []string{authstore.RoleAdmin}, true, authstore.RoleViewer)

	env := assertErrorEnvelope(t, rec, http.StatusForbidden, xerror.CodeForbidden)
	if called {
		t.Fatal("next handler must not be called when role is not allowed")
	}
	if env.Message == "" {
		t.Fatal("expected Persian forbidden message")
	}
}

func TestRequireRoleRejectsMissingContextUser(t *testing.T) {
	rec, called := serveRequireRole(t, []string{authstore.RoleAdmin}, false, "")

	assertErrorEnvelope(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized)
	if called {
		t.Fatal("next handler must not be called without user in context")
	}
}

func TestRequireRoleWithNoRolesRejectsAuthenticatedUser(t *testing.T) {
	rec, called := serveRequireRole(t, nil, true, authstore.RoleAdmin)

	assertErrorEnvelope(t, rec, http.StatusForbidden, xerror.CodeForbidden)
	if called {
		t.Fatal("next handler must not be called when no role is allowed")
	}
}
