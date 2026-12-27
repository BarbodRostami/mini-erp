//go:build integration

package integration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
	"github.com/BarbodRostami/minierp/services/ledger/api/ledgerapi"
	ledgeractor "github.com/BarbodRostami/minierp/services/ledger/pkg/actor"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/db"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledgerstore"
)

const (
	testDatabaseURLEnv = "LEDGER_TEST_DATABASE_URL"
	testBaseCurrency   = "IRR"
)

type testEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	server *ledgerapi.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	databaseURL := os.Getenv(testDatabaseURLEnv)
	if databaseURL == "" {
		t.Skipf("%s is not set", testDatabaseURLEnv)
	}

	ctx := context.Background()
	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)

	resetLedgerSchema(t, ctx, pool)

	store, err := ledgerstore.New(pool)
	if err != nil {
		t.Fatalf("ledgerstore.New: %v", err)
	}
	service, err := ledger.NewService(store, testBaseCurrency)
	if err != nil {
		t.Fatalf("ledger.NewService: %v", err)
	}
	return &testEnv{
		t:      t,
		pool:   pool,
		server: ledgerapi.New(service),
	}
}

func resetLedgerSchema(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS ledger CASCADE"); err != nil {
		t.Fatalf("drop ledger schema: %v", err)
	}

	migrationsDir := ledgerMigrationsDir(t)
	files, err := filepath.Glob(filepath.Join(migrationsDir, "*.up.sql"))
	if err != nil {
		t.Fatalf("glob ledger migrations: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("no up migrations found in %s", migrationsDir)
	}
	sort.Strings(files)

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire migration connection: %v", err)
	}
	defer conn.Release()

	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read migration %s: %v", filepath.Base(path), err)
		}
		if _, err := conn.Conn().PgConn().Exec(ctx, string(raw)).ReadAll(); err != nil {
			t.Fatalf("apply migration %s: %v", filepath.Base(path), err)
		}
	}
}

func ledgerMigrationsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve caller path for migrations")
	}
	dir := filepath.Join(filepath.Dir(file), "..", "..", "..", "migrations", "ledger")
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("resolve migrations dir: %v", err)
	}
	return abs
}

func withActor(ctx context.Context, actorID string) context.Context {
	return metadata.NewIncomingContext(ctx, metadata.Pairs(ledgeractor.MetadataKey, actorID))
}

func actorContext(actorID string) context.Context {
	return withActor(context.Background(), actorID)
}

func (e *testEnv) createAccount(ctx context.Context, code, name string, typ ledgerv1.AccountType) *ledgerv1.Account {
	e.t.Helper()
	resp, err := e.server.CreateAccount(ctx, &ledgerv1.CreateAccountRequest{
		Code: code,
		Name: name,
		Type: typ,
	})
	if err != nil {
		e.t.Fatalf("CreateAccount(%s): %v", code, err)
	}
	return resp.GetAccount()
}

func (e *testEnv) postJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) *ledgerv1.Journal {
	e.t.Helper()
	resp, err := e.server.PostJournal(ctx, req)
	if err != nil {
		e.t.Fatalf("PostJournal: %v", err)
	}
	return resp.GetJournal()
}

func line(accountID string, side ledgerv1.EntrySide, amount int64, description string) *ledgerv1.PostJournalLineInput {
	return &ledgerv1.PostJournalLineInput{
		AccountId:   accountID,
		Side:        side,
		AmountMinor: amount,
		Description: description,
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
		if info.GetDomain() != "ledger" {
			t.Fatalf("error domain = %q, want ledger", info.GetDomain())
		}
		if info.GetReason() != string(wantReason) {
			t.Fatalf("reason = %q, want %q", info.GetReason(), wantReason)
		}
		return
	}
	t.Fatalf("expected ErrorInfo detail, got %v", st.Details())
}

func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		t.Fatalf("count query %q: %v", query, err)
	}
	return count
}

