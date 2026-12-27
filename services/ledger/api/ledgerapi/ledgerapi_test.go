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
	createAccountFn    func(context.Context, ledger.CreateAccountInput, string) (ledger.Account, error)
	getAccountFn       func(context.Context, string) (ledger.Account, error)
	listAccountsFn     func(context.Context, ledger.ListAccountsInput) ([]ledger.Account, error)
	deactivateFn       func(context.Context, string, string) (ledger.Account, error)
	postJournalFn      func(context.Context, ledger.PostJournalInput, string) (ledger.Journal, bool, error)
	reverseJournalFn   func(context.Context, ledger.ReverseJournalInput, string) (ledger.Journal, bool, error)
	getJournalFn       func(context.Context, string) (ledger.Journal, error)
	listJournalsFn     func(context.Context, ledger.ListJournalsInput) ([]ledger.Journal, error)
	lockPeriodFn       func(context.Context, string, string) (ledger.PeriodLock, error)
	listPeriodLocksFn  func(context.Context) ([]ledger.PeriodLock, error)
	getTrialBalanceFn  func(context.Context, ledger.GetTrialBalanceInput) (ledger.TrialBalance, error)
	getAccountLedgerFn func(context.Context, ledger.GetAccountLedgerInput) (ledger.AccountLedger, error)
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

func (f *fakeService) PostJournal(ctx context.Context, input ledger.PostJournalInput, actorID string) (ledger.Journal, bool, error) {
	if f.postJournalFn == nil {
		return ledger.Journal{}, false, errors.New("unexpected PostJournal call")
	}
	return f.postJournalFn(ctx, input, actorID)
}

func (f *fakeService) ReverseJournal(ctx context.Context, input ledger.ReverseJournalInput, actorID string) (ledger.Journal, bool, error) {
	if f.reverseJournalFn == nil {
		return ledger.Journal{}, false, errors.New("unexpected ReverseJournal call")
	}
	return f.reverseJournalFn(ctx, input, actorID)
}

func (f *fakeService) GetJournal(ctx context.Context, id string) (ledger.Journal, error) {
	if f.getJournalFn == nil {
		return ledger.Journal{}, errors.New("unexpected GetJournal call")
	}
	return f.getJournalFn(ctx, id)
}

func (f *fakeService) ListJournals(ctx context.Context, input ledger.ListJournalsInput) ([]ledger.Journal, error) {
	if f.listJournalsFn == nil {
		return nil, errors.New("unexpected ListJournals call")
	}
	return f.listJournalsFn(ctx, input)
}

func (f *fakeService) LockPeriod(ctx context.Context, period, actorID string) (ledger.PeriodLock, error) {
	if f.lockPeriodFn == nil {
		return ledger.PeriodLock{}, errors.New("unexpected LockPeriod call")
	}
	return f.lockPeriodFn(ctx, period, actorID)
}

func (f *fakeService) ListPeriodLocks(ctx context.Context) ([]ledger.PeriodLock, error) {
	if f.listPeriodLocksFn == nil {
		return nil, errors.New("unexpected ListPeriodLocks call")
	}
	return f.listPeriodLocksFn(ctx)
}

func (f *fakeService) GetTrialBalance(ctx context.Context, input ledger.GetTrialBalanceInput) (ledger.TrialBalance, error) {
	if f.getTrialBalanceFn == nil {
		return ledger.TrialBalance{}, errors.New("unexpected GetTrialBalance call")
	}
	return f.getTrialBalanceFn(ctx, input)
}

