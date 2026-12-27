package ledger

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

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

	accounts map[uuid.UUID]Account

	periodLockedCalls int
	period            string
	periodLocked      bool
	periodLockedErr   error

	replayLookupCalls int
	replayLookupKey   string
	replayRes         Journal
	replayFound       bool
	replayLookupErr   error

	postCalls   int
	postJournal Journal
	postAudit   AuditLog
	postRes     Journal
	postReplay  bool
	postErr     error

	getJournalCalls int
	getJournalID    uuid.UUID
	getJournalRes   Journal
	getJournalErr   error

	listJournalsCalls int
	listJournalsInput ListJournalsInput
	listJournalsRes   []Journal
	listJournalsErr   error

	reversalLookupCalls int
	reversalLookupID    uuid.UUID
	reversalRes         Journal
	reversalFound       bool
	reversalErr         error

	lockPeriodCalls int
	lockPeriodValue string
	lockPeriodAudit AuditLog
	lockPeriodRes   PeriodLock
	lockPeriodErr   error

	listPeriodLocksCalls int
	listPeriodLocksRes   []PeriodLock
	listPeriodLocksErr   error

	trialBalanceCalls int
	trialBalanceAsOf  string
	trialBalanceRes   []TrialBalanceRow
	trialBalanceErr   error

	accountLedgerCalls int
	accountLedgerQuery AccountLedgerQuery
	accountLedgerRes   AccountLedgerData
	accountLedgerErr   error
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
	if f.getErr != nil {
		return Account{}, f.getErr
	}
	if f.accounts != nil {
		account, ok := f.accounts[id]
		if !ok {
			return Account{}, NotFound(ReasonAccountNotFound, "account not found")
		}
		return account, nil
	}
	return f.getRes, nil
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

func (f *fakeStore) IsPeriodLocked(_ context.Context, period string) (bool, error) {
	f.periodLockedCalls++
	f.period = period
	return f.periodLocked, f.periodLockedErr
}

func (f *fakeStore) GetJournalByIdempotencyKey(_ context.Context, key string) (Journal, bool, error) {
	f.replayLookupCalls++
	f.replayLookupKey = key
	return f.replayRes, f.replayFound, f.replayLookupErr
}

func (f *fakeStore) PostJournal(_ context.Context, journal Journal, audit AuditLog) (Journal, bool, error) {
	f.postCalls++
	f.postJournal = journal
	f.postAudit = audit
	if f.postErr != nil {
		return Journal{}, false, f.postErr
	}
	if f.postRes.ID != uuid.Nil {
		return f.postRes, f.postReplay, nil
	}
	return journal, f.postReplay, nil
}

func (f *fakeStore) GetJournal(_ context.Context, id uuid.UUID) (Journal, error) {
	f.getJournalCalls++
	f.getJournalID = id
	return f.getJournalRes, f.getJournalErr
}

func (f *fakeStore) ListJournals(_ context.Context, input ListJournalsInput) ([]Journal, error) {
	f.listJournalsCalls++
	f.listJournalsInput = input
	return f.listJournalsRes, f.listJournalsErr
}

func (f *fakeStore) GetJournalByReversalOfID(_ context.Context, journalID uuid.UUID) (Journal, bool, error) {
	f.reversalLookupCalls++
	f.reversalLookupID = journalID
	return f.reversalRes, f.reversalFound, f.reversalErr
}

func (f *fakeStore) LockPeriod(_ context.Context, period string, audit AuditLog) (PeriodLock, error) {
	f.lockPeriodCalls++
	f.lockPeriodValue = period
	f.lockPeriodAudit = audit
	if f.lockPeriodErr != nil {
		return PeriodLock{}, f.lockPeriodErr
	}
	if f.lockPeriodRes.Period != "" {
		return f.lockPeriodRes, nil
	}
	return PeriodLock{Period: period}, nil
}

func (f *fakeStore) ListPeriodLocks(_ context.Context) ([]PeriodLock, error) {
	f.listPeriodLocksCalls++
	return f.listPeriodLocksRes, f.listPeriodLocksErr
}

func (f *fakeStore) GetTrialBalance(_ context.Context, asOfDate string) ([]TrialBalanceRow, error) {
	f.trialBalanceCalls++
	f.trialBalanceAsOf = asOfDate
	return f.trialBalanceRes, f.trialBalanceErr
}

