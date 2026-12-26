package ledgerapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
)

type fakeService struct {
	createAccountFn func(context.Context, ledger.CreateAccountInput, string) (ledger.Account, error)
	getAccountFn    func(context.Context, string) (ledger.Account, error)
	listAccountsFn  func(context.Context, ledger.ListAccountsInput) ([]ledger.Account, error)
	deactivateFn    func(context.Context, string, string) (ledger.Account, error)
}

func (f *fakeService) CreateAccount(ctx context.Context, input ledger.CreateAccountInput, actorID string) (ledger.Account, error) {
	if f.createAccountFn == nil {
		return ledger.Account{}, errors.New("unexpected CreateAccount call")
	}
	return f.createAccountFn(ctx, input, actorID)
}

func (f *fakeService) GetAccount(ctx context.Context, id string) (ledger.Account, error) {
	if f.getAccountFn == nil {
		return ledger.Account{}, errors.New("unexpected GetAccount call")
	}
	return f.getAccountFn(ctx, id)
}

func (f *fakeService) ListAccounts(ctx context.Context, input ledger.ListAccountsInput) ([]ledger.Account, error) {
	if f.listAccountsFn == nil {
		return nil, errors.New("unexpected ListAccounts call")
	}
	return f.listAccountsFn(ctx, input)
}

func (f *fakeService) DeactivateAccount(ctx context.Context, id, actorID string) (ledger.Account, error) {
	if f.deactivateFn == nil {
		return ledger.Account{}, errors.New("unexpected DeactivateAccount call")
	}
	return f.deactivateFn(ctx, id, actorID)
}

func contextWithActor(actorID string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-actor-id", actorID))
}

func sampleAccount(active bool) ledger.Account {
	ts := time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)
	return ledger.Account{
		ID:        uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Code:      "1000",
		Name:      "Cash",
		Type:      ledger.AccountTypeAsset,
		IsActive:  active,
		CreatedAt: ts,
		UpdatedAt: ts.Add(time.Minute),
	}
}

func requireErrorInfo(t *testing.T, err error, wantCode codes.Code, wantReason ledger.Reason) {
	t.Helper()
	if status.Code(err) != wantCode {
		t.Fatalf("code = %s, want %s (err=%v)", status.Code(err), wantCode, err)
	}
	st := status.Convert(err)
	for _, detail := range st.Details() {
		info, ok := detail.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}
		if info.GetReason() != string(wantReason) {
			t.Fatalf("reason = %q, want %q", info.GetReason(), wantReason)
		}
		if info.GetDomain() != "ledger" {
			t.Fatalf("domain = %q, want ledger", info.GetDomain())
		}
		return
	}
	t.Fatalf("expected ErrorInfo detail, got %v", st.Details())
}

func TestCreateAccountSuccess(t *testing.T) {
	var gotInput ledger.CreateAccountInput
	var gotActor string
	want := sampleAccount(true)
	svc := &fakeService{createAccountFn: func(_ context.Context, input ledger.CreateAccountInput, actorID string) (ledger.Account, error) {
		gotInput = input
		gotActor = actorID
		return want, nil
	}}
	server := New(svc)

	resp, err := server.CreateAccount(contextWithActor("  alice  "), &ledgerv1.CreateAccountRequest{
		Code: " 1000 ",
		Name: " Cash ",
		Type: ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
	})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if gotInput.Code != " 1000 " || gotInput.Name != " Cash " || gotInput.Type != ledger.AccountTypeAsset {
		t.Fatalf("unexpected forwarded input: %+v", gotInput)
	}
	if gotActor != "alice" {
		t.Fatalf("actor = %q, want alice", gotActor)
	}
	account := resp.GetAccount()
	if account.GetId() != want.ID.String() || account.GetCode() != want.Code || account.GetName() != want.Name {
		t.Fatalf("unexpected response account: %+v", account)
	}
	if account.GetType() != ledgerv1.AccountType_ACCOUNT_TYPE_ASSET || !account.GetIsActive() {
		t.Fatalf("unexpected response type/active: %+v", account)
	}
	if account.GetCreatedAt() == nil || !account.GetCreatedAt().AsTime().Equal(want.CreatedAt) {
		t.Fatalf("created_at = %v, want %v", account.GetCreatedAt(), want.CreatedAt)
	}
	if account.GetUpdatedAt() == nil || !account.GetUpdatedAt().AsTime().Equal(want.UpdatedAt) {
		t.Fatalf("updated_at = %v, want %v", account.GetUpdatedAt(), want.UpdatedAt)
	}
}

