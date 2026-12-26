package authstore

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type rowFunc func(dest ...any) error

func (f rowFunc) Scan(dest ...any) error { return f(dest...) }

func errorRow(err error) pgx.Row {
	return rowFunc(func(dest ...any) error { return err })
}

func scanInto(dest []any, values ...any) error {
	if len(dest) != len(values) {
		return fmt.Errorf("scan: got %d destinations, want %d", len(dest), len(values))
	}
	for i, target := range dest {
		value := values[i]
		switch d := target.(type) {
		case *uuid.UUID:
			v, ok := value.(uuid.UUID)
			if !ok {
				return fmt.Errorf("scan: cannot assign %T to *uuid.UUID", value)
			}
			*d = v
		case *string:
			v, ok := value.(string)
			if !ok {
				return fmt.Errorf("scan: cannot assign %T to *string", value)
			}
			*d = v
		case *bool:
			v, ok := value.(bool)
			if !ok {
				return fmt.Errorf("scan: cannot assign %T to *bool", value)
			}
			*d = v
		case *time.Time:
			v, ok := value.(time.Time)
			if !ok {
				return fmt.Errorf("scan: cannot assign %T to *time.Time", value)
			}
			*d = v
		case **time.Time:
			if value == nil {
				*d = nil
				continue
			}
			v, ok := value.(time.Time)
			if !ok {
				return fmt.Errorf("scan: cannot assign %T to **time.Time", value)
			}
			tv := v
			*d = &tv
		default:
			return fmt.Errorf("scan: unsupported destination type %T", target)
		}
	}
	return nil
}

func userRow(u User) pgx.Row {
	return rowFunc(func(dest ...any) error {
		return scanInto(dest,
			u.ID, u.Username, u.PasswordHash, u.DisplayName, u.Role, u.IsActive, u.CreatedAt, u.UpdatedAt)
	})
}

func sessionRow(s Session) pgx.Row {
	var revoked any
	if s.RevokedAt != nil {
		revoked = *s.RevokedAt
	}
	return rowFunc(func(dest ...any) error {
		return scanInto(dest,
			s.ID, s.UserID, s.RefreshTokenHash, s.ExpiresAt, revoked, s.CreatedAt)
	})
}

type fakeRows struct {
	rows   []pgx.Row
	idx    int
	err    error
	closed bool
}

func (r *fakeRows) Close()                                       { r.closed = true }
func (r *fakeRows) Err() error                                   { return r.err }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeRows) TypeMap() *pgtype.Map                         { return nil }

func (r *fakeRows) Next() bool {
	if r.idx >= len(r.rows) {
		r.closed = true
		return false
	}
	r.idx++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	if r.idx == 0 || r.idx > len(r.rows) {
		return errors.New("scan called without next")
	}
	return r.rows[r.idx-1].Scan(dest...)
}