func (f *fakeService) GetAccountLedger(ctx context.Context, input ledger.GetAccountLedgerInput) (ledger.AccountLedger, error) {
	if f.getAccountLedgerFn == nil {
		return ledger.AccountLedger{}, errors.New("unexpected GetAccountLedger call")
	}
	return f.getAccountLedgerFn(ctx, input)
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

func samplePeriodLock(period string) ledger.PeriodLock {
	return ledger.PeriodLock{
		Period:   period,
		LockedAt: time.Date(2026, 3, 31, 12, 30, 0, 0, time.UTC),
	}
}

func TestReverseJournalSuccess(t *testing.T) {
	var gotInput ledger.ReverseJournalInput
	var gotActor string
	want := sampleJournal()
	svc := &fakeService{reverseJournalFn: func(_ context.Context, input ledger.ReverseJournalInput, actorID string) (ledger.Journal, bool, error) {
		gotInput = input
		gotActor = actorID
		return want, false, nil
	}}
	server := New(svc)

	resp, err := server.ReverseJournal(contextWithActor("  alice  "), &ledgerv1.ReverseJournalRequest{
		JournalId:      want.ReversalOfID.String(),
		PostingDate:    "2026-04-01",
		Description:    "Correction",
		IdempotencyKey: "rev-1",
	})
	if err != nil {
		t.Fatalf("ReverseJournal: %v", err)
	}
	if gotActor != "alice" {
		t.Fatalf("actor = %q, want alice", gotActor)
	}
	if gotInput.JournalID != want.ReversalOfID.String() || gotInput.PostingDate != "2026-04-01" ||
		gotInput.Description != "Correction" || gotInput.IdempotencyKey != "rev-1" {
		t.Fatalf("unexpected forwarded input: %+v", gotInput)
	}
	if resp.GetIdempotentReplay() {
		t.Fatal("expected idempotent_replay=false")
	}
	journal := resp.GetJournal()
	if journal.GetId() != want.ID.String() || journal.GetNumber() != want.Number ||
		journal.GetReversalOfId() != want.ReversalOfID.String() ||
		journal.GetPostingDate() != "2026-03-15" || len(journal.GetLines()) != 2 {
		t.Fatalf("unexpected response journal: %+v", journal)
	}
}

func TestReverseJournalReplayFlag(t *testing.T) {
	svc := &fakeService{reverseJournalFn: func(context.Context, ledger.ReverseJournalInput, string) (ledger.Journal, bool, error) {
		return sampleJournal(), true, nil
	}}
	resp, err := New(svc).ReverseJournal(context.Background(), &ledgerv1.ReverseJournalRequest{})
	if err != nil {
		t.Fatalf("ReverseJournal: %v", err)
	}
	if !resp.GetIdempotentReplay() {
		t.Fatal("expected idempotent_replay=true")
	}
}

func TestReverseJournalErrorMapping(t *testing.T) {
	tests := []struct {
		err        error
		wantCode   codes.Code
		wantReason ledger.Reason
	}{
		{
			err:        ledger.NotFound(ledger.ReasonNotFound, "journal not found"),
			wantCode:   codes.NotFound,
			wantReason: ledger.ReasonNotFound,
		},
		{
			err:        ledger.FailedPrecondition(ledger.ReasonCannotReverseReversal, "cannot reverse a reversal journal"),
			wantCode:   codes.FailedPrecondition,
			wantReason: ledger.ReasonCannotReverseReversal,
		},
		{
			err:        ledger.FailedPrecondition(ledger.ReasonJournalAlreadyReversed, "journal already reversed"),
			wantCode:   codes.FailedPrecondition,
			wantReason: ledger.ReasonJournalAlreadyReversed,
		},
		{
			err:        ledger.FailedPrecondition(ledger.ReasonPeriodLocked, "accounting period is locked"),
			wantCode:   codes.FailedPrecondition,
			wantReason: ledger.ReasonPeriodLocked,
		},
		{
			err:        ledger.Conflict(ledger.ReasonIdempotencyKeyConflict, "idempotency key already used"),
			wantCode:   codes.Aborted,
			wantReason: ledger.ReasonIdempotencyKeyConflict,
		},
	}
	for _, tc := range tests {
		svc := &fakeService{reverseJournalFn: func(context.Context, ledger.ReverseJournalInput, string) (ledger.Journal, bool, error) {
			return ledger.Journal{}, false, tc.err
		}}
		_, err := New(svc).ReverseJournal(context.Background(), &ledgerv1.ReverseJournalRequest{})
		requireErrorInfo(t, err, tc.wantCode, tc.wantReason)
	}
}

func TestLockPeriod(t *testing.T) {
	want := samplePeriodLock("2026-03")
	var gotPeriod, gotActor string
	svc := &fakeService{lockPeriodFn: func(_ context.Context, period, actorID string) (ledger.PeriodLock, error) {
		gotPeriod = period
		gotActor = actorID
		return want, nil
	}}
	resp, err := New(svc).LockPeriod(contextWithActor("  alice  "), &ledgerv1.LockPeriodRequest{Period: " 2026-03 "})
	if err != nil {
		t.Fatalf("LockPeriod: %v", err)
	}
	if gotPeriod != " 2026-03 " || gotActor != "alice" {
		t.Fatalf("unexpected forwarded values: period=%q actor=%q", gotPeriod, gotActor)
	}
	lock := resp.GetLock()
	if lock.GetPeriod() != "2026-03" || lock.GetLockedAt() == nil ||
		!lock.GetLockedAt().AsTime().Equal(want.LockedAt) {
		t.Fatalf("unexpected lock response: %+v", lock)
	}

	svc = &fakeService{lockPeriodFn: func(context.Context, string, string) (ledger.PeriodLock, error) {
		return ledger.PeriodLock{}, ledger.InvalidArgument("period must be in YYYY-MM format")
	}}
	_, err = New(svc).LockPeriod(context.Background(), &ledgerv1.LockPeriodRequest{Period: "bad"})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidArgument)
}

