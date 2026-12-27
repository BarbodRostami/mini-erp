package ledgerclient

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

const testCallTimeout = 2 * time.Second

type fakeLedgerServer struct {
	ledgerv1.UnimplementedLedgerServiceServer
}

func requireDeadline(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		return status.Error(codes.FailedPrecondition, "missing deadline")
	}
	remaining := time.Until(deadline)
	if remaining <= 0 || remaining > testCallTimeout+time.Second {
		return status.Errorf(codes.FailedPrecondition, "unexpected deadline remaining %s", remaining)
	}
	return nil
}

func (s *fakeLedgerServer) CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	return &ledgerv1.CreateAccountResponse{Account: &ledgerv1.Account{
		Id:       "acc-1",
		Code:     req.GetCode(),
		Name:     req.GetName(),
		Type:     req.GetType(),
		IsActive: true,
	}}, nil
}

func (s *fakeLedgerServer) GetAccount(ctx context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	return &ledgerv1.GetAccountResponse{Account: &ledgerv1.Account{
		Id:       req.GetId(),
		Code:     "1000",
		Name:     "Cash",
		Type:     ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
		IsActive: true,
	}}, nil
}

func (s *fakeLedgerServer) ListAccounts(ctx context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	if req.GetLimit() != 10 || req.GetOffset() != 5 || !req.GetIncludeInactive() {
		return nil, status.Error(codes.InvalidArgument, "unexpected list accounts request")
	}
	return &ledgerv1.ListAccountsResponse{Accounts: []*ledgerv1.Account{{
		Id:       "acc-1",
		Code:     "1000",
		Name:     "Cash",
		Type:     ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
		IsActive: true,
	}}}, nil
}

func (s *fakeLedgerServer) DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	return &ledgerv1.DeactivateAccountResponse{Account: &ledgerv1.Account{
		Id:       req.GetId(),
		Code:     "1000",
		Name:     "Cash",
		Type:     ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
		IsActive: false,
	}}, nil
}

func (s *fakeLedgerServer) PostJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) (*ledgerv1.PostJournalResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	lines := make([]*ledgerv1.JournalLine, 0, len(req.GetLines()))
	for i, line := range req.GetLines() {
		lines = append(lines, &ledgerv1.JournalLine{
			Id:          "line-" + string(rune('1'+i)),
			AccountId:   line.GetAccountId(),
			Side:        line.GetSide(),
			AmountMinor: line.GetAmountMinor(),
			Description: line.GetDescription(),
			LineNo:      int32(i + 1),
		})
	}
	return &ledgerv1.PostJournalResponse{Journal: &ledgerv1.Journal{
		Id:               "journal-1",
		Number:           7,
		PostingDate:      req.GetPostingDate(),
		Description:      req.GetDescription(),
		Currency:         req.GetCurrency(),
		TotalDebitMinor:  100,
		TotalCreditMinor: 100,
		IdempotencyKey:   req.GetIdempotencyKey(),
		Lines:            lines,
	}}, nil
}

func (s *fakeLedgerServer) ReverseJournal(ctx context.Context, req *ledgerv1.ReverseJournalRequest) (*ledgerv1.ReverseJournalResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	return &ledgerv1.ReverseJournalResponse{Journal: &ledgerv1.Journal{
		Id:             "journal-2",
		Number:         8,
		PostingDate:    req.GetPostingDate(),
		Description:    req.GetDescription(),
		Currency:       "IRR",
		IdempotencyKey: req.GetIdempotencyKey(),
		ReversalOfId:   req.GetJournalId(),
	}}, nil
}

func (s *fakeLedgerServer) GetJournal(ctx context.Context, req *ledgerv1.GetJournalRequest) (*ledgerv1.GetJournalResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	return &ledgerv1.GetJournalResponse{Journal: &ledgerv1.Journal{
		Id:       req.GetId(),
		Number:   7,
		Currency: "IRR",
	}}, nil
}

func (s *fakeLedgerServer) ListJournals(ctx context.Context, req *ledgerv1.ListJournalsRequest) (*ledgerv1.ListJournalsResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	if req.GetLimit() != 20 || req.GetOffset() != 1 || req.GetFromDate() != "2026-03-01" || req.GetToDate() != "2026-03-31" {
		return nil, status.Error(codes.InvalidArgument, "unexpected list journals request")
	}
	return &ledgerv1.ListJournalsResponse{Journals: []*ledgerv1.Journal{{
		Id:       "journal-1",
		Number:   7,
		Currency: "IRR",
	}}}, nil
}

