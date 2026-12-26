package ledger

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type fakeStore struct {
	createCalls int
	createAcc   Account
	createAudit AuditLog
	createRes   Account
	createErr   error

	getCalls int
	getID    uuid.UUID
	getRes   Account
	getErr   error

	listCalls int
	listInput ListAccountsInput
	listRes   []Account
	listErr   error

	deactivateCalls int
	deactivateID    uuid.UUID
	deactivateAudit AuditLog
	deactivateRes   Account
	deactivateErr   error
}

func (f *fakeStore) CreateAccount(_ context.Context, account Account, audit AuditLog) (Account, error) {
	f.createCalls++
	f.createAcc = account
	f.createAudit = audit
	if f.createErr != nil {
		return Account{}, f.createErr
	}
	if f.createRes.ID == uuid.Nil {
		return account, nil
	}
	return f.createRes, nil
}

func (f *fakeStore) GetAccount(_ context.Context, id uuid.UUID) (Account, error) {
	f.getCalls++
	f.getID = id
	return f.getRes, f.getErr
}

func (f *fakeStore) ListAccounts(_ context.Context, input ListAccountsInput) ([]Account, error) {
	f.listCalls++
	f.listInput = input
	return f.listRes, f.listErr
}

func (f *fakeStore) DeactivateAccount(_ context.Context, id uuid.UUID, audit AuditLog) (Account, error) {
	f.deactivateCalls++
	f.deactivateID = id
	f.deactivateAudit = audit
	return f.deactivateRes, f.deactivateErr
}

func newTestService(t *testing.T, store Store) Service {
	t.Helper()
	svc, err := NewService(store, "IRR")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}

func TestNewService(t *testing.T) {
	if _, err := NewService(nil, "IRR"); err == nil {
		t.Fatal("expected error for nil store")
	}
	if _, err := NewService(&fakeStore{}, "   "); err == nil {
		t.Fatal("expected error for empty base currency")
	}
	svc, err := NewService(&fakeStore{}, " usd ")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if got := svc.(*service).baseCurrency; got != "USD" {
		t.Fatalf("baseCurrency = %q, want USD", got)
	}
}

func TestCreateAccountSuccess(t *testing.T) {
	store := &fakeStore{}
	svc := newTestService(t, store)

	created, err := svc.CreateAccount(context.Background(), CreateAccountInput{
		Code: "  1000  ",
		Name: "  Cash  ",
		Type: AccountTypeAsset,
	}, "  alice  ")
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if store.createCalls != 1 {
		t.Fatalf("create calls = %d, want 1", store.createCalls)
	}
	if store.createAcc.ID == uuid.Nil {
		t.Fatal("expected generated account ID")
	}
	if store.createAcc.Code != "1000" || store.createAcc.Name != "Cash" {
		t.Fatalf("unexpected account fields: %+v", store.createAcc)
	}
	if store.createAcc.Type != AccountTypeAsset || !store.createAcc.IsActive {
		t.Fatalf("unexpected account type/active: %+v", store.createAcc)
	}
	if created.ID != store.createAcc.ID {
		t.Fatalf("returned account ID = %v, want %v", created.ID, store.createAcc.ID)
	}
	audit := store.createAudit
	if audit.ActorID != "alice" || audit.Action != "account.create" ||
		audit.EntityType != "account" || audit.EntityID != store.createAcc.ID.String() {
		t.Fatalf("unexpected create audit: %+v", audit)
	}
	if audit.Metadata["code"] != "1000" || audit.Metadata["name"] != "Cash" || audit.Metadata["type"] != "asset" {
		t.Fatalf("unexpected audit metadata: %+v", audit.Metadata)
	}
}

func TestCreateAccountEmptyActorDefaultsToSystem(t *testing.T) {
	store := &fakeStore{}
	svc := newTestService(t, store)
	if _, err := svc.CreateAccount(context.Background(), CreateAccountInput{Code: "1000", Name: "Cash", Type: AccountTypeAsset}, "  "); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if store.createAudit.ActorID != "system" {
		t.Fatalf("actor = %q, want system", store.createAudit.ActorID)
	}
}