func TestAccountCreationDuplicateCodeAndDeactivation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	account := env.createAccount(ctx, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	if account.GetId() == "" || account.GetCode() != "1000" || account.GetName() != "Cash" ||
		account.GetType() != ledgerv1.AccountType_ACCOUNT_TYPE_ASSET || !account.GetIsActive() {
		t.Fatalf("unexpected account: %+v", account)
	}
	if countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.accounts WHERE code = $1", "1000") != 1 {
		t.Fatal("expected one persisted account")
	}

	_, err := env.server.CreateAccount(ctx, &ledgerv1.CreateAccountRequest{
		Code: "1000",
		Name: "Duplicate Cash",
		Type: ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
	})
	requireErrorInfo(t, err, codes.AlreadyExists, ledger.ReasonAccountCodeExists)
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.accounts WHERE code = $1", "1000"); got != 1 {
		t.Fatalf("duplicate create persisted extra row: count = %d", got)
	}

	deactivated, err := env.server.DeactivateAccount(ctx, &ledgerv1.DeactivateAccountRequest{Id: account.GetId()})
	if err != nil {
		t.Fatalf("DeactivateAccount: %v", err)
	}
	if deactivated.GetAccount().GetIsActive() {
		t.Fatal("expected account to be inactive after deactivation")
	}

	got, err := env.server.GetAccount(ctx, &ledgerv1.GetAccountRequest{Id: account.GetId()})
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if got.GetAccount().GetIsActive() {
		t.Fatal("expected persisted account to be inactive")
	}
}

func TestPostJournalPersistsAndValidates(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cash := env.createAccount(ctx, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	revenue := env.createAccount(ctx, "4000", "Revenue", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME)
	inactive := env.createAccount(ctx, "2000", "Inactive Account", ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY)
	if _, err := env.server.DeactivateAccount(ctx, &ledgerv1.DeactivateAccountRequest{Id: inactive.GetId()}); err != nil {
		t.Fatalf("DeactivateAccount: %v", err)
	}

	journal := env.postJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-15",
		Description: "owner investment",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 1000, "cash in"),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 1000, "revenue"),
		},
	})
	if journal.GetId() == "" || journal.GetNumber() <= 0 {
		t.Fatalf("unexpected journal identity: %+v", journal)
	}
	if journal.GetTotalDebitMinor() != 1000 || journal.GetTotalCreditMinor() != 1000 ||
		journal.GetPostingDate() != "2026-01-15" || journal.GetCurrency() != testBaseCurrency {
		t.Fatalf("unexpected journal header: %+v", journal)
	}
	if len(journal.GetLines()) != 2 {
		t.Fatalf("journal lines len = %d, want 2", len(journal.GetLines()))
	}
	if journal.GetLines()[0].GetAccountId() != cash.GetId() ||
		journal.GetLines()[0].GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_DEBIT ||
		journal.GetLines()[0].GetAmountMinor() != 1000 || journal.GetLines()[0].GetLineNo() != 1 {
		t.Fatalf("unexpected debit line: %+v", journal.GetLines()[0])
	}
	if journal.GetLines()[1].GetAccountId() != revenue.GetId() ||
		journal.GetLines()[1].GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_CREDIT ||
		journal.GetLines()[1].GetAmountMinor() != 1000 || journal.GetLines()[1].GetLineNo() != 2 {
		t.Fatalf("unexpected credit line: %+v", journal.GetLines()[1])
	}

	read, err := env.server.GetJournal(ctx, &ledgerv1.GetJournalRequest{Id: journal.GetId()})
	if err != nil {
		t.Fatalf("GetJournal: %v", err)
	}
	if read.GetJournal().GetNumber() != journal.GetNumber() || len(read.GetJournal().GetLines()) != 2 {
		t.Fatalf("GetJournal returned unexpected journal: %+v", read.GetJournal())
	}

	_, err = env.server.PostJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-16",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 1000, ""),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 900, ""),
		},
	})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonUnbalancedJournal)

	_, err = env.server.PostJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-16",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(inactive.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 100, ""),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 100, ""),
		},
	})
	requireErrorInfo(t, err, codes.FailedPrecondition, ledger.ReasonAccountInactive)

	_, err = env.server.PostJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-16",
		Currency:    "USD",
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 100, ""),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 100, ""),
		},
	})
	requireErrorInfo(t, err, codes.InvalidArgument, ledger.ReasonInvalidCurrency)

	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journals"); got != 1 {
		t.Fatalf("journals count = %d, want 1", got)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journal_lines"); got != 2 {
		t.Fatalf("journal lines count = %d, want 2", got)
	}
}

