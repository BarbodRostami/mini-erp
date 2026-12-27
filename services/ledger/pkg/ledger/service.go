package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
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
	// DefaultJournalListLimit حد پیش‌فرض تعداد اسناد برگشتی است.
	DefaultJournalListLimit = 50
	// MaxJournalListLimit حداکثر تعداد اسناد برگشتی است.
	MaxJournalListLimit = 200
	// MinJournalLines حداقل تعداد سطرهای سند است.
	MinJournalLines = 2
	// MaxJournalLines حداکثر تعداد سطرهای سند است.
	MaxJournalLines = 100
	// MaxJournalDescriptionLength حداکثر طول توضیح سند است.
	MaxJournalDescriptionLength = 512
	// MaxJournalLineDescriptionLength حداکثر طول توضیح سطر سند است.
	MaxJournalLineDescriptionLength = 256
	// MaxIdempotencyKeyLength حداکثر طول کلید idempotency است.
	MaxIdempotencyKeyLength = 128

	dateLayout   = "2006-01-02"
	periodLayout = "2006-01"

	actionAccountCreate     = "account.create"
	actionAccountDeactivate = "account.deactivate"
	actionJournalPost       = "journal.post"
	actionJournalReverse    = "journal.reverse"
	actionPeriodLock        = "period.lock"
	entityAccount           = "account"
	entityJournal           = "journal"
	entityPeriodLock        = "period_lock"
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

// PostJournal سند حسابداری دوطرفه را پس از اعتبارسنجی ثبت می‌کند. اگر
// idempotency_key قبلاً ثبت شده باشد همان سند با idempotent_replay=true
// برگردانده می‌شود و سند جدیدی ساخته نمی‌شود.
func (s *service) PostJournal(ctx context.Context, input PostJournalInput, actorID string) (Journal, bool, error) {
	idempotencyKey := strings.TrimSpace(input.IdempotencyKey)
	if utf8.RuneCountInString(idempotencyKey) > MaxIdempotencyKeyLength {
		return Journal{}, false, InvalidArgument("idempotency key is too long")
	}
	if idempotencyKey != "" {
		existing, found, err := s.store.GetJournalByIdempotencyKey(ctx, idempotencyKey)
		if err != nil {
			return Journal{}, false, err
		}
		if found {
			return existing, true, nil
		}
	}

	postingDate, err := parseDate(input.PostingDate)
	if err != nil {
		return Journal{}, false, err
	}

	period := postingDate.Format("2006-01")
	locked, err := s.store.IsPeriodLocked(ctx, period)
	if err != nil {
		return Journal{}, false, err
	}
	if locked {
		return Journal{}, false, FailedPrecondition(ReasonPeriodLocked, "accounting period is locked")
	}

	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if currency == "" || currency != s.baseCurrency {
		return Journal{}, false, InvalidArgumentWithReason(ReasonInvalidCurrency, "currency does not match base currency")
	}

	description := strings.TrimSpace(input.Description)
	if utf8.RuneCountInString(description) > MaxJournalDescriptionLength {
		return Journal{}, false, InvalidArgument("journal description is too long")
	}

	if len(input.Lines) < MinJournalLines {
		return Journal{}, false, InvalidArgument("journal must have at least two lines")
	}
	if len(input.Lines) > MaxJournalLines {
		return Journal{}, false, InvalidArgument("journal has too many lines")
	}

	lines := make([]JournalLine, 0, len(input.Lines))
	var totalDebit, totalCredit int64
	for i, raw := range input.Lines {
		accountID, err := parsePostingAccountID(raw.AccountID)
		if err != nil {
			return Journal{}, false, err
		}
		side := EntrySide(strings.TrimSpace(string(raw.Side)))
		if !side.Valid() {
			return Journal{}, false, InvalidArgument("journal line side is invalid")
		}
		if raw.AmountMinor <= 0 {
			return Journal{}, false, InvalidArgument("journal line amount must be positive")
		}
		lineDescription := strings.TrimSpace(raw.Description)
		if utf8.RuneCountInString(lineDescription) > MaxJournalLineDescriptionLength {
			return Journal{}, false, InvalidArgument("journal line description is too long")
		}
		if side == EntrySideDebit {
			if totalDebit > maxInt64-raw.AmountMinor {
				return Journal{}, false, InvalidArgument("journal debit total overflows")
			}
			totalDebit += raw.AmountMinor
		} else {
			if totalCredit > maxInt64-raw.AmountMinor {
				return Journal{}, false, InvalidArgument("journal credit total overflows")
			}
			totalCredit += raw.AmountMinor
		}
		lines = append(lines, JournalLine{
			ID:          uuid.New(),
			AccountID:   accountID,
			Side:        side,
			AmountMinor: raw.AmountMinor,
			Description: lineDescription,
			LineNo:      i + 1,
		})
	}
	if totalDebit <= 0 || totalDebit != totalCredit {
		return Journal{}, false, InvalidArgumentWithReason(ReasonUnbalancedJournal, "journal debits and credits must be equal and greater than zero")
	}

	checkedAccounts := make(map[uuid.UUID]struct{}, len(lines))
	for _, line := range lines {
		if _, ok := checkedAccounts[line.AccountID]; ok {
			continue
		}
		account, err := s.store.GetAccount(ctx, line.AccountID)
		if err != nil {
			return Journal{}, false, err
		}
		if !account.IsActive {
			return Journal{}, false, FailedPrecondition(ReasonAccountInactive, "account is inactive")
		}
		checkedAccounts[line.AccountID] = struct{}{}
	}

	journal := Journal{
		ID:               uuid.New(),
		PostingDate:      postingDate,
		Description:      description,
		Currency:         currency,
		TotalDebitMinor:  totalDebit,
		TotalCreditMinor: totalCredit,
		IdempotencyKey:   idempotencyKey,
		Lines:            lines,
	}
	auditMetadata := map[string]any{
		"posting_date":       postingDate.Format(dateLayout),
		"currency":           currency,
		"total_debit_minor":  totalDebit,
		"total_credit_minor": totalCredit,
		"line_count":         len(lines),
	}
	if idempotencyKey != "" {
		auditMetadata["idempotency_key"] = idempotencyKey
	}
	audit := AuditLog{
		ActorID:    actor.Normalize(actorID),
		Action:     actionJournalPost,
		EntityType: entityJournal,
		EntityID:   journal.ID.String(),
		Metadata:   auditMetadata,
	}
	created, replay, err := s.store.PostJournal(ctx, journal, audit)
	if err != nil {
		return Journal{}, false, err
	}
	return created, replay, nil
}