func TestAccountTypeMapping(t *testing.T) {
	tests := []struct {
		proto ledgerv1.AccountType
		want  ledger.AccountType
	}{
		{ledgerv1.AccountType_ACCOUNT_TYPE_UNSPECIFIED, ledger.AccountTypeUnspecified},
		{ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, ledger.AccountTypeAsset},
		{ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY, ledger.AccountTypeLiability},
		{ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY, ledger.AccountTypeEquity},
		{ledgerv1.AccountType_ACCOUNT_TYPE_INCOME, ledger.AccountTypeIncome},
		{ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE, ledger.AccountTypeExpense},
	}
	for _, tc := range tests {
		var got ledger.AccountType
		svc := &fakeService{createAccountFn: func(_ context.Context, input ledger.CreateAccountInput, _ string) (ledger.Account, error) {
			got = input.Type
			return sampleAccount(true), nil
		}}
		if _, err := New(svc).CreateAccount(context.Background(), &ledgerv1.CreateAccountRequest{Type: tc.proto}); err != nil {
			t.Fatalf("CreateAccount(%v): %v", tc.proto, err)
		}
		if got != tc.want {
			t.Fatalf("AccountType(%v) = %q, want %q", tc.proto, got, tc.want)
		}
		if accountTypeToProto(tc.want) != tc.proto {
			t.Fatalf("accountTypeToProto(%q) = %v, want %v", tc.want, accountTypeToProto(tc.want), tc.proto)
		}
	}
}

func TestCreateAccountErrorMapping(t *testing.T) {
	svc := &fakeService{createAccountFn: func(context.Context, ledger.CreateAccountInput, string) (ledger.Account, error) {
		return ledger.Account{}, ledger.AlreadyExists(ledger.ReasonAccountCodeExists, "account code already exists")
	}}
	_, err := New(svc).CreateAccount(context.Background(), &ledgerv1.CreateAccountRequest{})
	requireErrorInfo(t, err, codes.AlreadyExists, ledger.ReasonAccountCodeExists)
	if status.Convert(err).Message() != "account code already exists" {
		t.Fatalf("message = %q", status.Convert(err).Message())
	}
}

func TestGetAccount(t *testing.T) {
	want := sampleAccount(true)
	var gotID string
	svc := &fakeService{getAccountFn: func(_ context.Context, id string) (ledger.Account, error) {
		gotID = id
		return want, nil
	}}
	resp, err := New(svc).GetAccount(context.Background(), &ledgerv1.GetAccountRequest{Id: want.ID.String()})
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if gotID != want.ID.String() || resp.GetAccount().GetCode() != want.Code {
		t.Fatalf("unexpected GetAccount result: id=%q resp=%+v", gotID, resp.GetAccount())
	}

	svc = &fakeService{getAccountFn: func(context.Context, string) (ledger.Account, error) {
		return ledger.Account{}, ledger.NotFound(ledger.ReasonAccountNotFound, "account not found")
	}}
	_, err = New(svc).GetAccount(context.Background(), &ledgerv1.GetAccountRequest{Id: want.ID.String()})
	requireErrorInfo(t, err, codes.NotFound, ledger.ReasonAccountNotFound)

	svc = &fakeService{getAccountFn: func(context.Context, string) (ledger.Account, error) {
		return ledger.Account{}, ledger.InvalidArgument("account id is invalid")
	}}
	_, err = New(svc).GetAccount(context.Background(), &ledgerv1.GetAccountRequest{Id: "bad"})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidArgument)
}