func TestConcurrentIdempotentPostJournal(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cash := env.createAccount(ctx, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	revenue := env.createAccount(ctx, "4000", "Revenue", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME)

	const workers = 20
	req := &ledgerv1.PostJournalRequest{
		PostingDate:    "2026-02-01",
		Description:    "concurrent idempotent post",
		Currency:       testBaseCurrency,
		IdempotencyKey: "idem-concurrent-1",
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 500, "debit"),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 500, "credit"),
		},
	}

	type result struct {
		resp *ledgerv1.PostJournalResponse
		err  error
	}
	results := make([]result, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			resp, err := env.server.PostJournal(ctx, req)
			results[idx] = result{resp: resp, err: err}
		}(i)
	}
	close(start)
	wg.Wait()

	var wantID string
	var wantNumber int64
	nonReplay := 0
	for i, res := range results {
		if res.err != nil {
			t.Fatalf("worker %d: PostJournal error: %v", i, res.err)
		}
		journal := res.resp.GetJournal()
		if journal.GetId() == "" || journal.GetNumber() <= 0 {
			t.Fatalf("worker %d: invalid journal: %+v", i, journal)
		}
		if i == 0 {
			wantID = journal.GetId()
			wantNumber = journal.GetNumber()
		}
		if journal.GetId() != wantID || journal.GetNumber() != wantNumber {
			t.Fatalf("worker %d: got id=%s number=%d, want id=%s number=%d",
				i, journal.GetId(), journal.GetNumber(), wantID, wantNumber)
		}
		if !res.resp.GetIdempotentReplay() {
			nonReplay++
		}
	}
	if nonReplay != 1 {
		t.Fatalf("non-replay responses = %d, want exactly 1", nonReplay)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journals"); got != 1 {
		t.Fatalf("journals count = %d, want 1", got)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journal_lines"); got != 2 {
		t.Fatalf("journal lines count = %d, want 2", got)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.audit_logs WHERE action = $1", "journal.post"); got != 1 {
		t.Fatalf("journal.post audit count = %d, want 1", got)
	}
}

func TestConcurrentJournalNumbering(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cash := env.createAccount(ctx, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	revenue := env.createAccount(ctx, "4000", "Revenue", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME)

	const workers = 20
	type result struct {
		id     string
		number int64
		err    error
	}
	results := make([]result, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			resp, err := env.server.PostJournal(ctx, &ledgerv1.PostJournalRequest{
				PostingDate: "2026-02-10",
				Description: fmt.Sprintf("concurrent journal %d", idx),
				Currency:    testBaseCurrency,
				Lines: []*ledgerv1.PostJournalLineInput{
					line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, int64(100+idx), ""),
					line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, int64(100+idx), ""),
				},
			})
			if err != nil {
				results[idx] = result{err: err}
				return
			}
			results[idx] = result{id: resp.GetJournal().GetId(), number: resp.GetJournal().GetNumber()}
		}(i)
	}
	close(start)
	wg.Wait()

	ids := make(map[string]struct{}, workers)
	numbers := make(map[int64]struct{}, workers)
	for i, res := range results {
		if res.err != nil {
			t.Fatalf("worker %d: PostJournal error: %v", i, res.err)
		}
		if res.id == "" || res.number <= 0 {
			t.Fatalf("worker %d: invalid journal id=%q number=%d", i, res.id, res.number)
		}
		ids[res.id] = struct{}{}
		numbers[res.number] = struct{}{}
	}
	if len(ids) != workers {
		t.Fatalf("unique ids = %d, want %d", len(ids), workers)
	}
	if len(numbers) != workers {
		t.Fatalf("unique journal numbers = %d, want %d", len(numbers), workers)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journals"); got != workers {
		t.Fatalf("journals count = %d, want %d", got, workers)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journal_lines"); got != workers*2 {
		t.Fatalf("journal lines count = %d, want %d", got, workers*2)
	}
}