// ReverseJournal سند برگشتی برای سند هدف می‌سازد؛ سند اصلی بدون تغییر
// می‌ماند و سطرهای برگشتی همان مبلغ‌ها با سمت برعکس هستند.
func (s *service) ReverseJournal(ctx context.Context, input ReverseJournalInput, actorID string) (Journal, bool, error) {
	targetID, err := parseJournalID(input.JournalID)
	if err != nil {
		return Journal{}, false, err
	}

	idempotencyKey := strings.TrimSpace(input.IdempotencyKey)
	if utf8.RuneCountInString(idempotencyKey) > MaxIdempotencyKeyLength {
		return Journal{}, false, InvalidArgument("idempotency key is too long")
	}
	if idempotencyKey != "" {
		existing, found, err := s.store.GetJournalByIdempotencyKey(ctx, idempotencyKey)
		if err != nil {
			return Journal{}, false, err
		}
		if found {
			if existing.ReversalOfID != nil && *existing.ReversalOfID == targetID {
				return existing, true, nil
			}
			return Journal{}, false, Conflict(ReasonIdempotencyKeyConflict, "idempotency key already used")
		}
	}

	target, err := s.store.GetJournal(ctx, targetID)
	if err != nil {
		return Journal{}, false, err
	}
	if target.ReversalOfID != nil {
		return Journal{}, false, FailedPrecondition(ReasonCannotReverseReversal, "cannot reverse a reversal journal")
	}
	_, reversed, err := s.store.GetJournalByReversalOfID(ctx, targetID)
	if err != nil {
		return Journal{}, false, err
	}
	if reversed {
		return Journal{}, false, FailedPrecondition(ReasonJournalAlreadyReversed, "journal already reversed")
	}

	postingDate, err := parseDate(input.PostingDate)
	if err != nil {
		return Journal{}, false, err
	}
	period := postingDate.Format(periodLayout)
	locked, err := s.store.IsPeriodLocked(ctx, period)
	if err != nil {
		return Journal{}, false, err
	}
	if locked {
		return Journal{}, false, FailedPrecondition(ReasonPeriodLocked, "accounting period is locked")
	}

	description := strings.TrimSpace(input.Description)
	if description == "" {
		description = fmt.Sprintf("Reversal of journal #%d", target.Number)
	}
	if utf8.RuneCountInString(description) > MaxJournalDescriptionLength {
		return Journal{}, false, InvalidArgument("journal description is too long")
	}

	lines := make([]JournalLine, 0, len(target.Lines))
	for i, line := range target.Lines {
		side := EntrySideCredit
		if line.Side == EntrySideCredit {
			side = EntrySideDebit
		} else if line.Side != EntrySideDebit {
			return Journal{}, false, InvalidArgument("journal line side is invalid")
		}
		lineNo := line.LineNo
		if lineNo <= 0 {
			lineNo = i + 1
		}
		lines = append(lines, JournalLine{
			ID:          uuid.New(),
			AccountID:   line.AccountID,
			Side:        side,
			AmountMinor: line.AmountMinor,
			Description: line.Description,
			LineNo:      lineNo,
		})
	}

	reversal := Journal{
		ID:               uuid.New(),
		PostingDate:      postingDate,
		Description:      description,
		Currency:         s.baseCurrency,
		TotalDebitMinor:  target.TotalCreditMinor,
		TotalCreditMinor: target.TotalDebitMinor,
		IdempotencyKey:   idempotencyKey,
		ReversalOfID:     &targetID,
		Lines:            lines,
	}
	auditMetadata := map[string]any{
		"reversal_of_id":     targetID.String(),
		"posting_date":       postingDate.Format(dateLayout),
		"currency":           s.baseCurrency,
		"total_debit_minor":  reversal.TotalDebitMinor,
		"total_credit_minor": reversal.TotalCreditMinor,
		"line_count":         len(lines),
	}
	if idempotencyKey != "" {
		auditMetadata["idempotency_key"] = idempotencyKey
	}
	audit := AuditLog{
		ActorID:    actor.Normalize(actorID),
		Action:     actionJournalReverse,
		EntityType: entityJournal,
		EntityID:   reversal.ID.String(),
		Metadata:   auditMetadata,
	}
	created, replay, err := s.store.PostJournal(ctx, reversal, audit)
	if err != nil {
		return Journal{}, false, err
	}
	return created, replay, nil
}