func TestListPeriodLocks(t *testing.T) {
	want := []ledger.PeriodLock{samplePeriodLock("2026-01"), samplePeriodLock("2026-03")}
	svc := &fakeService{listPeriodLocksFn: func(context.Context) ([]ledger.PeriodLock, error) {
		return want, nil
	}}
	resp, err := New(svc).ListPeriodLocks(context.Background(), &ledgerv1.ListPeriodLocksRequest{})
	if err != nil {
		t.Fatalf("ListPeriodLocks: %v", err)
	}
	if len(resp.GetLocks()) != 2 {
		t.Fatalf("locks len = %d, want 2", len(resp.GetLocks()))
	}
	if resp.GetLocks()[0].GetPeriod() != "2026-01" || resp.GetLocks()[1].GetPeriod() != "2026-03" {
		t.Fatalf("unexpected locks order: %+v", resp.GetLocks())
	}
	if resp.GetLocks()[0].GetLockedAt() == nil ||
		!resp.GetLocks()[0].GetLockedAt().AsTime().Equal(want[0].LockedAt) {
		t.Fatalf("unexpected locked_at: %v", resp.GetLocks()[0].GetLockedAt())
	}

	svc = &fakeService{listPeriodLocksFn: func(context.Context) ([]ledger.PeriodLock, error) {
		return nil, nil
	}}
	resp, err = New(svc).ListPeriodLocks(context.Background(), &ledgerv1.ListPeriodLocksRequest{})
	if err != nil {
		t.Fatalf("ListPeriodLocks empty: %v", err)
	}
	if resp.GetLocks() == nil || len(resp.GetLocks()) != 0 {
		t.Fatalf("expected non-nil empty locks, got %#v", resp.GetLocks())
	}

	svc = &fakeService{listPeriodLocksFn: func(context.Context) ([]ledger.PeriodLock, error) {
		return nil, ledger.InvalidArgument("bad")
	}}
	_, err = New(svc).ListPeriodLocks(context.Background(), &ledgerv1.ListPeriodLocksRequest{})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidArgument)
}