type fakeDB struct {
	queryRow func(ctx context.Context, sql string, args ...any) pgx.Row
	query    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	exec     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (f *fakeDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if f.queryRow == nil {
		return errorRow(errors.New("unexpected QueryRow call"))
	}
	return f.queryRow(ctx, sql, args...)
}

func (f *fakeDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if f.query == nil {
		return nil, errors.New("unexpected Query call")
	}
	return f.query(ctx, sql, args...)
}

func (f *fakeDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if f.exec == nil {
		return pgconn.CommandTag{}, errors.New("unexpected Exec call")
	}
	return f.exec(ctx, sql, args...)
}

func newTestStore(db *fakeDB) *PGStore {
	return &PGStore{db: db}
}

func assertArgs(t *testing.T, args []any, want ...any) {
	t.Helper()
	if len(args) != len(want) {
		t.Fatalf("query args = %d, want %d (%v)", len(args), len(want), args)
	}
	for i := range want {
		if !reflect.DeepEqual(args[i], want[i]) {
			t.Fatalf("arg[%d] = %#v, want %#v", i, args[i], want[i])
		}
	}
}

func TestRoleConstants(t *testing.T) {
	if RoleAdmin != "admin" || RoleAccountant != "accountant" || RoleViewer != "viewer" {
		t.Fatalf("unexpected roles: admin=%q accountant=%q viewer=%q", RoleAdmin, RoleAccountant, RoleViewer)
	}
}

func TestQueriesTargetGatewaySchema(t *testing.T) {
	userQueries := []string{
		queryCreateUser, queryGetUserByID, queryGetUserByUsername,
		queryListUsers, queryUpdateUser, queryUpdateUserPassword,
	}
	for _, q := range userQueries {
		if !strings.Contains(q, "gateway.users") {
			t.Errorf("user query does not target gateway.users: %s", q)
		}
	}
	sessionQueries := []string{
		queryCreateSession, queryGetSessionByID, queryGetSessionByRefreshHash,
		queryUpdateSessionRefresh, queryRevokeSession, queryRevokeUserSessionsExcept,
	}
	for _, q := range sessionQueries {
		if !strings.Contains(q, "gateway.sessions") {
			t.Errorf("session query does not target gateway.sessions: %s", q)
		}
	}
	for _, q := range []string{queryUpdateUser, queryUpdateUserPassword} {
		if !strings.Contains(q, "updated_at = now()") {
			t.Errorf("user update query does not bump updated_at: %s", q)
		}
	}
}

func TestMapError(t *testing.T) {
	if err := mapError("op", nil); err != nil {
		t.Fatalf("mapError(nil) = %v, want nil", err)
	}

	for _, err := range []error{pgx.ErrNoRows, fmt.Errorf("wrapped: %w", pgx.ErrNoRows)} {
		got := mapError("get user", err)
		if !errors.Is(got, ErrNotFound) {
			t.Fatalf("mapError(%v) = %v, want ErrNotFound", err, got)
		}
		if errors.Is(got, ErrConflict) {
			t.Fatalf("mapError(%v) = %v, must not be ErrConflict", err, got)
		}
		if !strings.Contains(got.Error(), "get user") {
			t.Fatalf("mapError() = %q, want operation in message", got)
		}
	}

	uniqueErr := &pgconn.PgError{Code: uniqueViolationCode, Message: "duplicate key"}
	for _, err := range []error{uniqueErr, fmt.Errorf("wrapped: %w", uniqueErr)} {
		got := mapError("create user", err)
		if !errors.Is(got, ErrConflict) {
			t.Fatalf("mapError(%v) = %v, want ErrConflict", err, got)
		}
		if errors.Is(got, ErrNotFound) {
			t.Fatalf("mapError(%v) = %v, must not be ErrNotFound", err, got)
		}
		if strings.Contains(got.Error(), "duplicate key") {
			t.Fatalf("conflict error must not leak database detail: %v", got)
		}
	}

	fkErr := &pgconn.PgError{Code: "23503", Message: "foreign key violation"}
	got := mapError("create session", fkErr)
	if errors.Is(got, ErrNotFound) || errors.Is(got, ErrConflict) {
		t.Fatalf("mapError(fk) = %v, want generic wrapped error", got)
	}
	var pgErr *pgconn.PgError
	if !errors.As(got, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("mapError(fk) = %v, want wrapped PgError", got)
	}

	boom := errors.New("boom")
	if got := mapError("list users", boom); !errors.Is(got, boom) {
		t.Fatalf("mapError(boom) = %v, want wrapped boom", got)
	}
}

func TestNormalizeListParams(t *testing.T) {
	cases := []struct {
		limit, offset         int
		wantLimit, wantOffset int
	}{
		{limit: 0, offset: 0, wantLimit: defaultListLimit, wantOffset: 0},
		{limit: -1, offset: -5, wantLimit: defaultListLimit, wantOffset: 0},
		{limit: 10, offset: 20, wantLimit: 10, wantOffset: 20},
		{limit: maxListLimit + 1, offset: 7, wantLimit: maxListLimit, wantOffset: 7},
		{limit: maxListLimit, offset: 0, wantLimit: maxListLimit, wantOffset: 0},
	}
	for _, tc := range cases {
		limit, offset := normalizeListParams(tc.limit, tc.offset)
		if limit != tc.wantLimit || offset != tc.wantOffset {
			t.Errorf("normalizeListParams(%d, %d) = (%d, %d), want (%d, %d)",
				tc.limit, tc.offset, limit, offset, tc.wantLimit, tc.wantOffset)
		}
	}
}

func TestNewRejectsNilPool(t *testing.T) {
	store, err := New(nil)
	if err == nil {
		t.Fatal("New(nil) error = nil, want error")
	}
	if store != nil {
		t.Fatalf("New(nil) = %v, want nil", store)
	}
}

func TestCreateUser(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	input := User{
		ID:           uuid.New(),
		Username:     "alice",
		PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		DisplayName:  "Alice",
		Role:         RoleAdmin,
		IsActive:     true,
		CreatedAt:    now.Add(-time.Hour),
		UpdatedAt:    now.Add(-time.Hour),
	}
	var generated uuid.UUID
	db := &fakeDB{queryRow: func(_ context.Context, sql string, args ...any) pgx.Row {
		if sql != queryCreateUser {
			t.Errorf("sql = %q, want queryCreateUser", sql)
		}
		if len(args) != 6 {
			t.Errorf("args = %d, want 6", len(args))
			return errorRow(errors.New("bad args"))
		}
		id, ok := args[0].(uuid.UUID)
		if !ok || id == uuid.Nil || id == input.ID {
			t.Errorf("args[0] = %#v, want newly generated UUID", args[0])
			return errorRow(errors.New("bad id"))
		}
		generated = id
		assertArgs(t, args[1:], input.Username, input.PasswordHash, input.DisplayName, input.Role, input.IsActive)
		created := input
		created.ID = id
		created.CreatedAt = now
		created.UpdatedAt = now
		return userRow(created)
	}}

	got, err := newTestStore(db).CreateUser(context.Background(), input)
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	want := input
	want.ID = generated
	want.CreatedAt = now
	want.UpdatedAt = now
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CreateUser() = %+v, want %+v", got, want)
	}
}

