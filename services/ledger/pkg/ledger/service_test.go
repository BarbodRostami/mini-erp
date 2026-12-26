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