func (s *fakeLedgerServer) LockPeriod(ctx context.Context, req *ledgerv1.LockPeriodRequest) (*ledgerv1.LockPeriodResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	return &ledgerv1.LockPeriodResponse{Lock: &ledgerv1.PeriodLock{
		Period:   req.GetPeriod(),
		LockedAt: timestamppb.New(time.Unix(1700000000, 0).UTC()),
	}}, nil
}

func (s *fakeLedgerServer) ListPeriodLocks(ctx context.Context, _ *ledgerv1.ListPeriodLocksRequest) (*ledgerv1.ListPeriodLocksResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	return &ledgerv1.ListPeriodLocksResponse{Locks: []*ledgerv1.PeriodLock{{
		Period:   "2026-03",
		LockedAt: timestamppb.New(time.Unix(1700000000, 0).UTC()),
	}}}, nil
}

func (s *fakeLedgerServer) GetTrialBalance(ctx context.Context, req *ledgerv1.GetTrialBalanceRequest) (*ledgerv1.GetTrialBalanceResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	if req.GetAsOfDate() != "2026-03-31" {
		return nil, status.Error(codes.InvalidArgument, "unexpected as_of_date")
	}
	return &ledgerv1.GetTrialBalanceResponse{
		Rows: []*ledgerv1.TrialBalanceRow{{
			AccountId:    "acc-1",
			AccountCode:  "1000",
			AccountName:  "Cash",
			AccountType:  ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
			DebitMinor:   100,
			CreditMinor:  40,
			BalanceMinor: 60,
		}},
		TotalDebitMinor:  100,
		TotalCreditMinor: 40,
		Currency:         "IRR",
	}, nil
}

func (s *fakeLedgerServer) GetAccountLedger(ctx context.Context, req *ledgerv1.GetAccountLedgerRequest) (*ledgerv1.GetAccountLedgerResponse, error) {
	if err := requireDeadline(ctx); err != nil {
		return nil, err
	}
	if req.GetAccountId() != "acc-1" || req.GetFromDate() != "2026-03-01" || req.GetToDate() != "2026-03-31" {
		return nil, status.Error(codes.InvalidArgument, "unexpected account ledger request")
	}
	return &ledgerv1.GetAccountLedgerResponse{
		Entries: []*ledgerv1.AccountLedgerEntry{{
			JournalId:           "journal-1",
			JournalNumber:       7,
			PostingDate:         "2026-03-05",
			JournalDescription:  "opening",
			LineDescription:     "cash",
			Side:                ledgerv1.EntrySide_ENTRY_SIDE_DEBIT,
			AmountMinor:         100,
			RunningBalanceMinor: 100,
		}},
		OpeningBalanceMinor: 0,
		ClosingBalanceMinor: 100,
		Currency:            "IRR",
	}, nil
}

type slowLedgerServer struct {
	ledgerv1.UnimplementedLedgerServiceServer
}

func (s *slowLedgerServer) GetAccount(ctx context.Context, _ *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	<-ctx.Done()
	return nil, status.FromContextError(ctx.Err()).Err()
}

func startFakeLedger(t *testing.T, srv ledgerv1.LedgerServiceServer) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	grpcServer := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(grpcServer, srv)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	t.Cleanup(grpcServer.Stop)
	return lis.Addr().String()
}