func sampleJournal() ledger.Journal {
	ts := time.Date(2026, 3, 15, 10, 20, 30, 0, time.UTC)
	reversalID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	return ledger.Journal{
		ID:               uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		Number:           7,
		PostingDate:      time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC),
		Description:      "Opening entry",
		Currency:         "IRR",
		TotalDebitMinor:  1200,
		TotalCreditMinor: 1200,
		IdempotencyKey:   "key-1",
		ReversalOfID:     &reversalID,
		CreatedAt:        ts,
		Lines: []ledger.JournalLine{
			{
				ID:          uuid.MustParse("44444444-4444-4444-4444-444444444444"),
				AccountID:   uuid.MustParse("55555555-5555-5555-5555-555555555555"),
				Side:        ledger.EntrySideDebit,
				AmountMinor: 1200,
				Description: "Cash",
				LineNo:      1,
			},
			{
				ID:          uuid.MustParse("66666666-6666-6666-6666-666666666666"),
				AccountID:   uuid.MustParse("77777777-7777-7777-7777-777777777777"),
				Side:        ledger.EntrySideCredit,
				AmountMinor: 1200,
				Description: "Revenue",
				LineNo:      2,
			},
		},
	}
}

func TestPostJournalSuccess(t *testing.T) {
	var gotInput ledger.PostJournalInput
	var gotActor string
	want := sampleJournal()
	svc := &fakeService{postJournalFn: func(_ context.Context, input ledger.PostJournalInput, actorID string) (ledger.Journal, bool, error) {
		gotInput = input
		gotActor = actorID
		return want, false, nil
	}}
	server := New(svc)

	resp, err := server.PostJournal(contextWithActor("  alice  "), &ledgerv1.PostJournalRequest{
		PostingDate:    "2026-03-15",
		Description:    "Opening entry",
		Currency:       "IRR",
		IdempotencyKey: "key-1",
		Lines: []*ledgerv1.PostJournalLineInput{
			{
				AccountId:   "55555555-5555-5555-5555-555555555555",
				Side:        ledgerv1.EntrySide_ENTRY_SIDE_DEBIT,
				AmountMinor: 1200,
				Description: "Cash",
			},
			{
				AccountId:   "77777777-7777-7777-7777-777777777777",
				Side:        ledgerv1.EntrySide_ENTRY_SIDE_CREDIT,
				AmountMinor: 1200,
				Description: "Revenue",
			},
		},
	})
	if err != nil {
		t.Fatalf("PostJournal: %v", err)
	}
	if gotActor != "alice" {
		t.Fatalf("actor = %q, want alice", gotActor)
	}
	if gotInput.PostingDate != "2026-03-15" || gotInput.Description != "Opening entry" ||
		gotInput.Currency != "IRR" || gotInput.IdempotencyKey != "key-1" {
		t.Fatalf("unexpected forwarded input: %+v", gotInput)
	}
	if len(gotInput.Lines) != 2 {
		t.Fatalf("forwarded lines len = %d, want 2", len(gotInput.Lines))
	}
	if gotInput.Lines[0].Side != ledger.EntrySideDebit || gotInput.Lines[1].Side != ledger.EntrySideCredit {
		t.Fatalf("unexpected forwarded sides: %+v", gotInput.Lines)
	}
	if gotInput.Lines[0].AccountID != "55555555-5555-5555-5555-555555555555" ||
		gotInput.Lines[0].AmountMinor != 1200 || gotInput.Lines[0].Description != "Cash" {
		t.Fatalf("unexpected forwarded first line: %+v", gotInput.Lines[0])
	}
	if resp.GetIdempotentReplay() {
		t.Fatal("expected idempotent_replay=false")
	}
	journal := resp.GetJournal()
	if journal.GetId() != want.ID.String() || journal.GetNumber() != want.Number ||
		journal.GetPostingDate() != "2026-03-15" || journal.GetDescription() != want.Description ||
		journal.GetCurrency() != want.Currency {
		t.Fatalf("unexpected response journal: %+v", journal)
	}
	if journal.GetTotalDebitMinor() != want.TotalDebitMinor || journal.GetTotalCreditMinor() != want.TotalCreditMinor {
		t.Fatalf("unexpected response totals: %+v", journal)
	}
	if journal.GetIdempotencyKey() != want.IdempotencyKey ||
		journal.GetReversalOfId() != want.ReversalOfID.String() {
		t.Fatalf("unexpected response idempotency/reversal: %+v", journal)
	}
	if journal.GetCreatedAt() == nil || !journal.GetCreatedAt().AsTime().Equal(want.CreatedAt) {
		t.Fatalf("created_at = %v, want %v", journal.GetCreatedAt(), want.CreatedAt)
	}
	if len(journal.GetLines()) != 2 {
		t.Fatalf("response lines len = %d, want 2", len(journal.GetLines()))
	}
	line := journal.GetLines()[0]
	if line.GetId() != want.Lines[0].ID.String() || line.GetAccountId() != want.Lines[0].AccountID.String() ||
		line.GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_DEBIT || line.GetAmountMinor() != 1200 ||
		line.GetDescription() != "Cash" || line.GetLineNo() != 1 {
		t.Fatalf("unexpected response first line: %+v", line)
	}
	if journal.GetLines()[1].GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_CREDIT || journal.GetLines()[1].GetLineNo() != 2 {
		t.Fatalf("unexpected response second line: %+v", journal.GetLines()[1])
	}
}

