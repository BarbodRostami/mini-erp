package ledger

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/ledger/pkg/actor"
)

const (
	// DefaultListLimit حد پیش‌فرض تعداد حساب‌های برگشتی است.
	DefaultListLimit = 100
	// MaxListLimit حداکثر تعداد حساب‌های برگشتی است.
	MaxListLimit = 200
	// MaxAccountCodeLength حداکثر طول کد حساب است.
	MaxAccountCodeLength = 32
	// MaxAccountNameLength حداکثر طول نام حساب است.
	MaxAccountNameLength = 128

	actionAccountCreate     = "account.create"
	actionAccountDeactivate = "account.deactivate"
	entityAccount           = "account"
)

type service struct {
	store        Store
	baseCurrency string
}

// NewService یک سرویس ledger روی Store داده‌شده می‌سازد.
func NewService(store Store, baseCurrency string) (Service, error) {
	if store == nil {
		return nil, errors.New("ledger: nil store")
	}
	baseCurrency = strings.ToUpper(strings.TrimSpace(baseCurrency))
	if baseCurrency == "" {
		return nil, errors.New("ledger: empty base currency")
	}
	return &service{store: store, baseCurrency: baseCurrency}, nil
}

// CreateAccount حساب جدید را پس از اعتبارسنجی ایجاد می‌کند و audit آن را در
// همان تراکنش store ثبت می‌کند.
func (s *service) CreateAccount(ctx context.Context, input CreateAccountInput, actorID string) (Account, error) {
	code := strings.TrimSpace(input.Code)
	if code == "" {
		return Account{}, InvalidArgument("account code is required")
	}
	if utf8.RuneCountInString(code) > MaxAccountCodeLength {
		return Account{}, InvalidArgument("account code is too long")
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return Account{}, InvalidArgument("account name is required")
	}
	if utf8.RuneCountInString(name) > MaxAccountNameLength {
		return Account{}, InvalidArgument("account name is too long")
	}

	if !input.Type.Valid() {
		return Account{}, InvalidArgument("invalid account type")
	}

	account := Account{
		ID:       uuid.New(),
		Code:     code,
		Name:     name,
		Type:     input.Type,
		IsActive: true,
	}
	audit := AuditLog{
		ActorID:    actor.Normalize(actorID),
		Action:     actionAccountCreate,
		EntityType: entityAccount,
		EntityID:   account.ID.String(),
		Metadata: map[string]any{
			"code": code,
			"name": name,
			"type": string(input.Type),
		},
	}
	return s.store.CreateAccount(ctx, account, audit)
}

// GetAccount حساب با شناسه داده‌شده را برمی‌گرداند.
func (s *service) GetAccount(ctx context.Context, id string) (Account, error) {
	accountID, err := parseID(id)
	if err != nil {
		return Account{}, err
	}
	return s.store.GetAccount(ctx, accountID)
}

// ListAccounts فهرست حساب‌ها را با صفحه‌بندی نرمال‌شده برمی‌گرداند.
func (s *service) ListAccounts(ctx context.Context, input ListAccountsInput) ([]Account, error) {
	if input.Limit < 0 {
		return nil, InvalidArgument("limit must not be negative")
	}
	limit := input.Limit
	if limit == 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}
	if input.Offset < 0 {
		return nil, InvalidArgument("offset must not be negative")
	}
	normalized := ListAccountsInput{
		Limit:           limit,
		Offset:          input.Offset,
		IncludeInactive: input.IncludeInactive,
	}
	return s.store.ListAccounts(ctx, normalized)
}

// DeactivateAccount حساب را غیرفعال می‌کند. اگر حساب از قبل غیرفعال باشد
// همان حساب بدون ثبت audit تکراری برگردانده می‌شود.
func (s *service) DeactivateAccount(ctx context.Context, id, actorID string) (Account, error) {
	accountID, err := parseID(id)
	if err != nil {
		return Account{}, err
	}
	audit := AuditLog{
		ActorID:    actor.Normalize(actorID),
		Action:     actionAccountDeactivate,
		EntityType: entityAccount,
		EntityID:   accountID.String(),
		Metadata:   map[string]any{"is_active": false},
	}
	return s.store.DeactivateAccount(ctx, accountID, audit)
}

func parseID(raw string) (uuid.UUID, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return uuid.Nil, InvalidArgument("account id is required")
	}
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, InvalidArgument("account id is invalid")
	}
	return id, nil
}