func TestLockedPeriodRejectsPostingAndOtherPeriodSucceeds(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cash := env.createAccount(ctx, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	revenue := env.createAccount(ctx, "4000", "Revenue", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME)

	locked, err := env.server.LockPeriod(ctx, &ledgerv1.LockPeriodRequest{Period: "2026-03"})
	if err != nil {
		t.Fatalf("LockPeriod: %v", err)
	}
	if locked.GetLock().GetPeriod() != "2026-03" || locked.GetLock().GetLockedAt() == nil {
		t.Fatalf("unexpected period lock: %+v", locked.GetLock())
	}
	if _, err := env.server.LockPeriod(ctx, &ledgerv1.LockPeriodRequest{Period: "2026-03"}); err != nil {
		t.Fatalf("idempotent LockPeriod: %v", err)
	}

	_, err = env.server.PostJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-03-15",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 250, ""),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 250, ""),
		},
	})
	requireErrorInfo(t, err, codes.FailedPrecondition, ledger.ReasonPeriodLocked)
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journals"); got != 0 {
		t.Fatalf("journals count after locked post = %d, want 0", got)
	}

	other := env.postJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-04-15",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 250, ""),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 250, ""),
		},
	})
	if other.GetNumber() <= 0 {
		t.Fatalf("expected posted journal in unlocked period: %+v", other)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journals"); got != 1 {
		t.Fatalf("journals count after unlocked post = %d, want 1", got)
	}
	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.audit_logs WHERE action = $1", "period.lock"); got != 1 {
		t.Fatalf("period.lock audit count = %d, want 1", got)
	}

	locks, err := env.server.ListPeriodLocks(ctx, &ledgerv1.ListPeriodLocksRequest{})
	if err != nil {
		t.Fatalf("ListPeriodLocks: %v", err)
	}
	if len(locks.GetLocks()) != 1 || locks.GetLocks()[0].GetPeriod() != "2026-03" {
		t.Fatalf("unexpected period locks: %+v", locks.GetLocks())
	}
}

func TestReversalReversesSidesAndNeutralizesTrialBalance(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cash := env.createAccount(ctx, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	revenue := env.createAccount(ctx, "4000", "Revenue", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME)

	original := env.postJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-10",
		Description: "sale",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 1000, "cash received"),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 1000, "sales revenue"),
		},
	})

	reversed, err := env.server.ReverseJournal(ctx, &ledgerv1.ReverseJournalRequest{
		JournalId:   original.GetId(),
		PostingDate: "2026-01-12",
	})
	if err != nil {
		t.Fatalf("ReverseJournal: %v", err)
	}
	reversal := reversed.GetJournal()
	if reversal.GetId() == "" || reversal.GetId() == original.GetId() {
		t.Fatalf("unexpected reversal id: %+v", reversal)
	}
	if reversal.GetNumber() <= 0 || reversal.GetNumber() == original.GetNumber() {
		t.Fatalf("reversal number = %d, original = %d; want new number", reversal.GetNumber(), original.GetNumber())
	}
	if reversal.GetReversalOfId() != original.GetId() {
		t.Fatalf("reversal_of_id = %q, want %q", reversal.GetReversalOfId(), original.GetId())
	}
	if reversal.GetDescription() != fmt.Sprintf("Reversal of journal #%d", original.GetNumber()) {
		t.Fatalf("unexpected reversal description: %q", reversal.GetDescription())
	}
	if len(reversal.GetLines()) != len(original.GetLines()) {
		t.Fatalf("reversal lines len = %d, want %d", len(reversal.GetLines()), len(original.GetLines()))
	}
	for i, originalLine := range original.GetLines() {
		revLine := reversal.GetLines()[i]
		if revLine.GetAccountId() != originalLine.GetAccountId() ||
			revLine.GetAmountMinor() != originalLine.GetAmountMinor() ||
			revLine.GetLineNo() != originalLine.GetLineNo() {
			t.Fatalf("reversal line %d mismatch: got %+v, original %+v", i, revLine, originalLine)
		}
		wantSide := ledgerv1.EntrySide_ENTRY_SIDE_CREDIT
		if originalLine.GetSide() == ledgerv1.EntrySide_ENTRY_SIDE_CREDIT {
			wantSide = ledgerv1.EntrySide_ENTRY_SIDE_DEBIT
		}
		if revLine.GetSide() != wantSide {
			t.Fatalf("reversal line %d side = %v, want %v", i, revLine.GetSide(), wantSide)
		}
	}
	read, err := env.server.GetJournal(ctx, &ledgerv1.GetJournalRequest{Id: reversal.GetId()})
	if err != nil {
		t.Fatalf("GetJournal(reversal): %v", err)
	}
	if read.GetJournal().GetReversalOfId() != original.GetId() || len(read.GetJournal().GetLines()) != len(reversal.GetLines()) {
		t.Fatalf("persisted reversal mismatch: %+v", read.GetJournal())
	}

	_, err = env.server.ReverseJournal(ctx, &ledgerv1.ReverseJournalRequest{
		JournalId:   original.GetId(),
		PostingDate: "2026-01-13",
	})
	requireErrorInfo(t, err, codes.FailedPrecondition, ledger.ReasonJournalAlreadyReversed)

	_, err = env.server.ReverseJournal(ctx, &ledgerv1.ReverseJournalRequest{
		JournalId:   reversal.GetId(),
		PostingDate: "2026-01-13",
	})
	requireErrorInfo(t, err, codes.FailedPrecondition, ledger.ReasonCannotReverseReversal)

	if got := countRows(t, ctx, env.pool, "SELECT count(*) FROM ledger.journals"); got != 2 {
		t.Fatalf("journals count = %d, want 2", got)
	}

	trialBalance, err := env.server.GetTrialBalance(ctx, &ledgerv1.GetTrialBalanceRequest{})
	if err != nil {
		t.Fatalf("GetTrialBalance: %v", err)
	}
	if len(trialBalance.GetRows()) != 2 {
		t.Fatalf("trial balance rows len = %d, want 2", len(trialBalance.GetRows()))
	}
	if trialBalance.GetTotalDebitMinor() != trialBalance.GetTotalCreditMinor() {
		t.Fatalf("trial balance out of balance: debit=%d credit=%d",
			trialBalance.GetTotalDebitMinor(), trialBalance.GetTotalCreditMinor())
	}
	for _, row := range trialBalance.GetRows() {
		if row.GetBalanceMinor() != 0 {
			t.Fatalf("expected neutral balance for account %s, got %d", row.GetAccountCode(), row.GetBalanceMinor())
		}
		if row.GetDebitMinor() != row.GetCreditMinor() {
			t.Fatalf("expected equal debit/credit for account %s: %+v", row.GetAccountCode(), row)
		}
	}
}