func (f *fakeStore) GetAccountLedger(_ context.Context, query AccountLedgerQuery) (AccountLedgerData, error) {
	f.accountLedgerCalls++
	f.accountLedgerQuery = query
	return f.accountLedgerRes, f.accountLedgerErr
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

func requireDomainError(t *testing.T, err error, wantKind ErrorKind, wantReason Reason) {
	t.Helper()
	domainErr, ok := AsError(err)
	if !ok || domainErr.Kind != wantKind || domainErr.Reason != wantReason {
		t.Fatalf("error = %#v, want kind=%v reason=%q", err, wantKind, wantReason)
	}
}

func activeAccounts(ids ...uuid.UUID) map[uuid.UUID]Account {
	accounts := make(map[uuid.UUID]Account, len(ids))
	for _, id := range ids {
		accounts[id] = Account{ID: id, Code: "1000", Name: "Account", Type: AccountTypeAsset, IsActive: true}
	}
	return accounts
}

func validPostInput(debitAccountID, creditAccountID uuid.UUID) PostJournalInput {
	return PostJournalInput{
		PostingDate: " 2026-03-15 ",
		Description: "  Opening entry  ",
		Currency:    " irr ",
		Lines: []PostJournalLineInput{
			{AccountID: " " + debitAccountID.String() + " ", Side: EntrySideDebit, AmountMinor: 1200, Description: "  Cash  "},
			{AccountID: creditAccountID.String(), Side: EntrySideCredit, AmountMinor: 1200, Description: "Revenue"},
		},
		IdempotencyKey: "  key-1  ",
	}
}

func TestPostJournalSuccess(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	storedID := uuid.New()
	store := &fakeStore{
		accounts: activeAccounts(debitID, creditID),
		postRes:  Journal{ID: storedID, Number: 42},
	}
	svc := newTestService(t, store)

	journal, replay, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "  alice  ")
	if err != nil {
		t.Fatalf("PostJournal: %v", err)
	}
	if replay {
		t.Fatal("expected replay=false")
	}
	if journal.ID != storedID || journal.Number != 42 {
		t.Fatalf("unexpected returned journal: %+v", journal)
	}
	if store.replayLookupCalls != 1 || store.replayLookupKey != "key-1" {
		t.Fatalf("unexpected idempotency lookup: calls=%d key=%q", store.replayLookupCalls, store.replayLookupKey)
	}
	if store.periodLockedCalls != 1 || store.period != "2026-03" {
		t.Fatalf("unexpected period lock check: calls=%d period=%q", store.periodLockedCalls, store.period)
	}
	if store.postCalls != 1 {
		t.Fatalf("post calls = %d, want 1", store.postCalls)
	}

	posted := store.postJournal
	if posted.ID == uuid.Nil {
		t.Fatal("expected generated journal ID")
	}
	if posted.Number != 0 {
		t.Fatalf("service must not assign journal number, got %d", posted.Number)
	}
	if posted.PostingDate.Format("2006-01-02") != "2026-03-15" {
		t.Fatalf("posting date = %v", posted.PostingDate)
	}
	if posted.Description != "Opening entry" || posted.Currency != "IRR" {
		t.Fatalf("unexpected description/currency: %q %q", posted.Description, posted.Currency)
	}
	if posted.TotalDebitMinor != 1200 || posted.TotalCreditMinor != 1200 {
		t.Fatalf("unexpected totals: debit=%d credit=%d", posted.TotalDebitMinor, posted.TotalCreditMinor)
	}
	if posted.IdempotencyKey != "key-1" {
		t.Fatalf("idempotency key = %q, want key-1", posted.IdempotencyKey)
	}
	if len(posted.Lines) != 2 {
		t.Fatalf("lines len = %d, want 2", len(posted.Lines))
	}
	first, second := posted.Lines[0], posted.Lines[1]
	if first.LineNo != 1 || second.LineNo != 2 {
		t.Fatalf("unexpected line numbers: %d, %d", first.LineNo, second.LineNo)
	}
	if first.ID == uuid.Nil || second.ID == uuid.Nil {
		t.Fatal("expected generated line IDs")
	}
	if first.AccountID != debitID || second.AccountID != creditID {
		t.Fatalf("unexpected line account IDs: %v %v", first.AccountID, second.AccountID)
	}
	if first.Side != EntrySideDebit || second.Side != EntrySideCredit {
		t.Fatalf("unexpected sides: %q %q", first.Side, second.Side)
	}
	if first.Description != "Cash" || second.Description != "Revenue" {
		t.Fatalf("unexpected line descriptions: %q %q", first.Description, second.Description)
	}
	if store.getCalls != 2 {
		t.Fatalf("account lookups = %d, want 2", store.getCalls)
	}

	audit := store.postAudit
	if audit.ActorID != "alice" || audit.Action != "journal.post" ||
		audit.EntityType != "journal" || audit.EntityID != posted.ID.String() {
		t.Fatalf("unexpected audit: %+v", audit)
	}
	if audit.Metadata["posting_date"] != "2026-03-15" || audit.Metadata["currency"] != "IRR" ||
		audit.Metadata["line_count"] != 2 || audit.Metadata["idempotency_key"] != "key-1" {
		t.Fatalf("unexpected audit metadata: %+v", audit.Metadata)
	}
}

func TestPostJournalIdempotentReplay(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	existingID := uuid.New()
	store := &fakeStore{
		replayFound:  true,
		replayRes:    Journal{ID: existingID, Number: 9, IdempotencyKey: "key-1"},
		periodLocked: true,
	}
	svc := newTestService(t, store)

	journal, replay, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "alice")
	if err != nil {
		t.Fatalf("PostJournal replay: %v", err)
	}
	if !replay {
		t.Fatal("expected replay=true")
	}
	if journal.ID != existingID || journal.Number != 9 {
		t.Fatalf("unexpected replay journal: %+v", journal)
	}
	if store.replayLookupCalls != 1 || store.replayLookupKey != "key-1" {
		t.Fatalf("unexpected lookup: calls=%d key=%q", store.replayLookupCalls, store.replayLookupKey)
	}
	if store.periodLockedCalls != 0 || store.getCalls != 0 || store.postCalls != 0 {
		t.Fatalf("replay must not create journal or run checks: locked=%d get=%d post=%d",
			store.periodLockedCalls, store.getCalls, store.postCalls)
	}
}

func TestPostJournalUnbalanced(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	input := validPostInput(debitID, creditID)
	input.Lines[1].AmountMinor = 1199
	store := &fakeStore{}
	svc := newTestService(t, store)

	_, _, err := svc.PostJournal(context.Background(), input, "alice")
	requireDomainError(t, err, KindInvalidArgument, ReasonUnbalancedJournal)
	if store.postCalls != 0 || store.getCalls != 0 {
		t.Fatalf("unexpected store calls: post=%d get=%d", store.postCalls, store.getCalls)
	}
}

func TestPostJournalInactiveAccount(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	accounts := activeAccounts(debitID)
	accounts[creditID] = Account{ID: creditID, IsActive: false}
	store := &fakeStore{accounts: accounts}
	svc := newTestService(t, store)

	_, _, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "alice")
	requireDomainError(t, err, KindFailedPrecondition, ReasonAccountInactive)
	if store.postCalls != 0 {
		t.Fatalf("post calls = %d, want 0", store.postCalls)
	}
}

func TestPostJournalMissingAccount(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	store := &fakeStore{accounts: activeAccounts(debitID)}
	svc := newTestService(t, store)

	_, _, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "alice")
	requireDomainError(t, err, KindNotFound, ReasonAccountNotFound)
	if store.postCalls != 0 {
		t.Fatalf("post calls = %d, want 0", store.postCalls)
	}
}

func TestPostJournalInvalidCurrency(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	input := validPostInput(debitID, creditID)
	input.Currency = " usd "
	store := &fakeStore{}
	svc := newTestService(t, store)

	_, _, err := svc.PostJournal(context.Background(), input, "alice")
	requireDomainError(t, err, KindInvalidArgument, ReasonInvalidCurrency)
	if store.postCalls != 0 || store.getCalls != 0 {
		t.Fatalf("unexpected store calls: post=%d get=%d", store.postCalls, store.getCalls)
	}
}

func TestPostJournalPeriodLocked(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	store := &fakeStore{periodLocked: true}
	svc := newTestService(t, store)

	_, _, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "alice")
	requireDomainError(t, err, KindFailedPrecondition, ReasonPeriodLocked)
	if store.period != "2026-03" || store.postCalls != 0 {
		t.Fatalf("period=%q post=%d", store.period, store.postCalls)
	}
}