func TestCreateAccountDuplicateCode(t *testing.T) {
	wantErr := AlreadyExists(ReasonAccountCodeExists, "account code already exists")
	store := &fakeStore{createErr: wantErr}
	svc := newTestService(t, store)

	_, err := svc.CreateAccount(context.Background(), CreateAccountInput{Code: "1000", Name: "Cash", Type: AccountTypeAsset}, "alice")
	if err == nil {
		t.Fatal("expected duplicate error")
	}
	domainErr, ok := AsError(err)
	if !ok || domainErr.Kind != KindAlreadyExists || domainErr.Reason != ReasonAccountCodeExists {
		t.Fatalf("unexpected error: %#v", err)
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("errors.Is(err, wantErr) = false: %v", err)
	}
}

func TestCreateAccountValidation(t *testing.T) {
	tests := []struct {
		name  string
		input CreateAccountInput
	}{
		{name: "empty code", input: CreateAccountInput{Code: "  ", Name: "Cash", Type: AccountTypeAsset}},
		{name: "long code", input: CreateAccountInput{Code: strings.Repeat("a", MaxAccountCodeLength+1), Name: "Cash", Type: AccountTypeAsset}},
		{name: "empty name", input: CreateAccountInput{Code: "1000", Name: "  ", Type: AccountTypeAsset}},
		{name: "long name", input: CreateAccountInput{Code: "1000", Name: strings.Repeat("n", MaxAccountNameLength+1), Type: AccountTypeAsset}},
		{name: "unspecified type", input: CreateAccountInput{Code: "1000", Name: "Cash", Type: AccountTypeUnspecified}},
		{name: "unknown type", input: CreateAccountInput{Code: "1000", Name: "Cash", Type: AccountType("other")}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{}
			svc := newTestService(t, store)
			_, err := svc.CreateAccount(context.Background(), tc.input, "alice")
			if !IsKind(err, KindInvalidArgument) {
				t.Fatalf("expected invalid argument error, got %v", err)
			}
			if store.createCalls != 0 {
				t.Fatalf("store create calls = %d, want 0", store.createCalls)
			}
		})
	}
}

func TestCreateAccountMaxLengthsAccepted(t *testing.T) {
	store := &fakeStore{}
	svc := newTestService(t, store)
	input := CreateAccountInput{
		Code: strings.Repeat("c", MaxAccountCodeLength),
		Name: strings.Repeat("n", MaxAccountNameLength),
		Type: AccountTypeLiability,
	}
	if _, err := svc.CreateAccount(context.Background(), input, "alice"); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
}

func TestGetAccount(t *testing.T) {
	id := uuid.New()
	store := &fakeStore{getRes: Account{ID: id, Code: "1000", Name: "Cash", Type: AccountTypeAsset, IsActive: true}}
	svc := newTestService(t, store)

	got, err := svc.GetAccount(context.Background(), "  "+id.String()+"  ")
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if got.ID != id || store.getID != id || store.getCalls != 1 {
		t.Fatalf("unexpected GetAccount result/call: %+v id=%v calls=%d", got, store.getID, store.getCalls)
	}
}

func TestGetAccountErrors(t *testing.T) {
	for _, rawID := range []string{"", "  ", "not-a-uuid", uuid.Nil.String()} {
		store := &fakeStore{}
		svc := newTestService(t, store)
		_, err := svc.GetAccount(context.Background(), rawID)
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("id %q: expected invalid argument, got %v", rawID, err)
		}
		if store.getCalls != 0 {
			t.Fatalf("id %q: store get calls = %d, want 0", rawID, store.getCalls)
		}
	}

	store := &fakeStore{getErr: NotFound(ReasonAccountNotFound, "account not found")}
	svc := newTestService(t, store)
	_, err := svc.GetAccount(context.Background(), uuid.New().String())
	domainErr, ok := AsError(err)
	if !ok || domainErr.Kind != KindNotFound || domainErr.Reason != ReasonAccountNotFound {
		t.Fatalf("unexpected not found error: %v", err)
	}
}