func TestListAccounts(t *testing.T) {
	var gotInput ledger.ListAccountsInput
	accounts := []ledger.Account{sampleAccount(true), sampleAccount(false)}
	accounts[1].ID = uuid.New()
	accounts[1].Code = "2000"
	accounts[1].Type = ledger.AccountTypeLiability
	svc := &fakeService{listAccountsFn: func(_ context.Context, input ledger.ListAccountsInput) ([]ledger.Account, error) {
		gotInput = input
		return accounts, nil
	}}
	resp, err := New(svc).ListAccounts(context.Background(), &ledgerv1.ListAccountsRequest{
		Limit:           25,
		Offset:          7,
		IncludeInactive: true,
	})
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	if gotInput.Limit != 25 || gotInput.Offset != 7 || !gotInput.IncludeInactive {
		t.Fatalf("unexpected forwarded input: %+v", gotInput)
	}
	if len(resp.GetAccounts()) != 2 {
		t.Fatalf("accounts len = %d, want 2", len(resp.GetAccounts()))
	}
	if resp.GetAccounts()[1].GetType() != ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY || resp.GetAccounts()[1].GetIsActive() {
		t.Fatalf("unexpected second account: %+v", resp.GetAccounts()[1])
	}

	svc = &fakeService{listAccountsFn: func(context.Context, ledger.ListAccountsInput) ([]ledger.Account, error) {
		return nil, nil
	}}
	resp, err = New(svc).ListAccounts(context.Background(), &ledgerv1.ListAccountsRequest{})
	if err != nil {
		t.Fatalf("ListAccounts empty: %v", err)
	}
	if resp.GetAccounts() == nil || len(resp.GetAccounts()) != 0 {
		t.Fatalf("expected non-nil empty accounts, got %#v", resp.GetAccounts())
	}
}

func TestDeactivateAccount(t *testing.T) {
	want := sampleAccount(false)
	var gotID, gotActor string
	svc := &fakeService{deactivateFn: func(_ context.Context, id, actorID string) (ledger.Account, error) {
		gotID = id
		gotActor = actorID
		return want, nil
	}}
	resp, err := New(svc).DeactivateAccount(contextWithActor("bob"), &ledgerv1.DeactivateAccountRequest{Id: want.ID.String()})
	if err != nil {
		t.Fatalf("DeactivateAccount: %v", err)
	}
	if gotID != want.ID.String() || gotActor != "bob" {
		t.Fatalf("unexpected forwarded values: id=%q actor=%q", gotID, gotActor)
	}
	if resp.GetAccount().GetIsActive() {
		t.Fatalf("expected inactive account, got %+v", resp.GetAccount())
	}

	svc = &fakeService{deactivateFn: func(context.Context, string, string) (ledger.Account, error) {
		return ledger.Account{}, ledger.NotFound(ledger.ReasonAccountNotFound, "account not found")
	}}
	_, err = New(svc).DeactivateAccount(context.Background(), &ledgerv1.DeactivateAccountRequest{Id: want.ID.String()})
	requireErrorInfo(t, err, codes.NotFound, ledger.ReasonAccountNotFound)
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		err      error
		wantCode codes.Code
	}{
		{ledger.InvalidArgument("bad"), codes.InvalidArgument},
		{ledger.NotFound(ledger.ReasonAccountNotFound, "missing"), codes.NotFound},
		{ledger.AlreadyExists(ledger.ReasonAccountCodeExists, "dup"), codes.AlreadyExists},
		{ledger.FailedPrecondition(ledger.ReasonPeriodLocked, "locked"), codes.FailedPrecondition},
		{ledger.Conflict(ledger.ReasonIdempotencyKeyConflict, "conflict"), codes.Aborted},
	}
	for _, tc := range tests {
		err := toStatus(tc.err)
		if status.Code(err) != tc.wantCode {
			t.Fatalf("code for %v = %s, want %s", tc.err, status.Code(err), tc.wantCode)
		}
		domainErr, _ := ledger.AsError(tc.err)
		requireErrorInfo(t, err, tc.wantCode, domainErr.Reason)
	}

	internalErr := toStatus(errors.New("secret database details"))
	if status.Code(internalErr) != codes.Internal {
		t.Fatalf("internal code = %s, want Internal", status.Code(internalErr))
	}
	if status.Convert(internalErr).Message() != "internal error" {
		t.Fatalf("internal message leaked: %q", status.Convert(internalErr).Message())
	}
}

func TestUnimplementedMethods(t *testing.T) {
	_, err := New(&fakeService{}).PostJournal(context.Background(), &ledgerv1.PostJournalRequest{})
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("PostJournal code = %s, want Unimplemented", status.Code(err))
	}
}
