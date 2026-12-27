// Package ledgerapi پیاده‌سازی gRPC سرویس LedgerService را ارائه می‌کند.
package ledgerapi

import (
	"context"
	"errors"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/actor"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
)

// errorDomain مقدار Domain در errdetails.ErrorInfo است.
const errorDomain = "ledger"

// Server پیاده‌سازی gRPC سرویس LedgerService است. متدهای خارج از دامنه فعلی
// از UnimplementedLedgerServiceServer به ارث می‌رسند.
type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	service ledger.Service
}

// New یک Server روی سرویس دامنه داده‌شده می‌سازد.
func New(service ledger.Service) *Server {
	return &Server{service: service}
}

// CreateAccount حساب جدید می‌سازد.
func (s *Server) CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error) {
	account, err := s.service.CreateAccount(ctx, ledger.CreateAccountInput{
		Code: req.GetCode(),
		Name: req.GetName(),
		Type: accountTypeFromProto(req.GetType()),
	}, actor.FromContext(ctx))
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.CreateAccountResponse{Account: accountToProto(account)}, nil
}

// GetAccount حساب را با شناسه برمی‌گرداند.
func (s *Server) GetAccount(ctx context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	account, err := s.service.GetAccount(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.GetAccountResponse{Account: accountToProto(account)}, nil
}

// ListAccounts فهرست حساب‌ها را با صفحه‌بندی برمی‌گرداند.
func (s *Server) ListAccounts(ctx context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error) {
	accounts, err := s.service.ListAccounts(ctx, ledger.ListAccountsInput{
		Limit:           int(req.GetLimit()),
		Offset:          int(req.GetOffset()),
		IncludeInactive: req.GetIncludeInactive(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*ledgerv1.Account, 0, len(accounts))
	for _, account := range accounts {
		out = append(out, accountToProto(account))
	}
	return &ledgerv1.ListAccountsResponse{Accounts: out}, nil
}

// DeactivateAccount حساب را غیرفعال می‌کند.
func (s *Server) DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error) {
	account, err := s.service.DeactivateAccount(ctx, req.GetId(), actor.FromContext(ctx))
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.DeactivateAccountResponse{Account: accountToProto(account)}, nil
}

// PostJournal سند حسابداری دوطرفه را ثبت می‌کند.
func (s *Server) PostJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) (*ledgerv1.PostJournalResponse, error) {
	lines := make([]ledger.PostJournalLineInput, 0, len(req.GetLines()))
	for _, line := range req.GetLines() {
		lines = append(lines, ledger.PostJournalLineInput{
			AccountID:   line.GetAccountId(),
			Side:        entrySideFromProto(line.GetSide()),
			AmountMinor: line.GetAmountMinor(),
			Description: line.GetDescription(),
		})
	}
	journal, replay, err := s.service.PostJournal(ctx, ledger.PostJournalInput{
		PostingDate:    req.GetPostingDate(),
		Description:    req.GetDescription(),
		Currency:       req.GetCurrency(),
		Lines:          lines,
		IdempotencyKey: req.GetIdempotencyKey(),
	}, actor.FromContext(ctx))
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.PostJournalResponse{
		Journal:          journalToProto(journal),
		IdempotentReplay: replay,
	}, nil
}

// ReverseJournal برای سند داده‌شده سند برگشتی ثبت می‌کند.
func (s *Server) ReverseJournal(ctx context.Context, req *ledgerv1.ReverseJournalRequest) (*ledgerv1.ReverseJournalResponse, error) {
	journal, replay, err := s.service.ReverseJournal(ctx, ledger.ReverseJournalInput{
		JournalID:      req.GetJournalId(),
		PostingDate:    req.GetPostingDate(),
		Description:    req.GetDescription(),
		IdempotencyKey: req.GetIdempotencyKey(),
	}, actor.FromContext(ctx))
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.ReverseJournalResponse{
		Journal:          journalToProto(journal),
		IdempotentReplay: replay,
	}, nil
}

// LockPeriod دوره مالی را قفل می‌کند.
func (s *Server) LockPeriod(ctx context.Context, req *ledgerv1.LockPeriodRequest) (*ledgerv1.LockPeriodResponse, error) {
	lock, err := s.service.LockPeriod(ctx, req.GetPeriod(), actor.FromContext(ctx))
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.LockPeriodResponse{Lock: periodLockToProto(lock)}, nil
}

// ListPeriodLocks فهرست دوره‌های قفل‌شده را برمی‌گرداند.
func (s *Server) ListPeriodLocks(ctx context.Context, _ *ledgerv1.ListPeriodLocksRequest) (*ledgerv1.ListPeriodLocksResponse, error) {
	locks, err := s.service.ListPeriodLocks(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*ledgerv1.PeriodLock, 0, len(locks))
	for _, lock := range locks {
		out = append(out, periodLockToProto(lock))
	}
	return &ledgerv1.ListPeriodLocksResponse{Locks: out}, nil
}

// GetJournal سند را با شناسه برمی‌گرداند.
func (s *Server) GetJournal(ctx context.Context, req *ledgerv1.GetJournalRequest) (*ledgerv1.GetJournalResponse, error) {
	journal, err := s.service.GetJournal(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.GetJournalResponse{Journal: journalToProto(journal)}, nil
}

// ListJournals فهرست اسناد را با صفحه‌بندی و فیلتر تاریخ برمی‌گرداند.
func (s *Server) ListJournals(ctx context.Context, req *ledgerv1.ListJournalsRequest) (*ledgerv1.ListJournalsResponse, error) {
	journals, err := s.service.ListJournals(ctx, ledger.ListJournalsInput{
		Limit:    int(req.GetLimit()),
		Offset:   int(req.GetOffset()),
		FromDate: req.GetFromDate(),
		ToDate:   req.GetToDate(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*ledgerv1.Journal, 0, len(journals))
	for _, journal := range journals {
		out = append(out, journalToProto(journal))
	}
	return &ledgerv1.ListJournalsResponse{Journals: out}, nil
}

// GetTrialBalance گزارش تراز آزمایشی را برمی‌گرداند.
func (s *Server) GetTrialBalance(ctx context.Context, req *ledgerv1.GetTrialBalanceRequest) (*ledgerv1.GetTrialBalanceResponse, error) {
	report, err := s.service.GetTrialBalance(ctx, ledger.GetTrialBalanceInput{
		AsOfDate: req.GetAsOfDate(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	rows := make([]*ledgerv1.TrialBalanceRow, 0, len(report.Rows))
	for _, row := range report.Rows {
		rows = append(rows, &ledgerv1.TrialBalanceRow{
			AccountId:    row.AccountID.String(),
			AccountCode:  row.AccountCode,
			AccountName:  row.AccountName,
			AccountType:  accountTypeToProto(row.AccountType),
			DebitMinor:   row.DebitMinor,
			CreditMinor:  row.CreditMinor,
			BalanceMinor: row.BalanceMinor,
		})
	}
	return &ledgerv1.GetTrialBalanceResponse{
		Rows:             rows,
		TotalDebitMinor:  report.TotalDebitMinor,
		TotalCreditMinor: report.TotalCreditMinor,
		Currency:         report.Currency,
	}, nil
}

// GetAccountLedger گزارش دفتر کل یک حساب را برمی‌گرداند.
func (s *Server) GetAccountLedger(ctx context.Context, req *ledgerv1.GetAccountLedgerRequest) (*ledgerv1.GetAccountLedgerResponse, error) {
	report, err := s.service.GetAccountLedger(ctx, ledger.GetAccountLedgerInput{
		AccountID: req.GetAccountId(),
		FromDate:  req.GetFromDate(),
		ToDate:    req.GetToDate(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	entries := make([]*ledgerv1.AccountLedgerEntry, 0, len(report.Entries))
	for _, entry := range report.Entries {
		entries = append(entries, &ledgerv1.AccountLedgerEntry{
			JournalId:           entry.JournalID.String(),
			JournalNumber:       entry.JournalNumber,
			PostingDate:         entry.PostingDate.Format("2006-01-02"),
			JournalDescription:  entry.JournalDescription,
			LineDescription:     entry.LineDescription,
			Side:                entrySideToProto(entry.Side),
			AmountMinor:         entry.AmountMinor,
			RunningBalanceMinor: entry.RunningBalanceMinor,
		})
	}
	return &ledgerv1.GetAccountLedgerResponse{
		Entries:             entries,
		OpeningBalanceMinor: report.OpeningBalanceMinor,
		ClosingBalanceMinor: report.ClosingBalanceMinor,
		Currency:            report.Currency,
	}, nil
}

func journalToProto(journal ledger.Journal) *ledgerv1.Journal {
	out := &ledgerv1.Journal{
		Id:               journal.ID.String(),
		Number:           journal.Number,
		PostingDate:      journal.PostingDate.Format("2006-01-02"),
		Description:      journal.Description,
		Currency:         journal.Currency,
		TotalDebitMinor:  journal.TotalDebitMinor,
		TotalCreditMinor: journal.TotalCreditMinor,
		IdempotencyKey:   journal.IdempotencyKey,
		CreatedAt:        timestampOrNil(journal.CreatedAt),
	}
	if journal.ReversalOfID != nil {
		out.ReversalOfId = journal.ReversalOfID.String()
	}
	lines := make([]*ledgerv1.JournalLine, 0, len(journal.Lines))
	for _, line := range journal.Lines {
		lines = append(lines, &ledgerv1.JournalLine{
			Id:          line.ID.String(),
			AccountId:   line.AccountID.String(),
			Side:        entrySideToProto(line.Side),
			AmountMinor: line.AmountMinor,
			Description: line.Description,
			LineNo:      int32(line.LineNo),
		})
	}
	out.Lines = lines
	return out
}

func periodLockToProto(lock ledger.PeriodLock) *ledgerv1.PeriodLock {
	return &ledgerv1.PeriodLock{
		Period:   lock.Period,
		LockedAt: timestampOrNil(lock.LockedAt),
	}
}

func entrySideFromProto(value ledgerv1.EntrySide) ledger.EntrySide {
	switch value {
	case ledgerv1.EntrySide_ENTRY_SIDE_DEBIT:
		return ledger.EntrySideDebit
	case ledgerv1.EntrySide_ENTRY_SIDE_CREDIT:
		return ledger.EntrySideCredit
	default:
		return ledger.EntrySideUnspecified
	}
}

func entrySideToProto(value ledger.EntrySide) ledgerv1.EntrySide {
	switch value {
	case ledger.EntrySideDebit:
		return ledgerv1.EntrySide_ENTRY_SIDE_DEBIT
	case ledger.EntrySideCredit:
		return ledgerv1.EntrySide_ENTRY_SIDE_CREDIT
	default:
		return ledgerv1.EntrySide_ENTRY_SIDE_UNSPECIFIED
	}
}

func accountToProto(account ledger.Account) *ledgerv1.Account {
	return &ledgerv1.Account{
		Id:        account.ID.String(),
		Code:      account.Code,
		Name:      account.Name,
		Type:      accountTypeToProto(account.Type),
		IsActive:  account.IsActive,
		CreatedAt: timestampOrNil(account.CreatedAt),
		UpdatedAt: timestampOrNil(account.UpdatedAt),
	}
}

func accountTypeFromProto(value ledgerv1.AccountType) ledger.AccountType {
	switch value {
	case ledgerv1.AccountType_ACCOUNT_TYPE_ASSET:
		return ledger.AccountTypeAsset
	case ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY:
		return ledger.AccountTypeLiability
	case ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY:
		return ledger.AccountTypeEquity
	case ledgerv1.AccountType_ACCOUNT_TYPE_INCOME:
		return ledger.AccountTypeIncome
	case ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE:
		return ledger.AccountTypeExpense
	default:
		return ledger.AccountTypeUnspecified
	}
}

func accountTypeToProto(value ledger.AccountType) ledgerv1.AccountType {
	switch value {
	case ledger.AccountTypeAsset:
		return ledgerv1.AccountType_ACCOUNT_TYPE_ASSET
	case ledger.AccountTypeLiability:
		return ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY
	case ledger.AccountTypeEquity:
		return ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY
	case ledger.AccountTypeIncome:
		return ledgerv1.AccountType_ACCOUNT_TYPE_INCOME
	case ledger.AccountTypeExpense:
		return ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE
	default:
		return ledgerv1.AccountType_ACCOUNT_TYPE_UNSPECIFIED
	}
}

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func toStatus(err error) error {
	var domainErr *ledger.Error
	if !errors.As(err, &domainErr) || domainErr == nil {
		return status.Error(codes.Internal, "internal error")
	}

	code := codes.Internal
	message := domainErr.Message
	switch domainErr.Kind {
	case ledger.KindInvalidArgument:
		code = codes.InvalidArgument
	case ledger.KindNotFound:
		code = codes.NotFound
	case ledger.KindAlreadyExists:
		code = codes.AlreadyExists
	case ledger.KindFailedPrecondition:
		code = codes.FailedPrecondition
	case ledger.KindConflict:
		code = codes.Aborted
	default:
		message = "internal error"
	}
	if message == "" {
		message = code.String()
	}

	st := status.New(code, message)
	if domainErr.Reason != "" {
		if detailed, detailsErr := st.WithDetails(&errdetails.ErrorInfo{
			Reason: string(domainErr.Reason),
			Domain: errorDomain,
		}); detailsErr == nil {
			return detailed.Err()
		}
	}
	return st.Err()
}