func TestPostJournalValidation(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	tooManyLines := make([]PostJournalLineInput, MaxJournalLines+1)
	for i := range tooManyLines {
		tooManyLines[i] = PostJournalLineInput{AccountID: debitID.String(), Side: EntrySideDebit, AmountMinor: 1}
	}
	manyLines := make([]PostJournalLineInput, 3)
	for i := range manyLines {
		manyLines[i] = PostJournalLineInput{AccountID: debitID.String(), Side: EntrySideDebit, AmountMinor: 1}
	}

	tests := []struct {
		name   string
		mutate func(*PostJournalInput)
	}{
		{name: "empty date", mutate: func(in *PostJournalInput) { in.PostingDate = " " }},
		{name: "bad date format", mutate: func(in *PostJournalInput) { in.PostingDate = "2026-3-15" }},
		{name: "bad calendar date", mutate: func(in *PostJournalInput) { in.PostingDate = "2026-02-30" }},
		{name: "date with time", mutate: func(in *PostJournalInput) { in.PostingDate = "2026-03-15T00:00:00Z" }},
		{name: "long journal description", mutate: func(in *PostJournalInput) {
			in.Description = strings.Repeat("d", MaxJournalDescriptionLength+1)
		}},
		{name: "one line", mutate: func(in *PostJournalInput) { in.Lines = in.Lines[:1] }},
		{name: "too many lines", mutate: func(in *PostJournalInput) { in.Lines = tooManyLines }},
		{name: "empty account id", mutate: func(in *PostJournalInput) { in.Lines[0].AccountID = " " }},
		{name: "bad account id", mutate: func(in *PostJournalInput) { in.Lines[0].AccountID = "not-a-uuid" }},
		{name: "nil account id", mutate: func(in *PostJournalInput) { in.Lines[0].AccountID = uuid.Nil.String() }},
		{name: "empty side", mutate: func(in *PostJournalInput) { in.Lines[0].Side = EntrySideUnspecified }},
		{name: "unknown side", mutate: func(in *PostJournalInput) { in.Lines[0].Side = EntrySide("other") }},
		{name: "zero amount", mutate: func(in *PostJournalInput) { in.Lines[0].AmountMinor = 0 }},
		{name: "negative amount", mutate: func(in *PostJournalInput) { in.Lines[0].AmountMinor = -5 }},
		{name: "long line description", mutate: func(in *PostJournalInput) {
			in.Lines[0].Description = strings.Repeat("d", MaxJournalLineDescriptionLength+1)
		}},
		{name: "long idempotency key", mutate: func(in *PostJournalInput) {
			in.IdempotencyKey = strings.Repeat("k", MaxIdempotencyKeyLength+1)
		}},
		{name: "all debit", mutate: func(in *PostJournalInput) { in.Lines = manyLines }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := validPostInput(debitID, creditID)
			tc.mutate(&input)
			store := &fakeStore{}
			svc := newTestService(t, store)
			_, _, err := svc.PostJournal(context.Background(), input, "alice")
			if !IsKind(err, KindInvalidArgument) {
				t.Fatalf("expected invalid argument, got %v", err)
			}
			if store.postCalls != 0 {
				t.Fatalf("post calls = %d, want 0", store.postCalls)
			}
		})
	}
}

func TestPostJournalMaxLengthsAccepted(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	input := validPostInput(debitID, creditID)
	input.Description = strings.Repeat("d", MaxJournalDescriptionLength)
	input.Lines[0].Description = strings.Repeat("l", MaxJournalLineDescriptionLength)
	input.IdempotencyKey = strings.Repeat("k", MaxIdempotencyKeyLength)
	store := &fakeStore{accounts: activeAccounts(debitID, creditID)}
	svc := newTestService(t, store)

	if _, _, err := svc.PostJournal(context.Background(), input, "alice"); err != nil {
		t.Fatalf("PostJournal: %v", err)
	}
}

func TestPostJournalStoreErrors(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	boom := errors.New("boom")

	store := &fakeStore{replayLookupErr: boom}
	svc := newTestService(t, store)
	if _, _, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected replay lookup error, got %v", err)
	}

	store = &fakeStore{periodLockedErr: boom}
	svc = newTestService(t, store)
	if _, _, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected period lock error, got %v", err)
	}

	store = &fakeStore{accounts: activeAccounts(debitID, creditID), postErr: boom}
	svc = newTestService(t, store)
	if _, _, err := svc.PostJournal(context.Background(), validPostInput(debitID, creditID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected post error, got %v", err)
	}
}

func TestPostJournalPeriodCheckBeforeCurrency(t *testing.T) {
	debitID := uuid.New()
	creditID := uuid.New()
	input := validPostInput(debitID, creditID)
	input.Currency = "USD"
	store := &fakeStore{periodLocked: true}
	svc := newTestService(t, store)

	_, _, err := svc.PostJournal(context.Background(), input, "alice")
	requireDomainError(t, err, KindFailedPrecondition, ReasonPeriodLocked)
	if store.period != "2026-03" {
		t.Fatalf("period = %q, want 2026-03", store.period)
	}
}

func TestGetJournal(t *testing.T) {
	id := uuid.New()
	want := Journal{ID: id, Number: 3, PostingDate: time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)}
	store := &fakeStore{getJournalRes: want}
	svc := newTestService(t, store)

	got, err := svc.GetJournal(context.Background(), "  "+id.String()+"  ")
	if err != nil {
		t.Fatalf("GetJournal: %v", err)
	}
	if got.ID != id || store.getJournalID != id || store.getJournalCalls != 1 {
		t.Fatalf("unexpected GetJournal result/call: %+v id=%v calls=%d", got, store.getJournalID, store.getJournalCalls)
	}

	for _, rawID := range []string{"", "  ", "not-a-uuid", uuid.Nil.String()} {
		store := &fakeStore{}
		svc := newTestService(t, store)
		_, err := svc.GetJournal(context.Background(), rawID)
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("id %q: expected invalid argument, got %v", rawID, err)
		}
		if store.getJournalCalls != 0 {
			t.Fatalf("id %q: store get journal calls = %d, want 0", rawID, store.getJournalCalls)
		}
	}

	store = &fakeStore{getJournalErr: NotFound(ReasonNotFound, "journal not found")}
	svc = newTestService(t, store)
	_, err = svc.GetJournal(context.Background(), uuid.New().String())
	requireDomainError(t, err, KindNotFound, ReasonNotFound)
}