func TestCreateUserConflict(t *testing.T) {
	db := &fakeDB{queryRow: func(context.Context, string, ...any) pgx.Row {
		return errorRow(&pgconn.PgError{Code: uniqueViolationCode, Message: "duplicate username"})
	}}
	got, err := newTestStore(db).CreateUser(context.Background(), User{Username: "taken"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("CreateUser() error = %v, want ErrConflict", err)
	}
	if got != (User{}) {
		t.Fatalf("CreateUser() = %+v, want zero User", got)
	}
}

func TestGetUserByID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	id := uuid.New()
	want := User{
		ID: id, Username: "alice", PasswordHash: "hash", DisplayName: "Alice",
		Role: RoleAccountant, IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	db := &fakeDB{queryRow: func(_ context.Context, sql string, args ...any) pgx.Row {
		if sql != queryGetUserByID {
			t.Errorf("sql = %q, want queryGetUserByID", sql)
		}
		assertArgs(t, args, id)
		return userRow(want)
	}}

	got, err := newTestStore(db).GetUserByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetUserByID() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetUserByID() = %+v, want %+v", got, want)
	}
}

func TestGetUserByIDNotFound(t *testing.T) {
	db := &fakeDB{queryRow: func(context.Context, string, ...any) pgx.Row {
		return errorRow(pgx.ErrNoRows)
	}}
	got, err := newTestStore(db).GetUserByID(context.Background(), uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUserByID() error = %v, want ErrNotFound", err)
	}
	if got != (User{}) {
		t.Fatalf("GetUserByID() = %+v, want zero User", got)
	}
}

func TestGetUserByUsername(t *testing.T) {
	want := User{ID: uuid.New(), Username: "bob", PasswordHash: "hash", Role: RoleViewer}
	db := &fakeDB{queryRow: func(_ context.Context, sql string, args ...any) pgx.Row {
		if sql != queryGetUserByUsername {
			t.Errorf("sql = %q, want queryGetUserByUsername", sql)
		}
		assertArgs(t, args, "bob")
		return userRow(want)
	}}

	got, err := newTestStore(db).GetUserByUsername(context.Background(), "bob")
	if err != nil {
		t.Fatalf("GetUserByUsername() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetUserByUsername() = %+v, want %+v", got, want)
	}

	missing := &fakeDB{queryRow: func(context.Context, string, ...any) pgx.Row {
		return errorRow(pgx.ErrNoRows)
	}}
	if _, err := newTestStore(missing).GetUserByUsername(context.Background(), "nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUserByUsername(missing) error = %v, want ErrNotFound", err)
	}
}

func TestListUsers(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	first := User{ID: uuid.New(), Username: "alice", PasswordHash: "h1", Role: RoleAdmin, IsActive: true, CreatedAt: now, UpdatedAt: now}
	second := User{ID: uuid.New(), Username: "bob", PasswordHash: "h2", Role: RoleViewer, CreatedAt: now.Add(time.Minute), UpdatedAt: now}
	rows := &fakeRows{rows: []pgx.Row{userRow(first), userRow(second)}}
	db := &fakeDB{query: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
		if sql != queryListUsers {
			t.Errorf("sql = %q, want queryListUsers", sql)
		}
		assertArgs(t, args, 10, 20)
		return rows, nil
	}}

	got, err := newTestStore(db).ListUsers(context.Background(), 10, 20)
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if want := []User{first, second}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ListUsers() = %+v, want %+v", got, want)
	}
	if !rows.closed {
		t.Fatal("ListUsers() did not close rows")
	}
}