func TestPostJournalReplayFlag(t *testing.T) {
	svc := &fakeService{postJournalFn: func(context.Context, ledger.PostJournalInput, string) (ledger.Journal, bool, error) {
		return sampleJournal(), true, nil
	}}
	resp, err := New(svc).PostJournal(context.Background(), &ledgerv1.PostJournalRequest{})
	if err != nil {
		t.Fatalf("PostJournal: %v", err)
	}
	if !resp.GetIdempotentReplay() {
		t.Fatal("expected idempotent_replay=true")
	}
}

func TestPostJournalErrorMapping(t *testing.T) {
	tests := []struct {
		err        error
		wantCode   codes.Code
		wantReason ledger.Reason
	}{
		{
			err:        ledger.FailedPrecondition(ledger.ReasonPeriodLocked, "accounting period is locked"),
			wantCode:   codes.FailedPrecondition,
			wantReason: ledger.ReasonPeriodLocked,
		},
		{
			err:        ledger.FailedPrecondition(ledger.ReasonAccountInactive, "account is inactive"),
			wantCode:   codes.FailedPrecondition,
			wantReason: ledger.ReasonAccountInactive,
		},
		{
			err:        ledger.InvalidArgumentWithReason(ledger.ReasonUnbalancedJournal, "journal is unbalanced"),
			wantCode:   codes.InvalidArgument,
			wantReason: ledger.ReasonUnbalancedJournal,
		},
		{
			err:        ledger.InvalidArgumentWithReason(ledger.ReasonInvalidCurrency, "currency does not match base currency"),
			wantCode:   codes.InvalidArgument,
			wantReason: ledger.ReasonInvalidCurrency,
		},
	}
	for _, tc := range tests {
		svc := &fakeService{postJournalFn: func(context.Context, ledger.PostJournalInput, string) (ledger.Journal, bool, error) {
			return ledger.Journal{}, false, tc.err
		}}
		_, err := New(svc).PostJournal(context.Background(), &ledgerv1.PostJournalRequest{})
		requireErrorInfo(t, err, tc.wantCode, tc.wantReason)
	}
}

func TestEntrySideMapping(t *testing.T) {
	tests := []struct {
		proto ledgerv1.EntrySide
		want  ledger.EntrySide
	}{
		{ledgerv1.EntrySide_ENTRY_SIDE_UNSPECIFIED, ledger.EntrySideUnspecified},
		{ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, ledger.EntrySideDebit},
		{ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, ledger.EntrySideCredit},
	}
	for _, tc := range tests {
		var got ledger.EntrySide
		svc := &fakeService{postJournalFn: func(_ context.Context, input ledger.PostJournalInput, _ string) (ledger.Journal, bool, error) {
			if len(input.Lines) > 0 {
				got = input.Lines[0].Side
			}
			return sampleJournal(), false, nil
		}}
		_, err := New(svc).PostJournal(context.Background(), &ledgerv1.PostJournalRequest{
			Lines: []*ledgerv1.PostJournalLineInput{{Side: tc.proto}},
		})
		if err != nil {
			t.Fatalf("PostJournal(%v): %v", tc.proto, err)
		}
		if got != tc.want {
			t.Fatalf("EntrySide(%v) = %q, want %q", tc.proto, got, tc.want)
		}
		if entrySideToProto(tc.want) != tc.proto {
			t.Fatalf("entrySideToProto(%q) = %v, want %v", tc.want, entrySideToProto(tc.want), tc.proto)
		}
	}
}