func TestListJournalsNormalization(t *testing.T) {
	tests := []struct {
		name       string
		input      ListJournalsInput
		wantLimit  int
		wantOffset int
		wantFrom   string
		wantTo     string
	}{
		{name: "defaults", input: ListJournalsInput{}, wantLimit: DefaultJournalListLimit, wantOffset: 0},
		{name: "caps max", input: ListJournalsInput{Limit: MaxJournalListLimit + 50}, wantLimit: MaxJournalListLimit},
		{
			name:       "keeps values and normalizes dates",
			input:      ListJournalsInput{Limit: 25, Offset: 7, FromDate: " 2026-03-01 ", ToDate: "2026-03-31"},
			wantLimit:  25,
			wantOffset: 7,
			wantFrom:   "2026-03-01",
			wantTo:     "2026-03-31",
		},
		{name: "blank dates", input: ListJournalsInput{FromDate: "  ", ToDate: " "}, wantLimit: DefaultJournalListLimit, wantOffset: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			want := []Journal{{ID: uuid.New(), Number: 4, Lines: []JournalLine{{LineNo: 1}}}}
			store := &fakeStore{listJournalsRes: want}
			svc := newTestService(t, store)
			got, err := svc.ListJournals(context.Background(), tc.input)
			if err != nil {
				t.Fatalf("ListJournals: %v", err)
			}
			if len(got) != 1 || got[0].ID != want[0].ID {
				t.Fatalf("unexpected list result: %+v", got)
			}
			normalized := store.listJournalsInput
			if normalized.Limit != tc.wantLimit || normalized.Offset != tc.wantOffset ||
				normalized.FromDate != tc.wantFrom || normalized.ToDate != tc.wantTo {
				t.Fatalf("unexpected normalized input: %+v", normalized)
			}
		})
	}
}

func TestListJournalsValidationAndStoreError(t *testing.T) {
	tests := []ListJournalsInput{
		{Limit: -1},
		{Offset: -1},
		{FromDate: "2026-3-01"},
		{FromDate: "not-a-date"},
		{ToDate: "2026-02-30"},
		{ToDate: "2026-03-31T00:00:00Z"},
	}
	for _, input := range tests {
		store := &fakeStore{}
		svc := newTestService(t, store)
		_, err := svc.ListJournals(context.Background(), input)
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("input %+v: expected invalid argument, got %v", input, err)
		}
		if store.listJournalsCalls != 0 {
			t.Fatalf("input %+v: store list calls = %d, want 0", input, store.listJournalsCalls)
		}
	}

	boom := errors.New("boom")
	svc := newTestService(t, &fakeStore{listJournalsErr: boom})
	if _, err := svc.ListJournals(context.Background(), ListJournalsInput{}); !errors.Is(err, boom) {
		t.Fatalf("expected store error, got %v", err)
	}
}

func sampleTargetJournal(id uuid.UUID) Journal {
	return Journal{
		ID:               id,
		Number:           12,
		PostingDate:      time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC),
		Description:      "Original entry",
		Currency:         "IRR",
		TotalDebitMinor:  500,
		TotalCreditMinor: 500,
		Lines: []JournalLine{
			{
				ID:          uuid.MustParse("88888888-8888-8888-8888-888888888888"),
				AccountID:   uuid.MustParse("99999999-9999-9999-9999-999999999999"),
				Side:        EntrySideDebit,
				AmountMinor: 500,
				Description: "Debit line",
				LineNo:      1,
			},
			{
				ID:          uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
				AccountID:   uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
				Side:        EntrySideCredit,
				AmountMinor: 500,
				Description: "Credit line",
				LineNo:      2,
			},
		},
	}
}

func validReverseInput(targetID uuid.UUID) ReverseJournalInput {
	return ReverseJournalInput{
		JournalID:      "  " + targetID.String() + "  ",
		PostingDate:    " 2026-04-01 ",
		Description:    "  ",
		IdempotencyKey: "  rev-key  ",
	}
}

func TestReverseJournalSuccess(t *testing.T) {
	targetID := uuid.New()
	target := sampleTargetJournal(targetID)
	reversalID := uuid.New()
	store := &fakeStore{
		getJournalRes: target,
		postRes:       Journal{ID: reversalID, Number: 13, ReversalOfID: &targetID},
	}
	svc := newTestService(t, store)

	journal, replay, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "  alice  ")
	if err != nil {
		t.Fatalf("ReverseJournal: %v", err)
	}
	if replay {
		t.Fatal("expected replay=false")
	}
	if journal.ID != reversalID || journal.Number != 13 {
		t.Fatalf("unexpected returned journal: %+v", journal)
	}
	if store.getJournalID != targetID || store.reversalLookupID != targetID || store.reversalLookupCalls != 1 {
		t.Fatalf("unexpected target lookup: get=%v reversal=%v calls=%d",
			store.getJournalID, store.reversalLookupID, store.reversalLookupCalls)
	}
	if store.replayLookupCalls != 1 || store.replayLookupKey != "rev-key" {
		t.Fatalf("unexpected idempotency lookup: calls=%d key=%q", store.replayLookupCalls, store.replayLookupKey)
	}
	if store.periodLockedCalls != 1 || store.period != "2026-04" {
		t.Fatalf("unexpected period lock check: calls=%d period=%q", store.periodLockedCalls, store.period)
	}
	if store.postCalls != 1 {
		t.Fatalf("post calls = %d, want 1", store.postCalls)
	}

	posted := store.postJournal
	if posted.ID == uuid.Nil || posted.ID == targetID {
		t.Fatalf("unexpected reversal journal ID: %v", posted.ID)
	}
	if posted.PostingDate.Format("2006-01-02") != "2026-04-01" {
		t.Fatalf("posting date = %v", posted.PostingDate)
	}
	if posted.Description != "Reversal of journal #12" {
		t.Fatalf("description = %q", posted.Description)
	}
	if posted.Currency != "IRR" {
		t.Fatalf("currency = %q, want IRR", posted.Currency)
	}
	if posted.ReversalOfID == nil || *posted.ReversalOfID != targetID {
		t.Fatalf("reversal_of_id = %v, want %v", posted.ReversalOfID, targetID)
	}
	if posted.TotalDebitMinor != 500 || posted.TotalCreditMinor != 500 {
		t.Fatalf("unexpected totals: %d %d", posted.TotalDebitMinor, posted.TotalCreditMinor)
	}
	if posted.IdempotencyKey != "rev-key" {
		t.Fatalf("idempotency key = %q, want rev-key", posted.IdempotencyKey)
	}
	if len(posted.Lines) != 2 {
		t.Fatalf("lines len = %d, want 2", len(posted.Lines))
	}
	first, second := posted.Lines[0], posted.Lines[1]
	if first.Side != EntrySideCredit || second.Side != EntrySideDebit {
		t.Fatalf("expected reversed sides, got %q %q", first.Side, second.Side)
	}
	if first.AmountMinor != 500 || second.AmountMinor != 500 {
		t.Fatalf("unexpected amounts: %d %d", first.AmountMinor, second.AmountMinor)
	}
	if first.AccountID != target.Lines[0].AccountID || second.AccountID != target.Lines[1].AccountID {
		t.Fatalf("unexpected accounts: %v %v", first.AccountID, second.AccountID)
	}
	if first.Description != "Debit line" || second.Description != "Credit line" {
		t.Fatalf("unexpected line descriptions: %q %q", first.Description, second.Description)
	}
	if first.LineNo != 1 || second.LineNo != 2 {
		t.Fatalf("unexpected line numbers: %d %d", first.LineNo, second.LineNo)
	}
	if first.ID == target.Lines[0].ID || second.ID == target.Lines[1].ID || first.ID == uuid.Nil || second.ID == uuid.Nil {
		t.Fatalf("expected new line IDs, got %v %v", first.ID, second.ID)
	}
	if target.Lines[0].Side != EntrySideDebit || target.Lines[1].Side != EntrySideCredit {
		t.Fatal("original journal lines must not be mutated")
	}

	audit := store.postAudit
	if audit.ActorID != "alice" || audit.Action != "journal.reverse" ||
		audit.EntityType != "journal" || audit.EntityID != posted.ID.String() {
		t.Fatalf("unexpected audit: %+v", audit)
	}
	if audit.Metadata["reversal_of_id"] != targetID.String() ||
		audit.Metadata["posting_date"] != "2026-04-01" ||
		audit.Metadata["idempotency_key"] != "rev-key" {
		t.Fatalf("unexpected audit metadata: %+v", audit.Metadata)
	}
}