func TestListUsersNormalizesPagination(t *testing.T) {
	rows := &fakeRows{}
	db := &fakeDB{query: func(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
		assertArgs(t, args, defaultListLimit, 0)
		return rows, nil
	}}

	got, err := newTestStore(db).ListUsers(context.Background(), -5, -10)
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("ListUsers(empty) = %#v, want non-nil empty slice", got)
	}
}

func TestListUsersErrors(t *testing.T) {
	t.Run("query error", func(t *testing.T) {
		boom := errors.New("query boom")
		db := &fakeDB{query: func(context.Context, string, ...any) (pgx.Rows, error) {
			return nil, boom
		}}
		got, err := newTestStore(db).ListUsers(context.Background(), 10, 0)
		if !errors.Is(err, boom) {
			t.Fatalf("ListUsers() error = %v, want wrapped boom", err)
		}
		if got != nil {
			t.Fatalf("ListUsers() = %+v, want nil", got)
		}
	})

	t.Run("scan error", func(t *testing.T) {
		scanErr := errors.New("scan boom")
		rows := &fakeRows{rows: []pgx.Row{errorRow(scanErr)}}
		db := &fakeDB{query: func(context.Context, string, ...any) (pgx.Rows, error) {
			return rows, nil
		}}
		got, err := newTestStore(db).ListUsers(context.Background(), 10, 0)
		if !errors.Is(err, scanErr) {
			t.Fatalf("ListUsers() error = %v, want wrapped scan boom", err)
		}
		if got != nil {
			t.Fatalf("ListUsers() = %+v, want nil", got)
		}
		if !rows.closed {
			t.Fatal("ListUsers() did not close rows on scan error")
		}
	})

	t.Run("rows error", func(t *testing.T) {
		rowsErr := errors.New("rows boom")
		rows := &fakeRows{err: rowsErr}
		db := &fakeDB{query: func(context.Context, string, ...any) (pgx.Rows, error) {
			return rows, nil
		}}
		got, err := newTestStore(db).ListUsers(context.Background(), 10, 0)
		if !errors.Is(err, rowsErr) {
			t.Fatalf("ListUsers() error = %v, want wrapped rows boom", err)
		}
		if got != nil {
			t.Fatalf("ListUsers() = %+v, want nil", got)
		}
	})
}

func TestUpdateUser(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	id := uuid.New()
	want := User{
		ID: id, Username: "alice", PasswordHash: "hash", DisplayName: "Alice Updated",
		Role: RoleViewer, IsActive: false, CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
	}
	db := &fakeDB{queryRow: func(_ context.Context, sql string, args ...any) pgx.Row {
		if sql != queryUpdateUser {
			t.Errorf("sql = %q, want queryUpdateUser", sql)
		}
		assertArgs(t, args, id, "Alice Updated", RoleViewer, false)
		return userRow(want)
	}}

	got, err := newTestStore(db).UpdateUser(context.Background(), id, "Alice Updated", RoleViewer, false)
	if err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("UpdateUser() = %+v, want %+v", got, want)
	}

	missing := &fakeDB{queryRow: func(context.Context, string, ...any) pgx.Row {
		return errorRow(pgx.ErrNoRows)
	}}
	if _, err := newTestStore(missing).UpdateUser(context.Background(), id, "x", RoleViewer, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateUser(missing) error = %v, want ErrNotFound", err)
	}
}

func TestUpdateUserPassword(t *testing.T) {
	id := uuid.New()
	const newHash = "$argon2id$new-hash"

	t.Run("success", func(t *testing.T) {
		db := &fakeDB{exec: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if sql != queryUpdateUserPassword {
				t.Errorf("sql = %q, want queryUpdateUserPassword", sql)
			}
			assertArgs(t, args, id, newHash)
			return pgconn.NewCommandTag("UPDATE 1"), nil
		}}
		if err := newTestStore(db).UpdateUserPassword(context.Background(), id, newHash); err != nil {
			t.Fatalf("UpdateUserPassword() error = %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		db := &fakeDB{exec: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		}}
		if err := newTestStore(db).UpdateUserPassword(context.Background(), id, newHash); !errors.Is(err, ErrNotFound) {
			t.Fatalf("UpdateUserPassword() error = %v, want ErrNotFound", err)
		}
	})

	t.Run("exec error", func(t *testing.T) {
		boom := errors.New("exec boom")
		db := &fakeDB{exec: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, boom
		}}
		if err := newTestStore(db).UpdateUserPassword(context.Background(), id, newHash); !errors.Is(err, boom) {
			t.Fatalf("UpdateUserPassword() error = %v, want wrapped boom", err)
		}
	})
}