func TestTrialBalanceAndAccountLedgerWithSampleData(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cash := env.createAccount(ctx, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	revenue := env.createAccount(ctx, "4000", "Revenue", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME)
	expense := env.createAccount(ctx, "5000", "Expense", ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE)
	env.createAccount(ctx, "9999", "Unused", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)

	j1 := env.postJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-10",
		Description: "first sale",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 1000, "cash received"),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 1000, "sale"),
		},
	})
	j2 := env.postJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-20",
		Description: "second sale",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 300, "cash received"),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 300, "sale"),
		},
	})
	j3 := env.postJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate: "2026-02-05",
		Description: "expense payment",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(expense.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 200, "expense"),
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 200, "cash paid"),
		},
	})

	asOfJanuary, err := env.server.GetTrialBalance(ctx, &ledgerv1.GetTrialBalanceRequest{AsOfDate: "2026-01-31"})
	if err != nil {
		t.Fatalf("GetTrialBalance(2026-01-31): %v", err)
	}
	if len(asOfJanuary.GetRows()) != 2 {
		t.Fatalf("trial balance as of Jan rows len = %d, want 2", len(asOfJanuary.GetRows()))
	}
	assertTrialBalanceRow(t, asOfJanuary.GetRows()[0], cash.GetId(), "1000", 1300, 0, 1300)
	assertTrialBalanceRow(t, asOfJanuary.GetRows()[1], revenue.GetId(), "4000", 0, 1300, -1300)
	if asOfJanuary.GetTotalDebitMinor() != 1300 || asOfJanuary.GetTotalCreditMinor() != 1300 ||
		asOfJanuary.GetCurrency() != testBaseCurrency {
		t.Fatalf("unexpected trial balance summary: %+v", asOfJanuary)
	}

	allDates, err := env.server.GetTrialBalance(ctx, &ledgerv1.GetTrialBalanceRequest{})
	if err != nil {
		t.Fatalf("GetTrialBalance(all): %v", err)
	}
	if len(allDates.GetRows()) != 3 {
		t.Fatalf("trial balance all rows len = %d, want 3", len(allDates.GetRows()))
	}
	assertTrialBalanceRow(t, allDates.GetRows()[0], cash.GetId(), "1000", 1300, 200, 1100)
	assertTrialBalanceRow(t, allDates.GetRows()[1], revenue.GetId(), "4000", 0, 1300, -1300)
	assertTrialBalanceRow(t, allDates.GetRows()[2], expense.GetId(), "5000", 200, 0, 200)
	if allDates.GetTotalDebitMinor() != 1500 || allDates.GetTotalCreditMinor() != 1500 ||
		allDates.GetCurrency() != testBaseCurrency {
		t.Fatalf("unexpected all-dates trial balance summary: %+v", allDates)
	}

	ledgerRange, err := env.server.GetAccountLedger(ctx, &ledgerv1.GetAccountLedgerRequest{
		AccountId: cash.GetId(),
		FromDate:  "2026-01-15",
		ToDate:    "2026-02-28",
	})
	if err != nil {
		t.Fatalf("GetAccountLedger(cash range): %v", err)
	}
	if ledgerRange.GetOpeningBalanceMinor() != 1000 || ledgerRange.GetClosingBalanceMinor() != 1100 ||
		ledgerRange.GetCurrency() != testBaseCurrency {
		t.Fatalf("unexpected ledger balances: %+v", ledgerRange)
	}
	if len(ledgerRange.GetEntries()) != 2 {
		t.Fatalf("ledger entries len = %d, want 2", len(ledgerRange.GetEntries()))
	}
	assertLedgerEntry(t, ledgerRange.GetEntries()[0], j2.GetId(), j2.GetNumber(), "2026-01-20",
		"second sale", "cash received", ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 300, 1300)
	assertLedgerEntry(t, ledgerRange.GetEntries()[1], j3.GetId(), j3.GetNumber(), "2026-02-05",
		"expense payment", "cash paid", ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 200, 1100)

	ledgerThroughJanuary, err := env.server.GetAccountLedger(ctx, &ledgerv1.GetAccountLedgerRequest{
		AccountId: cash.GetId(),
		ToDate:    "2026-01-31",
	})
	if err != nil {
		t.Fatalf("GetAccountLedger(cash through Jan): %v", err)
	}
	if ledgerThroughJanuary.GetOpeningBalanceMinor() != 0 || ledgerThroughJanuary.GetClosingBalanceMinor() != 1300 {
		t.Fatalf("unexpected opening/closing without from_date: %+v", ledgerThroughJanuary)
	}
	if len(ledgerThroughJanuary.GetEntries()) != 2 {
		t.Fatalf("ledger entries through Jan len = %d, want 2", len(ledgerThroughJanuary.GetEntries()))
	}
	assertLedgerEntry(t, ledgerThroughJanuary.GetEntries()[0], j1.GetId(), j1.GetNumber(), "2026-01-10",
		"first sale", "cash received", ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 1000, 1000)
	assertLedgerEntry(t, ledgerThroughJanuary.GetEntries()[1], j2.GetId(), j2.GetNumber(), "2026-01-20",
		"second sale", "cash received", ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 300, 1300)

	if _, err := env.server.DeactivateAccount(ctx, &ledgerv1.DeactivateAccountRequest{Id: expense.GetId()}); err != nil {
		t.Fatalf("DeactivateAccount(expense): %v", err)
	}
	inactiveLedger, err := env.server.GetAccountLedger(ctx, &ledgerv1.GetAccountLedgerRequest{AccountId: expense.GetId()})
	if err != nil {
		t.Fatalf("GetAccountLedger(inactive): %v", err)
	}
	if len(inactiveLedger.GetEntries()) != 1 || inactiveLedger.GetClosingBalanceMinor() != 200 {
		t.Fatalf("unexpected inactive account ledger: %+v", inactiveLedger)
	}
}