func TestReverseJournalCustomDescription(t *testing.T) {
	targetID := uuid.New()
	target := sampleTargetJournal(targetID)
	store := &fakeStore{getJournalRes: target}
	svc := newTestService(t, store)
	input := validReverseInput(targetID)
	input.Description = "  Correcting entry  "

	if _, _, err := svc.ReverseJournal(context.Background(), input, "alice"); err != nil {
		t.Fatalf("ReverseJournal: %v", err)
	}
	if store.postJournal.Description != "Correcting entry" {
		t.Fatalf("description = %q, want Correcting entry", store.postJournal.Description)
	}
}

func TestReverseJournalReversalOfReversal(t *testing.T) {
	targetID := uuid.New()
	originalID := uuid.New()
	target := sampleTargetJournal(targetID)
	target.ReversalOfID = &originalID
	store := &fakeStore{getJournalRes: target}
	svc := newTestService(t, store)

	_, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice")
	requireDomainError(t, err, KindFailedPrecondition, ReasonCannotReverseReversal)
	if store.reversalLookupCalls != 0 || store.postCalls != 0 {
		t.Fatalf("unexpected store calls: reversalLookup=%d post=%d", store.reversalLookupCalls, store.postCalls)
	}
}

func TestReverseJournalAlreadyReversed(t *testing.T) {
	targetID := uuid.New()
	store := &fakeStore{
		getJournalRes: sampleTargetJournal(targetID),
		reversalFound: true,
		reversalRes:   Journal{ID: uuid.New()},
	}
	svc := newTestService(t, store)

	_, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice")
	requireDomainError(t, err, KindFailedPrecondition, ReasonJournalAlreadyReversed)
	if store.reversalLookupID != targetID || store.postCalls != 0 {
		t.Fatalf("unexpected store calls: reversalID=%v post=%d", store.reversalLookupID, store.postCalls)
	}
}

func TestReverseJournalMissing(t *testing.T) {
	targetID := uuid.New()
	store := &fakeStore{getJournalErr: NotFound(ReasonNotFound, "journal not found")}
	svc := newTestService(t, store)

	_, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice")
	requireDomainError(t, err, KindNotFound, ReasonNotFound)
	if store.postCalls != 0 {
		t.Fatalf("post calls = %d, want 0", store.postCalls)
	}
}

func TestReverseJournalInvalidIDAndValidation(t *testing.T) {
	for _, rawID := range []string{"", "  ", "not-a-uuid", uuid.Nil.String()} {
		store := &fakeStore{}
		svc := newTestService(t, store)
		input := ReverseJournalInput{JournalID: rawID, PostingDate: "2026-04-01"}
		_, _, err := svc.ReverseJournal(context.Background(), input, "alice")
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("id %q: expected invalid argument, got %v", rawID, err)
		}
		if store.getJournalCalls != 0 || store.postCalls != 0 {
			t.Fatalf("id %q: unexpected store calls get=%d post=%d", rawID, store.getJournalCalls, store.postCalls)
		}
	}

	targetID := uuid.New()
	tests := []struct {
		name   string
		mutate func(*ReverseJournalInput)
	}{
		{name: "empty posting date", mutate: func(in *ReverseJournalInput) { in.PostingDate = " " }},
		{name: "bad posting date", mutate: func(in *ReverseJournalInput) { in.PostingDate = "2026-4-01" }},
		{name: "invalid calendar date", mutate: func(in *ReverseJournalInput) { in.PostingDate = "2026-02-30" }},
		{name: "long description", mutate: func(in *ReverseJournalInput) {
			in.Description = strings.Repeat("d", MaxJournalDescriptionLength+1)
		}},
		{name: "long idempotency key", mutate: func(in *ReverseJournalInput) {
			in.IdempotencyKey = strings.Repeat("k", MaxIdempotencyKeyLength+1)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := validReverseInput(targetID)
			tc.mutate(&input)
			store := &fakeStore{getJournalRes: sampleTargetJournal(targetID)}
			svc := newTestService(t, store)
			_, _, err := svc.ReverseJournal(context.Background(), input, "alice")
			if !IsKind(err, KindInvalidArgument) {
				t.Fatalf("expected invalid argument, got %v", err)
			}
			if store.postCalls != 0 {
				t.Fatalf("post calls = %d, want 0", store.postCalls)
			}
		})
	}
}