func TestGetJournal(t *testing.T) {
	want := sampleJournal()
	var gotID string
	svc := &fakeService{getJournalFn: func(_ context.Context, id string) (ledger.Journal, error) {
		gotID = id
		return want, nil
	}}
	resp, err := New(svc).GetJournal(context.Background(), &ledgerv1.GetJournalRequest{Id: want.ID.String()})
	if err != nil {
		t.Fatalf("GetJournal: %v", err)
	}
	if gotID != want.ID.String() || resp.GetJournal().GetNumber() != want.Number ||
		len(resp.GetJournal().GetLines()) != 2 {
		t.Fatalf("unexpected GetJournal result: id=%q resp=%+v", gotID, resp.GetJournal())
	}

	svc = &fakeService{getJournalFn: func(context.Context, string) (ledger.Journal, error) {
		return ledger.Journal{}, ledger.NotFound(ledger.ReasonNotFound, "journal not found")
	}}
	_, err = New(svc).GetJournal(context.Background(), &ledgerv1.GetJournalRequest{Id: want.ID.String()})
	requireErrorInfo(t, err, codes.NotFound, ledger.ReasonNotFound)

	svc = &fakeService{getJournalFn: func(context.Context, string) (ledger.Journal, error) {
		return ledger.Journal{}, ledger.InvalidArgument("journal id is invalid")
	}}
	_, err = New(svc).GetJournal(context.Background(), &ledgerv1.GetJournalRequest{Id: "bad"})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidArgument)
}

func TestListJournals(t *testing.T) {
	var gotInput ledger.ListJournalsInput
	want := sampleJournal()
	svc := &fakeService{listJournalsFn: func(_ context.Context, input ledger.ListJournalsInput) ([]ledger.Journal, error) {
		gotInput = input
		return []ledger.Journal{want}, nil
	}}
	resp, err := New(svc).ListJournals(context.Background(), &ledgerv1.ListJournalsRequest{
		Limit:    25,
		Offset:   7,
		FromDate: "2026-03-01",
		ToDate:   "2026-03-31",
	})
	if err != nil {
		t.Fatalf("ListJournals: %v", err)
	}
	if gotInput.Limit != 25 || gotInput.Offset != 7 ||
		gotInput.FromDate != "2026-03-01" || gotInput.ToDate != "2026-03-31" {
		t.Fatalf("unexpected forwarded input: %+v", gotInput)
	}
	if len(resp.GetJournals()) != 1 {
		t.Fatalf("journals len = %d, want 1", len(resp.GetJournals()))
	}
	if resp.GetJournals()[0].GetNumber() != want.Number || len(resp.GetJournals()[0].GetLines()) != 2 {
		t.Fatalf("unexpected journal response: %+v", resp.GetJournals()[0])
	}

	svc = &fakeService{listJournalsFn: func(context.Context, ledger.ListJournalsInput) ([]ledger.Journal, error) {
		return nil, nil
	}}
	resp, err = New(svc).ListJournals(context.Background(), &ledgerv1.ListJournalsRequest{})
	if err != nil {
		t.Fatalf("ListJournals empty: %v", err)
	}
	if resp.GetJournals() == nil || len(resp.GetJournals()) != 0 {
		t.Fatalf("expected non-nil empty journals, got %#v", resp.GetJournals())
	}

	svc = &fakeService{listJournalsFn: func(context.Context, ledger.ListJournalsInput) ([]ledger.Journal, error) {
		return nil, ledger.InvalidArgument("from_date is invalid")
	}}
	_, err = New(svc).ListJournals(context.Background(), &ledgerv1.ListJournalsRequest{FromDate: "bad"})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidArgument)
}