// GetJournal سند با شناسه داده‌شده را همراه با سطرهایش برمی‌گرداند.
func (s *service) GetJournal(ctx context.Context, id string) (Journal, error) {
	journalID, err := parseJournalID(id)
	if err != nil {
		return Journal{}, err
	}
	return s.store.GetJournal(ctx, journalID)
}

// ListJournals فهرست اسناد را با صفحه‌بندی و فیلتر تاریخ نرمال‌شده برمی‌گرداند.
func (s *service) ListJournals(ctx context.Context, input ListJournalsInput) ([]Journal, error) {
	if input.Limit < 0 {
		return nil, InvalidArgument("limit must not be negative")
	}
	limit := input.Limit
	if limit == 0 {
		limit = DefaultJournalListLimit
	}
	if limit > MaxJournalListLimit {
		limit = MaxJournalListLimit
	}
	if input.Offset < 0 {
		return nil, InvalidArgument("offset must not be negative")
	}

	fromDate := ""
	if strings.TrimSpace(input.FromDate) != "" {
		parsed, err := parseDate(input.FromDate)
		if err != nil {
			return nil, InvalidArgument("from_date is invalid")
		}
		fromDate = parsed.Format(dateLayout)
	}
	toDate := ""
	if strings.TrimSpace(input.ToDate) != "" {
		parsed, err := parseDate(input.ToDate)
		if err != nil {
			return nil, InvalidArgument("to_date is invalid")
		}
		toDate = parsed.Format(dateLayout)
	}

	normalized := ListJournalsInput{
		Limit:    limit,
		Offset:   input.Offset,
		FromDate: fromDate,
		ToDate:   toDate,
	}
	return s.store.ListJournals(ctx, normalized)
}

// LockPeriod دوره مالی ماهانه را به‌صورت idempotent قفل می‌کند. اگر دوره
// از قبل قفل باشد همان قفل موجود بدون ثبت audit تکراری برگردانده می‌شود.
func (s *service) LockPeriod(ctx context.Context, period, actorID string) (PeriodLock, error) {
	normalized, err := parsePeriod(period)
	if err != nil {
		return PeriodLock{}, err
	}
	audit := AuditLog{
		ActorID:    actor.Normalize(actorID),
		Action:     actionPeriodLock,
		EntityType: entityPeriodLock,
		EntityID:   normalized,
		Metadata:   map[string]any{"period": normalized},
	}
	return s.store.LockPeriod(ctx, normalized, audit)
}

// ListPeriodLocks همه دوره‌های قفل‌شده را مرتب بر اساس period صعودی برمی‌گرداند.
func (s *service) ListPeriodLocks(ctx context.Context) ([]PeriodLock, error) {
	return s.store.ListPeriodLocks(ctx)
}