func TestCreateSession(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	expiresAt := now.Add(24 * time.Hour)
	oldRevoked := now.Add(-time.Hour)
	input := Session{
		ID:               uuid.New(),
		UserID:           uuid.New(),
		RefreshTokenHash: "refresh-hash",
		ExpiresAt:        expiresAt,
		RevokedAt:        &oldRevoked,
		CreatedAt:        now.Add(-time.Hour),
	}
	var generated uuid.UUID
	db := &fakeDB{queryRow: func(_ context.Context, sql string, args ...any) pgx.Row {
		if sql != queryCreateSession {
			t.Errorf("sql = %q, want queryCreateSession", sql)
		}
		if len(args) != 4 {
			t.Errorf("args = %d, want 4", len(args))
			return errorRow(errors.New("bad args"))
		}
		id, ok := args[0].(uuid.UUID)
		if !ok || id == uuid.Nil || id == input.ID {
			t.Errorf("args[0] = %#v, want newly generated UUID", args[0])
			return errorRow(errors.New("bad id"))
		}
		generated = id
		assertArgs(t, args[1:], input.UserID, input.RefreshTokenHash, input.ExpiresAt)
		return sessionRow(Session{
			ID:               id,
			UserID:           input.UserID,
			RefreshTokenHash: input.RefreshTokenHash,
			ExpiresAt:        input.ExpiresAt,
			RevokedAt:        nil,
			CreatedAt:        now,
		})
	}}

	got, err := newTestStore(db).CreateSession(context.Background(), input)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	want := Session{
		ID:               generated,
		UserID:           input.UserID,
		RefreshTokenHash: input.RefreshTokenHash,
		ExpiresAt:        input.ExpiresAt,
		RevokedAt:        nil,
		CreatedAt:        now,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CreateSession() = %+v, want %+v", got, want)
	}
}

func TestCreateSessionConflict(t *testing.T) {
	db := &fakeDB{queryRow: func(context.Context, string, ...any) pgx.Row {
		return errorRow(&pgconn.PgError{Code: uniqueViolationCode})
	}}
	got, err := newTestStore(db).CreateSession(context.Background(), Session{
		UserID:           uuid.New(),
		RefreshTokenHash: "duplicate-hash",
		ExpiresAt:        time.Now().Add(time.Hour),
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("CreateSession() error = %v, want ErrConflict", err)
	}
	if got != (Session{}) {
		t.Fatalf("CreateSession() = %+v, want zero Session", got)
	}
}

func TestGetSessionByID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	revokedAt := now.Add(time.Minute)
	want := Session{
		ID:               uuid.New(),
		UserID:           uuid.New(),
		RefreshTokenHash: "hash",
		ExpiresAt:        now.Add(time.Hour),
		RevokedAt:        &revokedAt,
		CreatedAt:        now,
	}
	db := &fakeDB{queryRow: func(_ context.Context, sql string, args ...any) pgx.Row {
		if sql != queryGetSessionByID {
			t.Errorf("sql = %q, want queryGetSessionByID", sql)
		}
		assertArgs(t, args, want.ID)
		return sessionRow(want)
	}}

	got, err := newTestStore(db).GetSessionByID(context.Background(), want.ID)
	if err != nil {
		t.Fatalf("GetSessionByID() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetSessionByID() = %+v, want %+v", got, want)
	}
	if got.RevokedAt == nil || !got.RevokedAt.Equal(revokedAt) {
		t.Fatalf("RevokedAt = %v, want %v", got.RevokedAt, revokedAt)
	}

	missing := &fakeDB{queryRow: func(context.Context, string, ...any) pgx.Row {
		return errorRow(pgx.ErrNoRows)
	}}
	if _, err := newTestStore(missing).GetSessionByID(context.Background(), want.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSessionByID(missing) error = %v, want ErrNotFound", err)
	}
}