func TestGetTrialBalance(t *testing.T) {
	var gotInput ledger.GetTrialBalanceInput
	accountID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	svc := &fakeService{getTrialBalanceFn: func(_ context.Context, input ledger.GetTrialBalanceInput) (ledger.TrialBalance, error) {
		gotInput = input
		return ledger.TrialBalance{
			Rows: []ledger.TrialBalanceRow{
				{
					AccountID:    accountID,
					AccountCode:  "1000",
					AccountName:  "Cash",
					AccountType:  ledger.AccountTypeAsset,
					DebitMinor:   1500,
					CreditMinor:  200,
					BalanceMinor: 1300,
				},
			},
			TotalDebitMinor:  1500,
			TotalCreditMinor: 200,
			Currency:         "IRR",
		}, nil
	}}
	resp, err := New(svc).GetTrialBalance(context.Background(), &ledgerv1.GetTrialBalanceRequest{AsOfDate: "2026-03-31"})
	if err != nil {
		t.Fatalf("GetTrialBalance: %v", err)
	}
	if gotInput.AsOfDate != "2026-03-31" {
		t.Fatalf("as_of_date forwarded = %q, want 2026-03-31", gotInput.AsOfDate)
	}
	if len(resp.GetRows()) != 1 {
		t.Fatalf("rows len = %d, want 1", len(resp.GetRows()))
	}
	row := resp.GetRows()[0]
	if row.GetAccountId() != accountID.String() || row.GetAccountCode() != "1000" ||
		row.GetAccountName() != "Cash" || row.GetAccountType() != ledgerv1.AccountType_ACCOUNT_TYPE_ASSET ||
		row.GetDebitMinor() != 1500 || row.GetCreditMinor() != 200 || row.GetBalanceMinor() != 1300 {
		t.Fatalf("unexpected trial balance row: %+v", row)
	}
	if resp.GetTotalDebitMinor() != 1500 || resp.GetTotalCreditMinor() != 200 || resp.GetCurrency() != "IRR" {
		t.Fatalf("unexpected trial balance totals: %+v", resp)
	}

	emptySvc := &fakeService{getTrialBalanceFn: func(context.Context, ledger.GetTrialBalanceInput) (ledger.TrialBalance, error) {
		return ledger.TrialBalance{Currency: "IRR"}, nil
	}}
	emptyResp, err := New(emptySvc).GetTrialBalance(context.Background(), &ledgerv1.GetTrialBalanceRequest{})
	if err != nil {
		t.Fatalf("GetTrialBalance empty: %v", err)
	}
	if emptyResp.GetRows() == nil || len(emptyResp.GetRows()) != 0 {
		t.Fatalf("expected non-nil empty rows, got %#v", emptyResp.GetRows())
	}
	if emptyResp.GetCurrency() != "IRR" || emptyResp.GetTotalDebitMinor() != 0 || emptyResp.GetTotalCreditMinor() != 0 {
		t.Fatalf("unexpected empty trial balance: %+v", emptyResp)
	}

	invalidSvc := &fakeService{getTrialBalanceFn: func(context.Context, ledger.GetTrialBalanceInput) (ledger.TrialBalance, error) {
		return ledger.TrialBalance{}, ledger.InvalidArgument("as_of_date is invalid")
	}}
	_, err = New(invalidSvc).GetTrialBalance(context.Background(), &ledgerv1.GetTrialBalanceRequest{AsOfDate: "bad"})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidArgument)
}