// GetTrialBalance گزارش تراز آزمایشی را تا تاریخ داده‌شده (یا همه اسناد اگر
// خالی باشد) با جمع بدهکار/بستانکار و مانده هر حساب برمی‌گرداند.
func (s *service) GetTrialBalance(ctx context.Context, input GetTrialBalanceInput) (TrialBalance, error) {
	asOfDate := ""
	if strings.TrimSpace(input.AsOfDate) != "" {
		parsed, err := parseDate(input.AsOfDate)
		if err != nil {
			return TrialBalance{}, InvalidArgument("as_of_date is invalid")
		}
		asOfDate = parsed.Format(dateLayout)
	}

	storeRows, err := s.store.GetTrialBalance(ctx, asOfDate)
	if err != nil {
		return TrialBalance{}, err
	}
	rows := make([]TrialBalanceRow, 0, len(storeRows))
	var totalDebit, totalCredit int64
	for _, row := range storeRows {
		row.BalanceMinor = row.DebitMinor - row.CreditMinor
		totalDebit += row.DebitMinor
		totalCredit += row.CreditMinor
		rows = append(rows, row)
	}
	return TrialBalance{
		Rows:             rows,
		TotalDebitMinor:  totalDebit,
		TotalCreditMinor: totalCredit,
		Currency:         s.baseCurrency,
	}, nil
}

// GetAccountLedger گزارش دفتر کل یک حساب را در بازه تاریخ داده‌شده همراه با
// مانده ابتدایی، مانده جاری هر سطر و مانده پایانی برمی‌گرداند.
func (s *service) GetAccountLedger(ctx context.Context, input GetAccountLedgerInput) (AccountLedger, error) {
	accountID, err := parseID(input.AccountID)
	if err != nil {
		return AccountLedger{}, err
	}

	fromDate := ""
	if strings.TrimSpace(input.FromDate) != "" {
		parsed, err := parseDate(input.FromDate)
		if err != nil {
			return AccountLedger{}, InvalidArgument("from_date is invalid")
		}
		fromDate = parsed.Format(dateLayout)
	}
	toDate := ""
	if strings.TrimSpace(input.ToDate) != "" {
		parsed, err := parseDate(input.ToDate)
		if err != nil {
			return AccountLedger{}, InvalidArgument("to_date is invalid")
		}
		toDate = parsed.Format(dateLayout)
	}
	if fromDate != "" && toDate != "" && fromDate > toDate {
		return AccountLedger{}, InvalidArgument("from_date must not be after to_date")
	}

	if _, err := s.store.GetAccount(ctx, accountID); err != nil {
		if IsKind(err, KindNotFound) {
			return AccountLedger{}, NotFound(ReasonNotFound, "account not found")
		}
		return AccountLedger{}, err
	}

	data, err := s.store.GetAccountLedger(ctx, AccountLedgerQuery{
		AccountID: accountID,
		FromDate:  fromDate,
		ToDate:    toDate,
	})
	if err != nil {
		return AccountLedger{}, err
	}

	opening := data.OpeningBalanceMinor
	if fromDate == "" {
		opening = 0
	}
	running := opening
	entries := make([]AccountLedgerEntry, 0, len(data.Entries))
	for _, entry := range data.Entries {
		switch entry.Side {
		case EntrySideDebit:
			running += entry.AmountMinor
		case EntrySideCredit:
			running -= entry.AmountMinor
		default:
			return AccountLedger{}, InvalidArgument("entry side is invalid")
		}
		entry.RunningBalanceMinor = running
		entries = append(entries, entry)
	}
	return AccountLedger{
		Entries:             entries,
		OpeningBalanceMinor: opening,
		ClosingBalanceMinor: running,
		Currency:            s.baseCurrency,
	}, nil
}

const maxInt64 = int64(^uint64(0) >> 1)

func parseDate(raw string) (time.Time, error) {
	value := strings.TrimSpace(raw)
	if len(value) != len(dateLayout) {
		return time.Time{}, InvalidArgument("date must be in YYYY-MM-DD format")
	}
	parsed, err := time.Parse(dateLayout, value)
	if err != nil {
		return time.Time{}, InvalidArgument("date must be in YYYY-MM-DD format")
	}
	return parsed.UTC(), nil
}

func parsePeriod(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if len(value) != len(periodLayout) {
		return "", InvalidArgument("period must be in YYYY-MM format")
	}
	parsed, err := time.Parse(periodLayout, value)
	if err != nil {
		return "", InvalidArgument("period must be in YYYY-MM format")
	}
	return parsed.Format(periodLayout), nil
}

func parsePostingAccountID(raw string) (uuid.UUID, error) {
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

func parseJournalID(raw string) (uuid.UUID, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return uuid.Nil, InvalidArgument("journal id is required")
	}
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, InvalidArgument("journal id is invalid")
	}
	return id, nil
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