func assertTrialBalanceRow(
	t *testing.T,
	row *ledgerv1.TrialBalanceRow,
	wantID, wantCode string,
	wantDebit, wantCredit, wantBalance int64,
) {
	t.Helper()
	if row.GetAccountId() != wantID || row.GetAccountCode() != wantCode ||
		row.GetDebitMinor() != wantDebit || row.GetCreditMinor() != wantCredit ||
		row.GetBalanceMinor() != wantBalance {
		t.Fatalf("unexpected trial balance row: got %+v, want id=%s code=%s debit=%d credit=%d balance=%d",
			row, wantID, wantCode, wantDebit, wantCredit, wantBalance)
	}
}

func assertLedgerEntry(
	t *testing.T,
	entry *ledgerv1.AccountLedgerEntry,
	wantJournalID string,
	wantJournalNumber int64,
	wantDate, wantJournalDescription, wantLineDescription string,
	wantSide ledgerv1.EntrySide,
	wantAmount, wantRunning int64,
) {
	t.Helper()
	if entry.GetJournalId() != wantJournalID || entry.GetJournalNumber() != wantJournalNumber ||
		entry.GetPostingDate() != wantDate || entry.GetJournalDescription() != wantJournalDescription ||
		entry.GetLineDescription() != wantLineDescription || entry.GetSide() != wantSide ||
		entry.GetAmountMinor() != wantAmount || entry.GetRunningBalanceMinor() != wantRunning {
		t.Fatalf("unexpected ledger entry: %+v, want journal=%s#%d date=%s journalDesc=%q lineDesc=%q side=%v amount=%d running=%d",
			entry, wantJournalID, wantJournalNumber, wantDate, wantJournalDescription, wantLineDescription,
			wantSide, wantAmount, wantRunning)
	}
}