func TestListAccountsNormalization(t *testing.T) {
	tests := []struct {
		name       string
		input      ListAccountsInput
		wantLimit  int
		wantOffset int
	}{
		{name: "defaults", input: ListAccountsInput{}, wantLimit: DefaultListLimit, wantOffset: 0},
		{name: "caps max", input: ListAccountsInput{Limit: MaxListLimit + 50}, wantLimit: MaxListLimit},
		{name: "keeps values", input: ListAccountsInput{Limit: 25, Offset: 7, IncludeInactive: true}, wantLimit: 25, wantOffset: 7},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			want := []Account{{ID: uuid.New(), Code: "1000"}}
			store := &fakeStore{listRes: want}
			svc := newTestService(t, store)
			got, err := svc.ListAccounts(context.Background(), tc.input)
			if err != nil {
				t.Fatalf("ListAccounts: %v", err)
			}
			if len(got) != 1 || got[0].ID != want[0].ID {
				t.Fatalf("unexpected list result: %+v", got)
			}
			if store.listInput.Limit != tc.wantLimit || store.listInput.Offset != tc.wantOffset ||
				store.listInput.IncludeInactive != tc.input.IncludeInactive {
				t.Fatalf("unexpected normalized input: %+v", store.listInput)
			}
		})
	}
}

func TestListAccountsValidationAndStoreError(t *testing.T) {
	tests := []ListAccountsInput{
		{Limit: -1},
		{Offset: -1},
	}
	for _, input := range tests {
		store := &fakeStore{}
		svc := newTestService(t, store)
		_, err := svc.ListAccounts(context.Background(), input)
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("input %+v: expected invalid argument, got %v", input, err)
		}
		if store.listCalls != 0 {
			t.Fatalf("input %+v: store list calls = %d, want 0", input, store.listCalls)
		}
	}

	boom := errors.New("boom")
	svc := newTestService(t, &fakeStore{listErr: boom})
	if _, err := svc.ListAccounts(context.Background(), ListAccountsInput{}); !errors.Is(err, boom) {
		t.Fatalf("expected store error, got %v", err)
	}
}

func TestDeactivateAccount(t *testing.T) {
	id := uuid.New()
	store := &fakeStore{deactivateRes: Account{ID: id, Code: "1000", Name: "Cash", Type: AccountTypeAsset, IsActive: false}}
	svc := newTestService(t, store)

	got, err := svc.DeactivateAccount(context.Background(), id.String(), "  bob  ")
	if err != nil {
		t.Fatalf("DeactivateAccount: %v", err)
	}
	if got.ID != id || got.IsActive {
		t.Fatalf("unexpected result: %+v", got)
	}
	if store.deactivateID != id || store.deactivateCalls != 1 {
		t.Fatalf("unexpected store call id=%v calls=%d", store.deactivateID, store.deactivateCalls)
	}
	audit := store.deactivateAudit
	if audit.ActorID != "bob" || audit.Action != "account.deactivate" ||
		audit.EntityType != "account" || audit.EntityID != id.String() {
		t.Fatalf("unexpected audit: %+v", audit)
	}
	if audit.Metadata["is_active"] != false {
		t.Fatalf("unexpected audit metadata: %+v", audit.Metadata)
	}
}

func TestDeactivateAccountIdempotentAndNotFound(t *testing.T) {
	id := uuid.New()
	inactive := Account{ID: id, Code: "1000", Name: "Cash", Type: AccountTypeAsset, IsActive: false}
	store := &fakeStore{deactivateRes: inactive}
	svc := newTestService(t, store)
	got, err := svc.DeactivateAccount(context.Background(), id.String(), "bob")
	if err != nil || got.ID != id || got.IsActive {
		t.Fatalf("expected inactive account without error, got %+v err=%v", got, err)
	}

	store = &fakeStore{deactivateErr: NotFound(ReasonAccountNotFound, "account not found")}
	svc = newTestService(t, store)
	_, err = svc.DeactivateAccount(context.Background(), id.String(), "bob")
	domainErr, ok := AsError(err)
	if !ok || domainErr.Kind != KindNotFound || domainErr.Reason != ReasonAccountNotFound {
		t.Fatalf("unexpected not found error: %v", err)
	}
}

func TestDeactivateAccountInvalidID(t *testing.T) {
	store := &fakeStore{}
	svc := newTestService(t, store)
	for _, rawID := range []string{"", "bad-id", uuid.Nil.String()} {
		_, err := svc.DeactivateAccount(context.Background(), rawID, "bob")
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("id %q: expected invalid argument, got %v", rawID, err)
		}
	}
	if store.deactivateCalls != 0 {
		t.Fatalf("store deactivate calls = %d, want 0", store.deactivateCalls)
	}
}
