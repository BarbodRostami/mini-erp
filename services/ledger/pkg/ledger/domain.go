package ledger

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// AccountType نوع حساب در دفتر کل است.
type AccountType string

const (
	// AccountTypeUnspecified نوع نامشخص حساب است.
	AccountTypeUnspecified AccountType = ""
	// AccountTypeAsset دارایی است.
	AccountTypeAsset AccountType = "asset"
	// AccountTypeLiability بدهی است.
	AccountTypeLiability AccountType = "liability"
	// AccountTypeEquity حقوق صاحبان سهام است.
	AccountTypeEquity AccountType = "equity"
	// AccountTypeIncome درآمد است.
	AccountTypeIncome AccountType = "income"
	// AccountTypeExpense هزینه است.
	AccountTypeExpense AccountType = "expense"
)

// Valid بررسی می‌کند که نوع حساب یکی از انواع مجاز باشد.
func (t AccountType) Valid() bool {
	switch t {
	case AccountTypeAsset, AccountTypeLiability, AccountTypeEquity, AccountTypeIncome, AccountTypeExpense:
		return true
	default:
		return false
	}
}

// EntrySide سمت یک سطر سند (بدهکار یا بستانکار) است.
type EntrySide string

const (
	// EntrySideUnspecified سمت نامشخص است.
	EntrySideUnspecified EntrySide = ""
	// EntrySideDebit سمت بدهکار است.
	EntrySideDebit EntrySide = "debit"
	// EntrySideCredit سمت بستانکار است.
	EntrySideCredit EntrySide = "credit"
)

// Valid بررسی می‌کند که سمت سطر یکی از مقادیر مجاز باشد.
func (s EntrySide) Valid() bool {
	switch s {
	case EntrySideDebit, EntrySideCredit:
		return true
	default:
		return false
	}
}

// Account حساب دفتر کل را نمایش می‌دهد.
type Account struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Type      AccountType
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// JournalLine یک سطر سند حسابداری را نمایش می‌دهد.
type JournalLine struct {
	ID          uuid.UUID
	AccountID   uuid.UUID
	Side        EntrySide
	AmountMinor int64
	Description string
	LineNo      int
}

// Journal سند حسابداری دوطرفه را همراه با سطرهایش نمایش می‌دهد.
type Journal struct {
	ID               uuid.UUID
	Number           int64
	PostingDate      time.Time
	Description      string
	Currency         string
	TotalDebitMinor  int64
	TotalCreditMinor int64
	IdempotencyKey   string
	ReversalOfID     *uuid.UUID
	CreatedAt        time.Time
	Lines            []JournalLine
}

// PeriodLock قفل یک دوره مالی ماهانه (YYYY-MM) را نمایش می‌دهد.
type PeriodLock struct {
	Period   string
	LockedAt time.Time
}

// AuditLog یک رکورد audit برای mutationهای ledger است.
type AuditLog struct {
	ActorID    string
	Action     string
	EntityType string
	EntityID   string
	Metadata   map[string]any
}

// CreateAccountInput ورودی ایجاد حساب است.
type CreateAccountInput struct {
	Code string
	Name string
	Type AccountType
}

// ListAccountsInput ورودی صفحه‌بندی و فیلتر فهرست حساب‌ها است.
type ListAccountsInput struct {
	Limit           int
	Offset          int
	IncludeInactive bool
}

// PostJournalLineInput ورودی یک سطر برای ثبت سند است.
type PostJournalLineInput struct {
	AccountID   string
	Side        EntrySide
	AmountMinor int64
	Description string
}

// PostJournalInput ورودی ثبت سند حسابداری دوطرفه است.
type PostJournalInput struct {
	PostingDate    string
	Description    string
	Currency       string
	Lines          []PostJournalLineInput
	IdempotencyKey string
}

// ListJournalsInput ورودی صفحه‌بندی و فیلتر فهرست اسناد است.
type ListJournalsInput struct {
	Limit    int
	Offset   int
	FromDate string
	ToDate   string
}

// ReverseJournalInput ورودی ثبت سند برگشتی است.
type ReverseJournalInput struct {
	JournalID      string
	PostingDate    string
	Description    string
	IdempotencyKey string
}

// Store قرارداد ذخیره‌سازی ledger است.
type Store interface {
	CreateAccount(ctx context.Context, account Account, audit AuditLog) (Account, error)
	GetAccount(ctx context.Context, id uuid.UUID) (Account, error)
	ListAccounts(ctx context.Context, input ListAccountsInput) ([]Account, error)
	DeactivateAccount(ctx context.Context, id uuid.UUID, audit AuditLog) (Account, error)

	IsPeriodLocked(ctx context.Context, period string) (bool, error)
	GetJournalByIdempotencyKey(ctx context.Context, key string) (Journal, bool, error)
	GetJournalByReversalOfID(ctx context.Context, journalID uuid.UUID) (Journal, bool, error)
	PostJournal(ctx context.Context, journal Journal, audit AuditLog) (Journal, bool, error)
	GetJournal(ctx context.Context, id uuid.UUID) (Journal, error)
	ListJournals(ctx context.Context, input ListJournalsInput) ([]Journal, error)

	LockPeriod(ctx context.Context, period string, audit AuditLog) (PeriodLock, error)
	ListPeriodLocks(ctx context.Context) ([]PeriodLock, error)
}

// Service قرارداد منطق دامنه ledger است.
type Service interface {
	CreateAccount(ctx context.Context, input CreateAccountInput, actorID string) (Account, error)
	GetAccount(ctx context.Context, id string) (Account, error)
	ListAccounts(ctx context.Context, input ListAccountsInput) ([]Account, error)
	DeactivateAccount(ctx context.Context, id, actorID string) (Account, error)

	PostJournal(ctx context.Context, input PostJournalInput, actorID string) (Journal, bool, error)
	ReverseJournal(ctx context.Context, input ReverseJournalInput, actorID string) (Journal, bool, error)
	GetJournal(ctx context.Context, id string) (Journal, error)
	ListJournals(ctx context.Context, input ListJournalsInput) ([]Journal, error)

	LockPeriod(ctx context.Context, period, actorID string) (PeriodLock, error)
	ListPeriodLocks(ctx context.Context) ([]PeriodLock, error)
}
