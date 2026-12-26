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

// Store قرارداد ذخیره‌سازی ledger است.
type Store interface {
	CreateAccount(ctx context.Context, account Account, audit AuditLog) (Account, error)
	GetAccount(ctx context.Context, id uuid.UUID) (Account, error)
	ListAccounts(ctx context.Context, input ListAccountsInput) ([]Account, error)
	DeactivateAccount(ctx context.Context, id uuid.UUID, audit AuditLog) (Account, error)
}

// Service قرارداد منطق دامنه ledger است.
type Service interface {
	CreateAccount(ctx context.Context, input CreateAccountInput, actorID string) (Account, error)
	GetAccount(ctx context.Context, id string) (Account, error)
	ListAccounts(ctx context.Context, input ListAccountsInput) ([]Account, error)
	DeactivateAccount(ctx context.Context, id, actorID string) (Account, error)
}