func TestAuditLogRecordsActorForMutations(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cash := env.createAccount(actorContext("alice"), "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET)
	revenue := env.createAccount(ctx, "4000", "Revenue", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME)

	journal := env.postJournal(actorContext("bob"), &ledgerv1.PostJournalRequest{
		PostingDate: "2026-01-10",
		Description: "audit sale",
		Currency:    testBaseCurrency,
		Lines: []*ledgerv1.PostJournalLineInput{
			line(cash.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, 1000, ""),
			line(revenue.GetId(), ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, 1000, ""),
		},
	})

	reversed, err := env.server.ReverseJournal(ctx, &ledgerv1.ReverseJournalRequest{
		JournalId:   journal.GetId(),
		PostingDate: "2026-01-11",
	})
	if err != nil {
		t.Fatalf("ReverseJournal: %v", err)
	}

	if _, err := env.server.DeactivateAccount(actorContext("carol"), &ledgerv1.DeactivateAccountRequest{
		Id: revenue.GetId(),
	}); err != nil {
		t.Fatalf("DeactivateAccount: %v", err)
	}
	if _, err := env.server.LockPeriod(actorContext("dave"), &ledgerv1.LockPeriodRequest{Period: "2026-06"}); err != nil {
		t.Fatalf("LockPeriod: %v", err)
	}

	rows, err := env.pool.Query(ctx,
		"SELECT actor_id, action, entity_type, entity_id FROM ledger.audit_logs ORDER BY id ASC")
	if err != nil {
		t.Fatalf("query audit logs: %v", err)
	}
	defer rows.Close()

	type auditKey struct {
		action     string
		entityType string
		entityID   string
	}
	got := make(map[auditKey]string)
	count := 0
	for rows.Next() {
		var actorID, action, entityType, entityID string
		if err := rows.Scan(&actorID, &action, &entityType, &entityID); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		got[auditKey{action: action, entityType: entityType, entityID: entityID}] = actorID
		count++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate audit rows: %v", err)
	}

	want := map[auditKey]string{
		{action: "account.create", entityType: "account", entityID: cash.GetId()}:                   "alice",
		{action: "account.create", entityType: "account", entityID: revenue.GetId()}:                "system",
		{action: "journal.post", entityType: "journal", entityID: journal.GetId()}:                  "bob",
		{action: "journal.reverse", entityType: "journal", entityID: reversed.GetJournal().GetId()}: "system",
		{action: "account.deactivate", entityType: "account", entityID: revenue.GetId()}:            "carol",
		{action: "period.lock", entityType: "period_lock", entityID: "2026-06"}:                     "dave",
	}
	if count != len(want) {
		t.Fatalf("audit row count = %d, want %d (got=%v)", count, len(want), got)
	}
	for key, wantActor := range want {
		gotActor, ok := got[key]
		if !ok {
			t.Fatalf("missing audit row for %+v", key)
		}
		if gotActor != wantActor {
			t.Fatalf("audit actor for %+v = %q, want %q", key, gotActor, wantActor)
		}
	}
}

func TestAuditEntityAndTimestampSanity(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	account := env.createAccount(ctx, "7000", "Audit Timestamp", ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY)
	if _, err := uuid.Parse(account.GetId()); err != nil {
		t.Fatalf("invalid persisted account id: %v", err)
	}
	var createdAt time.Time
	if err := env.pool.QueryRow(ctx,
		"SELECT created_at FROM ledger.audit_logs WHERE entity_id = $1 AND action = $2",
		account.GetId(), "account.create",
	).Scan(&createdAt); err != nil {
		t.Fatalf("query audit created_at: %v", err)
	}
	if createdAt.IsZero() {
		t.Fatal("expected non-zero audit created_at")
	}
}