func TestNewDefaultsAndClose(t *testing.T) {
	client, err := New("", 0, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if client.timeout != DefaultTimeout || DefaultTimeout != 5*time.Second {
		t.Fatalf("expected default timeout %v, got %v", DefaultTimeout, client.timeout)
	}
	if got := client.conn.CanonicalTarget(); got != "dns:///"+DefaultAddr && got != DefaultAddr {
		t.Fatalf("expected default target %q, got %q", DefaultAddr, got)
	} else if DefaultAddr != "localhost:18081" {
		t.Fatalf("expected default ledger addr localhost:18081, got %q", DefaultAddr)
	}

	negative, err := New("  ", -time.Second, nil)
	if err != nil {
		t.Fatalf("New() with negative timeout error = %v", err)
	}
	if negative.timeout != DefaultTimeout {
		t.Fatalf("expected non-positive timeout to fall back to %v, got %v", DefaultTimeout, negative.timeout)
	}
	if err := negative.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, err := client.ListPeriodLocks(context.Background(), &ledgerv1.ListPeriodLocksRequest{}); err == nil {
		t.Fatal("expected RPC after Close to fail")
	}
}

func TestClientMethods(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	addr := startFakeLedger(t, &fakeLedgerServer{})

	client, err := New(addr, testCallTimeout, logger)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	ctx := context.Background()
	const sensitive = "secret-request-payload-value"

	createResp, err := client.CreateAccount(ctx, &ledgerv1.CreateAccountRequest{
		Code: "1000",
		Name: sensitive,
		Type: ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}
	if acc := createResp.GetAccount(); acc.GetId() != "acc-1" || acc.GetCode() != "1000" ||
		acc.GetName() != sensitive || acc.GetType() != ledgerv1.AccountType_ACCOUNT_TYPE_ASSET || !acc.GetIsActive() {
		t.Fatalf("unexpected CreateAccount response: %+v", acc)
	}

	getResp, err := client.GetAccount(ctx, &ledgerv1.GetAccountRequest{Id: "acc-1"})
	if err != nil {
		t.Fatalf("GetAccount() error = %v", err)
	}
	if getResp.GetAccount().GetId() != "acc-1" || getResp.GetAccount().GetCode() != "1000" {
		t.Fatalf("unexpected GetAccount response: %+v", getResp.GetAccount())
	}

	listResp, err := client.ListAccounts(ctx, &ledgerv1.ListAccountsRequest{
		Limit:           10,
		Offset:          5,
		IncludeInactive: true,
	})
	if err != nil {
		t.Fatalf("ListAccounts() error = %v", err)
	}
	if len(listResp.GetAccounts()) != 1 || listResp.GetAccounts()[0].GetId() != "acc-1" {
		t.Fatalf("unexpected ListAccounts response: %+v", listResp.GetAccounts())
	}

	deactivateResp, err := client.DeactivateAccount(ctx, &ledgerv1.DeactivateAccountRequest{Id: "acc-1"})
	if err != nil {
		t.Fatalf("DeactivateAccount() error = %v", err)
	}
	if deactivateResp.GetAccount().GetId() != "acc-1" || deactivateResp.GetAccount().GetIsActive() {
		t.Fatalf("unexpected DeactivateAccount response: %+v", deactivateResp.GetAccount())
	}

	postResp, err := client.PostJournal(ctx, &ledgerv1.PostJournalRequest{
		PostingDate:    "2026-03-05",
		Description:    sensitive,
		Currency:       "IRR",
		IdempotencyKey: "idem-1",
		Lines: []*ledgerv1.PostJournalLineInput{
			{AccountId: "acc-1", Side: ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, AmountMinor: 100, Description: "debit"},
			{AccountId: "acc-2", Side: ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, AmountMinor: 100, Description: "credit"},
		},
	})
	if err != nil {
		t.Fatalf("PostJournal() error = %v", err)
	}
	if journal := postResp.GetJournal(); journal.GetId() != "journal-1" || journal.GetNumber() != 7 ||
		journal.GetDescription() != sensitive || journal.GetCurrency() != "IRR" ||
		journal.GetIdempotencyKey() != "idem-1" || len(journal.GetLines()) != 2 ||
		journal.GetLines()[1].GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_CREDIT || postResp.GetIdempotentReplay() {
		t.Fatalf("unexpected PostJournal response: %+v", postResp)
	}

	reverseResp, err := client.ReverseJournal(ctx, &ledgerv1.ReverseJournalRequest{
		JournalId:      "journal-1",
		PostingDate:    "2026-03-06",
		Description:    "reversal",
		IdempotencyKey: "idem-2",
	})
	if err != nil {
		t.Fatalf("ReverseJournal() error = %v", err)
	}
	if journal := reverseResp.GetJournal(); journal.GetId() != "journal-2" || journal.GetNumber() != 8 ||
		journal.GetReversalOfId() != "journal-1" || journal.GetPostingDate() != "2026-03-06" ||
		journal.GetIdempotencyKey() != "idem-2" || reverseResp.GetIdempotentReplay() {
		t.Fatalf("unexpected ReverseJournal response: %+v", reverseResp)
	}

	getJournalResp, err := client.GetJournal(ctx, &ledgerv1.GetJournalRequest{Id: "journal-1"})
	if err != nil {
		t.Fatalf("GetJournal() error = %v", err)
	}
	if getJournalResp.GetJournal().GetId() != "journal-1" || getJournalResp.GetJournal().GetNumber() != 7 {
		t.Fatalf("unexpected GetJournal response: %+v", getJournalResp.GetJournal())
	}

	listJournalsResp, err := client.ListJournals(ctx, &ledgerv1.ListJournalsRequest{
		Limit:    20,
		Offset:   1,
		FromDate: "2026-03-01",
		ToDate:   "2026-03-31",
	})
	if err != nil {
		t.Fatalf("ListJournals() error = %v", err)
	}
	if len(listJournalsResp.GetJournals()) != 1 || listJournalsResp.GetJournals()[0].GetId() != "journal-1" {
		t.Fatalf("unexpected ListJournals response: %+v", listJournalsResp.GetJournals())
	}

	lockResp, err := client.LockPeriod(ctx, &ledgerv1.LockPeriodRequest{Period: "2026-03"})
	if err != nil {
		t.Fatalf("LockPeriod() error = %v", err)
	}
	if lock := lockResp.GetLock(); lock.GetPeriod() != "2026-03" || lock.GetLockedAt() == nil {
		t.Fatalf("unexpected LockPeriod response: %+v", lock)
	}

	locksResp, err := client.ListPeriodLocks(ctx, &ledgerv1.ListPeriodLocksRequest{})
	if err != nil {
		t.Fatalf("ListPeriodLocks() error = %v", err)
	}
	if len(locksResp.GetLocks()) != 1 || locksResp.GetLocks()[0].GetPeriod() != "2026-03" {
		t.Fatalf("unexpected ListPeriodLocks response: %+v", locksResp.GetLocks())
	}

	trialResp, err := client.GetTrialBalance(ctx, &ledgerv1.GetTrialBalanceRequest{AsOfDate: "2026-03-31"})
	if err != nil {
		t.Fatalf("GetTrialBalance() error = %v", err)
	}
	if trialResp.GetCurrency() != "IRR" || trialResp.GetTotalDebitMinor() != 100 || trialResp.GetTotalCreditMinor() != 40 ||
		len(trialResp.GetRows()) != 1 || trialResp.GetRows()[0].GetAccountCode() != "1000" ||
		trialResp.GetRows()[0].GetBalanceMinor() != 60 {
		t.Fatalf("unexpected GetTrialBalance response: %+v", trialResp)
	}

	ledgerResp, err := client.GetAccountLedger(ctx, &ledgerv1.GetAccountLedgerRequest{
		AccountId: "acc-1",
		FromDate:  "2026-03-01",
		ToDate:    "2026-03-31",
	})
	if err != nil {
		t.Fatalf("GetAccountLedger() error = %v", err)
	}
	if ledgerResp.GetCurrency() != "IRR" || ledgerResp.GetClosingBalanceMinor() != 100 ||
		len(ledgerResp.GetEntries()) != 1 || ledgerResp.GetEntries()[0].GetJournalId() != "journal-1" ||
		ledgerResp.GetEntries()[0].GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_DEBIT {
		t.Fatalf("unexpected GetAccountLedger response: %+v", ledgerResp)
	}

	logs := logBuf.String()
	if !strings.Contains(logs, "ledger gRPC client initialized") {
		t.Fatalf("expected initialization log, got %s", logs)
	}
	for _, leaked := range []string{sensitive, "idem-1", "idem-2", "reversal"} {
		if strings.Contains(logs, leaked) {
			t.Fatalf("logs leaked request data %q: %s", leaked, logs)
		}
	}
}

func TestClientTimeout(t *testing.T) {
	addr := startFakeLedger(t, &slowLedgerServer{})
	client, err := New(addr, 50*time.Millisecond, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	start := time.Now()
	_, err = client.GetAccount(context.Background(), &ledgerv1.GetAccountRequest{Id: "acc-1"})
	elapsed := time.Since(start)
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("GetAccount() error code = %v, want %v (err=%v)", status.Code(err), codes.DeadlineExceeded, err)
	}
	if elapsed > time.Second {
		t.Fatalf("GetAccount() took %v, expected timeout near 50ms", elapsed)
	}
}