func TestGetSessionByRefreshHash(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	want := Session{
		ID:               uuid.New(),
		UserID:           uuid.New(),
		RefreshTokenHash: "some-refresh-hash",
		ExpiresAt:        now.Add(time.Hour),
		CreatedAt:        now,
	}
	db := &fakeDB{queryRow: func(_ context.Context, sql string, args ...any) pgx.Row {
		if sql != queryGetSessionByRefreshHash {
			t.Errorf("sql = %q, want queryGetSessionByRefreshHash", sql)
		}
		assertArgs(t, args, want.RefreshTokenHash)
		return sessionRow(want)
	}}

	got, err := newTestStore(db).GetSessionByRefreshHash(context.Background(), want.RefreshTokenHash)
	if err != nil {
		t.Fatalf("GetSessionByRefreshHash() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetSessionByRefreshHash() = %+v, want %+v", got, want)
	}

	missing := &fakeDB{queryRow: func(context.Context, string, ...any) pgx.Row {
		return errorRow(pgx.ErrNoRows)
	}}
	if _, err := newTestStore(missing).GetSessionByRefreshHash(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSessionByRefreshHash(missing) error = %v, want ErrNotFound", err)
	}
}

func TestUpdateSessionRefresh(t *testing.T) {
	id := uuid.New()
	const newHash = "new-refresh-hash"
	expiresAt := time.Now().UTC().Add(48 * time.Hour)

	t.Run("success", func(t *testing.T) {
		db := &fakeDB{exec: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if sql != queryUpdateSessionRefresh {
				t.Errorf("sql = %q, want queryUpdateSessionRefresh", sql)
			}
			assertArgs(t, args, id, newHash, expiresAt)
			return pgconn.NewCommandTag("UPDATE 1"), nil
		}}
		if err := newTestStore(db).UpdateSessionRefresh(context.Background(), id, newHash, expiresAt); err != nil {
			t.Fatalf("UpdateSessionRefresh() error = %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		db := &fakeDB{exec: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		}}
		if err := newTestStore(db).UpdateSessionRefresh(context.Background(), id, newHash, expiresAt); !errors.Is(err, ErrNotFound) {
			t.Fatalf("UpdateSessionRefresh() error = %v, want ErrNotFound", err)
		}
	})

	t.Run("conflict", func(t *testing.T) {
		db := &fakeDB{exec: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, &pgconn.PgError{Code: uniqueViolationCode}
		}}
		if err := newTestStore(db).UpdateSessionRefresh(context.Background(), id, newHash, expiresAt); !errors.Is(err, ErrConflict) {
			t.Fatalf("UpdateSessionRefresh() error = %v, want ErrConflict", err)
		}
	})
}

func TestRevokeSession(t *testing.T) {
	id := uuid.New()

	t.Run("success", func(t *testing.T) {
		db := &fakeDB{exec: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if sql != queryRevokeSession {
				t.Errorf("sql = %q, want queryRevokeSession", sql)
			}
			assertArgs(t, args, id)
			return pgconn.NewCommandTag("UPDATE 1"), nil
		}}
		if err := newTestStore(db).RevokeSession(context.Background(), id); err != nil {
			t.Fatalf("RevokeSession() error = %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		db := &fakeDB{exec: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		}}
		if err := newTestStore(db).RevokeSession(context.Background(), id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("RevokeSession() error = %v, want ErrNotFound", err)
		}
	})
}

func TestRevokeUserSessionsExcept(t *testing.T) {
	userID := uuid.New()
	exceptID := uuid.New()

	t.Run("success even when nothing matched", func(t *testing.T) {
		db := &fakeDB{exec: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if sql != queryRevokeUserSessionsExcept {
				t.Errorf("sql = %q, want queryRevokeUserSessionsExcept", sql)
			}
			assertArgs(t, args, userID, exceptID)
			return pgconn.NewCommandTag("UPDATE 0"), nil
		}}
		if err := newTestStore(db).RevokeUserSessionsExcept(context.Background(), userID, exceptID); err != nil {
			t.Fatalf("RevokeUserSessionsExcept() error = %v", err)
		}
	})

	t.Run("exec error", func(t *testing.T) {
		boom := errors.New("exec boom")
		db := &fakeDB{exec: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, boom
		}}
		if err := newTestStore(db).RevokeUserSessionsExcept(context.Background(), userID, exceptID); !errors.Is(err, boom) {
			t.Fatalf("RevokeUserSessionsExcept() error = %v, want wrapped boom", err)
		}
	})
}