func TestReverseJournalLockedPeriod(t *testing.T) {
	targetID := uuid.New()
	store := &fakeStore{
		getJournalRes: sampleTargetJournal(targetID),
		periodLocked:  true,
	}
	svc := newTestService(t, store)

	_, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice")
	requireDomainError(t, err, KindFailedPrecondition, ReasonPeriodLocked)
	if store.period != "2026-04" || store.postCalls != 0 {
		t.Fatalf("period=%q post=%d", store.period, store.postCalls)
	}
}

func TestReverseJournalIdempotentReplay(t *testing.T) {
	targetID := uuid.New()
	existingID := uuid.New()
	existing := Journal{
		ID:           existingID,
		Number:       20,
		ReversalOfID: &targetID,
	}
	store := &fakeStore{
		getJournalRes: sampleTargetJournal(targetID),
		replayFound:   true,
		replayRes:     existing,
		periodLocked:  true,
	}
	svc := newTestService(t, store)

	journal, replay, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice")
	if err != nil {
		t.Fatalf("ReverseJournal replay: %v", err)
	}
	if !replay || journal.ID != existingID || journal.Number != 20 {
		t.Fatalf("unexpected replay result: replay=%v journal=%+v", replay, journal)
	}
	if store.replayLookupKey != "rev-key" {
		t.Fatalf("lookup key = %q, want rev-key", store.replayLookupKey)
	}
	if store.getJournalCalls != 0 || store.reversalLookupCalls != 0 || store.periodLockedCalls != 0 || store.postCalls != 0 {
		t.Fatalf("replay must short-circuit: get=%d reversal=%d locked=%d post=%d",
			store.getJournalCalls, store.reversalLookupCalls, store.periodLockedCalls, store.postCalls)
	}
}

func TestReverseJournalIdempotencyKeyConflict(t *testing.T) {
	targetID := uuid.New()
	otherID := uuid.New()
	tests := []struct {
		name     string
		existing Journal
	}{
		{name: "regular journal with key", existing: Journal{ID: uuid.New(), Number: 3}},
		{name: "reversal of another journal", existing: Journal{ID: uuid.New(), Number: 4, ReversalOfID: &otherID}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{
				getJournalRes: sampleTargetJournal(targetID),
				replayFound:   true,
				replayRes:     tc.existing,
			}
			svc := newTestService(t, store)
			_, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice")
			requireDomainError(t, err, KindConflict, ReasonIdempotencyKeyConflict)
			if store.getJournalCalls != 0 || store.postCalls != 0 {
				t.Fatalf("unexpected store calls: get=%d post=%d", store.getJournalCalls, store.postCalls)
			}
		})
	}
}

func TestReverseJournalStoreErrors(t *testing.T) {
	targetID := uuid.New()
	boom := errors.New("boom")

	store := &fakeStore{replayLookupErr: boom}
	svc := newTestService(t, store)
	if _, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected replay lookup error, got %v", err)
	}

	store = &fakeStore{getJournalErr: boom}
	svc = newTestService(t, store)
	if _, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected get journal error, got %v", err)
	}

	store = &fakeStore{getJournalRes: sampleTargetJournal(targetID), reversalErr: boom}
	svc = newTestService(t, store)
	if _, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected reversal lookup error, got %v", err)
	}

	store = &fakeStore{getJournalRes: sampleTargetJournal(targetID), periodLockedErr: boom}
	svc = newTestService(t, store)
	if _, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected period lock error, got %v", err)
	}

	store = &fakeStore{getJournalRes: sampleTargetJournal(targetID), postErr: boom}
	svc = newTestService(t, store)
	if _, _, err := svc.ReverseJournal(context.Background(), validReverseInput(targetID), "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected post error, got %v", err)
	}
}

func TestLockPeriodNew(t *testing.T) {
	ts := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{lockPeriodRes: PeriodLock{Period: "2026-03", LockedAt: ts}}
	svc := newTestService(t, store)

	lock, err := svc.LockPeriod(context.Background(), " 2026-03 ", "  alice  ")
	if err != nil {
		t.Fatalf("LockPeriod: %v", err)
	}
	if lock.Period != "2026-03" || !lock.LockedAt.Equal(ts) {
		t.Fatalf("unexpected lock: %+v", lock)
	}
	if store.lockPeriodCalls != 1 || store.lockPeriodValue != "2026-03" {
		t.Fatalf("unexpected store call: calls=%d period=%q", store.lockPeriodCalls, store.lockPeriodValue)
	}
	audit := store.lockPeriodAudit
	if audit.ActorID != "alice" || audit.Action != "period.lock" ||
		audit.EntityType != "period_lock" || audit.EntityID != "2026-03" {
		t.Fatalf("unexpected audit: %+v", audit)
	}
	if audit.Metadata["period"] != "2026-03" {
		t.Fatalf("unexpected audit metadata: %+v", audit.Metadata)
	}
}

func TestLockPeriodIdempotentDuplicate(t *testing.T) {
	ts := time.Date(2026, 3, 1, 8, 30, 0, 0, time.UTC)
	store := &fakeStore{lockPeriodRes: PeriodLock{Period: "2026-03", LockedAt: ts}}
	svc := newTestService(t, store)

	lock, err := svc.LockPeriod(context.Background(), "2026-03", "alice")
	if err != nil {
		t.Fatalf("LockPeriod duplicate: %v", err)
	}
	if !lock.LockedAt.Equal(ts) || store.lockPeriodCalls != 1 {
		t.Fatalf("expected existing lock, got %+v calls=%d", lock, store.lockPeriodCalls)
	}
}

func TestLockPeriodInvalid(t *testing.T) {
	for _, period := range []string{"", "  ", "2026-3", "2026-00", "2026-13", "2026/03", "2026-03-01", "not-a-period", "26-03"} {
		store := &fakeStore{}
		svc := newTestService(t, store)
		_, err := svc.LockPeriod(context.Background(), period, "alice")
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("period %q: expected invalid argument, got %v", period, err)
		}
		if store.lockPeriodCalls != 0 {
			t.Fatalf("period %q: store lock calls = %d, want 0", period, store.lockPeriodCalls)
		}
	}
}

func TestLockPeriodStoreError(t *testing.T) {
	boom := errors.New("boom")
	svc := newTestService(t, &fakeStore{lockPeriodErr: boom})
	if _, err := svc.LockPeriod(context.Background(), "2026-03", "alice"); !errors.Is(err, boom) {
		t.Fatalf("expected store error, got %v", err)
	}
}