func TestGetAccountLedger(t *testing.T) {
	var gotInput ledger.GetAccountLedgerInput
	accountID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	journalID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	svc := &fakeService{getAccountLedgerFn: func(_ context.Context, input ledger.GetAccountLedgerInput) (ledger.AccountLedger, error) {
		gotInput = input
		return ledger.AccountLedger{
			Entries: []ledger.AccountLedgerEntry{
				{
					JournalID:           journalID,
					JournalNumber:       7,
					PostingDate:         time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC),
					JournalDescription:  "payment",
					LineDescription:     "cash out",
					Side:                ledger.EntrySideCredit,
					AmountMinor:         200,
					RunningBalanceMinor: 550,
				},
			},
			OpeningBalanceMinor: 750,
			ClosingBalanceMinor: 550,
			Currency:            "IRR",
		}, nil
	}}
	resp, err := New(svc).GetAccountLedger(context.Background(), &ledgerv1.GetAccountLedgerRequest{
		AccountId: accountID.String(),
		FromDate:  "2026-03-01",
		ToDate:    "2026-03-31",
	})
	if err != nil {
		t.Fatalf("GetAccountLedger: %v", err)
	}
	if gotInput.AccountID != accountID.String() || gotInput.FromDate != "2026-03-01" || gotInput.ToDate != "2026-03-31" {
		t.Fatalf("unexpected forwarded input: %+v", gotInput)
	}
	if len(resp.GetEntries()) != 1 {
		t.Fatalf("entries len = %d, want 1", len(resp.GetEntries()))
	}
	entry := resp.GetEntries()[0]
	if entry.GetJournalId() != journalID.String() || entry.GetJournalNumber() != 7 ||
		entry.GetPostingDate() != "2026-03-05" || entry.GetJournalDescription() != "payment" ||
		entry.GetLineDescription() != "cash out" || entry.GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_CREDIT ||
		entry.GetAmountMinor() != 200 || entry.GetRunningBalanceMinor() != 550 {
		t.Fatalf("unexpected account ledger entry: %+v", entry)
	}
	if resp.GetOpeningBalanceMinor() != 750 || resp.GetClosingBalanceMinor() != 550 || resp.GetCurrency() != "IRR" {
		t.Fatalf("unexpected account ledger summary: %+v", resp)
	}

	emptySvc := &fakeService{getAccountLedgerFn: func(context.Context, ledger.GetAccountLedgerInput) (ledger.AccountLedger, error) {
		return ledger.AccountLedger{OpeningBalanceMinor: 300, ClosingBalanceMinor: 300, Currency: "IRR"}, nil
	}}
	emptyResp, err := New(emptySvc).GetAccountLedger(context.Background(), &ledgerv1.GetAccountLedgerRequest{AccountId: accountID.String()})
	if err != nil {
		t.Fatalf("GetAccountLedger empty: %v", err)
	}
	if emptyResp.GetEntries() == nil || len(emptyResp.GetEntries()) != 0 {
		t.Fatalf("expected non-nil empty entries, got %#v", emptyResp.GetEntries())
	}
	if emptyResp.GetOpeningBalanceMinor() != 300 || emptyResp.GetClosingBalanceMinor() != 300 || emptyResp.GetCurrency() != "IRR" {
		t.Fatalf("unexpected empty account ledger: %+v", emptyResp)
	}

	missingSvc := &fakeService{getAccountLedgerFn: func(context.Context, ledger.GetAccountLedgerInput) (ledger.AccountLedger, error) {
		return ledger.AccountLedger{}, ledger.NotFound(ledger.ReasonNotFound, "account not found")
	}}
	_, err = New(missingSvc).GetAccountLedger(context.Background(), &ledgerv1.GetAccountLedgerRequest{AccountId: accountID.String()})
	requireErrorInfo(t, err, codes.NotFound, ledger.ReasonNotFound)

	invalidSvc := &fakeService{getAccountLedgerFn: func(context.Context, ledger.GetAccountLedgerInput) (ledger.AccountLedger, error) {
		return ledger.AccountLedger{}, ledger.InvalidArgument("from_date must not be after to_date")
	}}
	_, err = New(invalidSvc).GetAccountLedger(context.Background(), &ledgerv1.GetAccountLedgerRequest{
		AccountId: accountID.String(),
		FromDate:  "2026-04-01",
		ToDate:    "2026-03-01",
	})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidArgument)
}