func TestListPeriodLocks(t *testing.T) {
	want := []PeriodLock{
		{Period: "2026-01", LockedAt: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)},
		{Period: "2026-03", LockedAt: time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)},
	}
	store := &fakeStore{listPeriodLocksRes: want}
	svc := newTestService(t, store)

	got, err := svc.ListPeriodLocks(context.Background())
	if err != nil {
		t.Fatalf("ListPeriodLocks: %v", err)
	}
	if len(got) != 2 || got[0].Period != "2026-01" || got[1].Period != "2026-03" {
		t.Fatalf("unexpected locks: %+v", got)
	}
	if store.listPeriodLocksCalls != 1 {
		t.Fatalf("list period locks calls = %d, want 1", store.listPeriodLocksCalls)
	}

	boom := errors.New("boom")
	svc = newTestService(t, &fakeStore{listPeriodLocksErr: boom})
	if _, err := svc.ListPeriodLocks(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("expected store error, got %v", err)
	}
}

func TestGetTrialBalance(t *testing.T) {
	accA := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	accB := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	store := &fakeStore{trialBalanceRes: []TrialBalanceRow{
		{AccountID: accA, AccountCode: "1000", AccountName: "Cash", AccountType: AccountTypeAsset, DebitMinor: 1500, CreditMinor: 200},
		{AccountID: accB, AccountCode: "4000", AccountName: "Sales", AccountType: AccountTypeIncome, DebitMinor: 0, CreditMinor: 1300},
	}}
	svc := newTestService(t, store)

	report, err := svc.GetTrialBalance(context.Background(), GetTrialBalanceInput{AsOfDate: " 2026-03-31 "})
	if err != nil {
		t.Fatalf("GetTrialBalance: %v", err)
	}
	if store.trialBalanceCalls != 1 || store.trialBalanceAsOf != "2026-03-31" {
		t.Fatalf("store trial balance calls = %d as_of = %q", store.trialBalanceCalls, store.trialBalanceAsOf)
	}
	if len(report.Rows) != 2 {
		t.Fatalf("rows len = %d, want 2", len(report.Rows))
	}
	if report.Rows[0].BalanceMinor != 1300 || report.Rows[1].BalanceMinor != -1300 {
		t.Fatalf("unexpected balances: %+v", report.Rows)
	}
	if report.TotalDebitMinor != 1500 || report.TotalCreditMinor != 1500 {
		t.Fatalf("totals = %d/%d, want 1500/1500", report.TotalDebitMinor, report.TotalCreditMinor)
	}
	if report.Currency != "IRR" {
		t.Fatalf("currency = %q, want IRR", report.Currency)
	}

	emptyStore := &fakeStore{}
	emptyReport, err := newTestService(t, emptyStore).GetTrialBalance(context.Background(), GetTrialBalanceInput{})
	if err != nil {
		t.Fatalf("GetTrialBalance empty: %v", err)
	}
	if emptyStore.trialBalanceAsOf != "" {
		t.Fatalf("empty as_of forwarded %q, want empty", emptyStore.trialBalanceAsOf)
	}
	if emptyReport.Rows == nil || len(emptyReport.Rows) != 0 {
		t.Fatalf("expected non-nil empty rows, got %#v", emptyReport.Rows)
	}
	if emptyReport.TotalDebitMinor != 0 || emptyReport.TotalCreditMinor != 0 || emptyReport.Currency != "IRR" {
		t.Fatalf("unexpected empty report: %+v", emptyReport)
	}
}

func TestGetTrialBalanceValidationAndStoreError(t *testing.T) {
	store := &fakeStore{}
	svc := newTestService(t, store)
	for _, asOf := range []string{"bad", "2026-3-1", "2026-02-30"} {
		_, err := svc.GetTrialBalance(context.Background(), GetTrialBalanceInput{AsOfDate: asOf})
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("as_of %q: expected invalid argument, got %v", asOf, err)
		}
		if store.trialBalanceCalls != 0 {
			t.Fatalf("as_of %q: store calls = %d, want 0", asOf, store.trialBalanceCalls)
		}
	}

	boom := errors.New("boom")
	svc = newTestService(t, &fakeStore{trialBalanceErr: boom})
	if _, err := svc.GetTrialBalance(context.Background(), GetTrialBalanceInput{}); !errors.Is(err, boom) {
		t.Fatalf("expected store error, got %v", err)
	}
}

func TestGetAccountLedgerCalculation(t *testing.T) {
	accountID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	journal1 := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	journal2 := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	journal3 := uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
	store := &fakeStore{
		accounts: map[uuid.UUID]Account{
			accountID: {ID: accountID, Code: "1000", Name: "Cash", Type: AccountTypeAsset, IsActive: false},
		},
		accountLedgerRes: AccountLedgerData{
			OpeningBalanceMinor: 250,
			Entries: []AccountLedgerEntry{
				{JournalID: journal1, JournalNumber: 2, PostingDate: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), JournalDescription: "deposit", LineDescription: "cash in", Side: EntrySideDebit, AmountMinor: 500},
				{JournalID: journal2, JournalNumber: 3, PostingDate: time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC), JournalDescription: "payment", LineDescription: "cash out", Side: EntrySideCredit, AmountMinor: 200},
				{JournalID: journal3, JournalNumber: 4, PostingDate: time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC), JournalDescription: "withdraw", LineDescription: "cash out", Side: EntrySideCredit, AmountMinor: 1000},
			},
		},
	}
	svc := newTestService(t, store)

	report, err := svc.GetAccountLedger(context.Background(), GetAccountLedgerInput{
		AccountID: accountID.String(),
		FromDate:  "2026-03-01",
		ToDate:    "2026-03-31",
	})
	if err != nil {
		t.Fatalf("GetAccountLedger: %v", err)
	}
	if store.getCalls != 1 || store.getID != accountID {
		t.Fatalf("get account calls = %d id = %s", store.getCalls, store.getID)
	}
	if store.accountLedgerCalls != 1 {
		t.Fatalf("account ledger calls = %d, want 1", store.accountLedgerCalls)
	}
	wantQuery := AccountLedgerQuery{AccountID: accountID, FromDate: "2026-03-01", ToDate: "2026-03-31"}
	if store.accountLedgerQuery != wantQuery {
		t.Fatalf("query = %+v, want %+v", store.accountLedgerQuery, wantQuery)
	}
	if report.OpeningBalanceMinor != 250 || report.ClosingBalanceMinor != -450 {
		t.Fatalf("opening/closing = %d/%d, want 250/-450", report.OpeningBalanceMinor, report.ClosingBalanceMinor)
	}
	if report.Currency != "IRR" {
		t.Fatalf("currency = %q, want IRR", report.Currency)
	}
	if len(report.Entries) != 3 {
		t.Fatalf("entries len = %d, want 3", len(report.Entries))
	}
	wantRunning := []int64{750, 550, -450}
	for i, want := range wantRunning {
		if report.Entries[i].RunningBalanceMinor != want {
			t.Fatalf("entry %d running = %d, want %d", i, report.Entries[i].RunningBalanceMinor, want)
		}
	}
	if report.Entries[0].JournalDescription != "deposit" || report.Entries[0].LineDescription != "cash in" {
		t.Fatalf("unexpected descriptions: %+v", report.Entries[0])
	}
}

func TestGetAccountLedgerEmptyFromAndEmptyEntries(t *testing.T) {
	accountID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	store := &fakeStore{
		accounts: map[uuid.UUID]Account{
			accountID: {ID: accountID, Code: "1000", Name: "Cash", Type: AccountTypeAsset, IsActive: true},
		},
		accountLedgerRes: AccountLedgerData{
			OpeningBalanceMinor: 999,
			Entries: []AccountLedgerEntry{
				{JournalNumber: 1, PostingDate: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), Side: EntrySideDebit, AmountMinor: 100},
			},
		},
	}
	svc := newTestService(t, store)

	report, err := svc.GetAccountLedger(context.Background(), GetAccountLedgerInput{AccountID: accountID.String()})
	if err != nil {
		t.Fatalf("GetAccountLedger without dates: %v", err)
	}
	if store.accountLedgerQuery.FromDate != "" || store.accountLedgerQuery.ToDate != "" {
		t.Fatalf("expected empty date filters, got %+v", store.accountLedgerQuery)
	}
	if report.OpeningBalanceMinor != 0 || report.ClosingBalanceMinor != 100 {
		t.Fatalf("opening/closing = %d/%d, want 0/100", report.OpeningBalanceMinor, report.ClosingBalanceMinor)
	}
	if len(report.Entries) != 1 || report.Entries[0].RunningBalanceMinor != 100 {
		t.Fatalf("unexpected entries: %+v", report.Entries)
	}

	emptyStore := &fakeStore{
		accounts: map[uuid.UUID]Account{
			accountID: {ID: accountID, Code: "1000", Name: "Cash", Type: AccountTypeAsset, IsActive: true},
		},
		accountLedgerRes: AccountLedgerData{OpeningBalanceMinor: 300},
	}
	emptyReport, err := newTestService(t, emptyStore).GetAccountLedger(context.Background(), GetAccountLedgerInput{
		AccountID: accountID.String(),
		FromDate:  "2026-02-01",
		ToDate:    "2026-02-28",
	})
	if err != nil {
		t.Fatalf("GetAccountLedger empty: %v", err)
	}
	if emptyReport.Entries == nil || len(emptyReport.Entries) != 0 {
		t.Fatalf("expected non-nil empty entries, got %#v", emptyReport.Entries)
	}
	if emptyReport.OpeningBalanceMinor != 300 || emptyReport.ClosingBalanceMinor != 300 {
		t.Fatalf("empty opening/closing = %d/%d, want 300/300", emptyReport.OpeningBalanceMinor, emptyReport.ClosingBalanceMinor)
	}
}

func TestGetAccountLedgerValidationAndErrors(t *testing.T) {
	accountID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	validAccount := map[uuid.UUID]Account{
		accountID: {ID: accountID, Code: "1000", Name: "Cash", Type: AccountTypeAsset, IsActive: true},
	}

	for _, id := range []string{"", "bad", uuid.Nil.String()} {
		store := &fakeStore{accounts: validAccount}
		_, err := newTestService(t, store).GetAccountLedger(context.Background(), GetAccountLedgerInput{AccountID: id})
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("account id %q: expected invalid argument, got %v", id, err)
		}
		if store.getCalls != 0 || store.accountLedgerCalls != 0 {
			t.Fatalf("account id %q: unexpected store calls", id)
		}
	}

	invalidDates := []GetAccountLedgerInput{
		{AccountID: accountID.String(), FromDate: "bad"},
		{AccountID: accountID.String(), ToDate: "2026-02-30"},
		{AccountID: accountID.String(), FromDate: "2026-04-01", ToDate: "2026-03-01"},
	}
	for _, input := range invalidDates {
		store := &fakeStore{accounts: validAccount}
		_, err := newTestService(t, store).GetAccountLedger(context.Background(), input)
		if !IsKind(err, KindInvalidArgument) {
			t.Fatalf("input %+v: expected invalid argument, got %v", input, err)
		}
		if store.getCalls != 0 || store.accountLedgerCalls != 0 {
			t.Fatalf("input %+v: unexpected store calls", input)
		}
	}

	missingStore := &fakeStore{accounts: map[uuid.UUID]Account{}}
	_, err := newTestService(t, missingStore).GetAccountLedger(context.Background(), GetAccountLedgerInput{AccountID: accountID.String()})
	if !IsKind(err, KindNotFound) {
		t.Fatalf("missing account: expected not found, got %v", err)
	}
	domainErr, ok := AsError(err)
	if !ok || domainErr.Reason != ReasonNotFound {
		t.Fatalf("missing account: reason = %v, want NOT_FOUND", err)
	}
	if missingStore.accountLedgerCalls != 0 {
		t.Fatalf("missing account: ledger calls = %d, want 0", missingStore.accountLedgerCalls)
	}

	boom := errors.New("boom")
	store := &fakeStore{accounts: validAccount, getErr: boom}
	if _, err := newTestService(t, store).GetAccountLedger(context.Background(), GetAccountLedgerInput{AccountID: accountID.String()}); !errors.Is(err, boom) {
		t.Fatalf("expected get account error, got %v", err)
	}

	store = &fakeStore{accounts: validAccount, accountLedgerErr: boom}
	if _, err := newTestService(t, store).GetAccountLedger(context.Background(), GetAccountLedgerInput{AccountID: accountID.String()}); !errors.Is(err, boom) {
		t.Fatalf("expected account ledger error, got %v", err)
	}
}
