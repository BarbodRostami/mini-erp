// Package ledgerstore پیاده‌سازی PostgreSQL برای Store حسابداری ledger را با
// pgx فراهم می‌کند.
package ledgerstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
)

const (
	accountColumns = "id, code, name, type, is_active, created_at, updated_at"

	queryCreateAccount = "INSERT INTO ledger.accounts (id, code, name, type) " +
		"VALUES ($1, $2, $3, $4) RETURNING " + accountColumns
	queryGetAccount          = "SELECT " + accountColumns + " FROM ledger.accounts WHERE id = $1"
	queryGetAccountForUpdate = "SELECT " + accountColumns +
		" FROM ledger.accounts WHERE id = $1 FOR UPDATE"
	queryListAccounts = "SELECT " + accountColumns + " FROM ledger.accounts " +
		"WHERE ($1::boolean OR is_active) ORDER BY code ASC LIMIT $2 OFFSET $3"
	queryDeactivateAccount = "UPDATE ledger.accounts SET is_active = FALSE, updated_at = now() " +
		"WHERE id = $1 RETURNING " + accountColumns
	queryInsertAudit = "INSERT INTO ledger.audit_logs " +
		"(actor_id, action, entity_type, entity_id, metadata) " +
		"VALUES ($1, $2, $3, $4, $5::jsonb)"

	journalColumns = "id, number, posting_date, description, currency, total_debit_minor, total_credit_minor, idempotency_key, reversal_of_id, created_at"

	queryInsertJournal = "INSERT INTO ledger.journals " +
		"(id, posting_date, description, currency, total_debit_minor, total_credit_minor, idempotency_key, reversal_of_id) " +
		"VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING " + journalColumns
	queryInsertJournalLine = "INSERT INTO ledger.journal_lines " +
		"(id, journal_id, line_no, account_id, side, amount_minor, description) " +
		"VALUES ($1, $2, $3, $4, $5, $6, $7)"
	queryGetJournal                 = "SELECT " + journalColumns + " FROM ledger.journals WHERE id = $1"
	queryGetJournalByIdempotencyKey = "SELECT " + journalColumns +
		" FROM ledger.journals WHERE idempotency_key = $1"
	queryGetJournalByReversalOfID = "SELECT " + journalColumns +
		" FROM ledger.journals WHERE reversal_of_id = $1"
	queryListJournals = "SELECT " + journalColumns + " FROM ledger.journals " +
		"WHERE ($1::date IS NULL OR posting_date >= $1::date) " +
		"AND ($2::date IS NULL OR posting_date <= $2::date) " +
		"ORDER BY number DESC LIMIT $3 OFFSET $4"
	queryJournalLines = "SELECT id, line_no, account_id, side, amount_minor, description " +
		"FROM ledger.journal_lines WHERE journal_id = $1 ORDER BY line_no ASC"
	queryIsPeriodLocked   = "SELECT EXISTS (SELECT 1 FROM ledger.period_locks WHERE period = $1)"
	queryInsertPeriodLock = "INSERT INTO ledger.period_locks (period) VALUES ($1) ON CONFLICT (period) DO NOTHING RETURNING period, locked_at"
	queryGetPeriodLock    = "SELECT period, locked_at FROM ledger.period_locks WHERE period = $1"
	queryListPeriodLocks  = "SELECT period, locked_at FROM ledger.period_locks ORDER BY period ASC"

	queryTrialBalance = "SELECT a.id, a.code, a.name, a.type, " +
		"COALESCE(SUM(CASE WHEN jl.side = 'debit' THEN jl.amount_minor ELSE 0 END), 0)::bigint, " +
		"COALESCE(SUM(CASE WHEN jl.side = 'credit' THEN jl.amount_minor ELSE 0 END), 0)::bigint " +
		"FROM ledger.journal_lines jl " +
		"JOIN ledger.journals j ON j.id = jl.journal_id " +
		"JOIN ledger.accounts a ON a.id = jl.account_id " +
		"WHERE ($1::date IS NULL OR j.posting_date <= $1::date) " +
		"GROUP BY a.id, a.code, a.name, a.type " +
		"ORDER BY a.code ASC"
	queryAccountOpeningBalance = "SELECT COALESCE(SUM(CASE WHEN jl.side = 'debit' THEN jl.amount_minor ELSE -jl.amount_minor END), 0)::bigint " +
		"FROM ledger.journal_lines jl " +
		"JOIN ledger.journals j ON j.id = jl.journal_id " +
		"WHERE jl.account_id = $1 AND j.posting_date < $2::date"
	queryAccountLedger = "SELECT j.id, j.number, j.posting_date, j.description, jl.description, jl.side, jl.amount_minor " +
		"FROM ledger.journal_lines jl " +
		"JOIN ledger.journals j ON j.id = jl.journal_id " +
		"WHERE jl.account_id = $1 " +
		"AND ($2::date IS NULL OR j.posting_date >= $2::date) " +
		"AND ($3::date IS NULL OR j.posting_date <= $3::date) " +
		"ORDER BY j.posting_date ASC, j.number ASC, jl.line_no ASC"

	uniqueViolationCode           = "23505"
	journalIdempotencyKeyIndex    = "journals_idempotency_key_uidx"
	journalReversalOfIDConstraint = "journals_reversal_of_id_key"
)

// querier قرارداد مشترک pool و tx برای خواندن سند است.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGStore پیاده‌سازی ledger.Store روی PostgreSQL است.
type PGStore struct {
	pool *pgxpool.Pool
}

var _ ledger.Store = (*PGStore)(nil)

// New یک PGStore روی pool داده‌شده می‌سازد.
func New(pool *pgxpool.Pool) (*PGStore, error) {
	if pool == nil {
		return nil, errors.New("ledgerstore: nil pool")
	}
	return &PGStore{pool: pool}, nil
}

// CreateAccount حساب را همراه با رکورد audit در یک تراکنش درج می‌کند.
func (s *PGStore) CreateAccount(ctx context.Context, account ledger.Account, audit ledger.AuditLog) (ledger.Account, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ledger.Account{}, fmt.Errorf("ledgerstore: begin create account: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id := account.ID
	if id == uuid.Nil {
		id = uuid.New()
	}

	created, err := scanAccount(tx.QueryRow(ctx, queryCreateAccount, id, account.Code, account.Name, string(account.Type)))
	if err != nil {
		return ledger.Account{}, mapAccountError("create account", err)
	}

	if audit.EntityID == "" {
		audit.EntityID = created.ID.String()
	}
	if err := insertAudit(ctx, tx, audit); err != nil {
		return ledger.Account{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.Account{}, fmt.Errorf("ledgerstore: commit create account: %w", err)
	}
	return created, nil
}

// GetAccount حساب با شناسه داده‌شده را برمی‌گرداند یا خطای دامنه NotFound
// می‌دهد.
func (s *PGStore) GetAccount(ctx context.Context, id uuid.UUID) (ledger.Account, error) {
	account, err := scanAccount(s.pool.QueryRow(ctx, queryGetAccount, id))
	if err != nil {
		return ledger.Account{}, mapAccountError("get account", err)
	}
	return account, nil
}

// ListAccounts حساب‌ها را مرتب بر اساس code و با صفحه‌بندی داده‌شده برمی‌گرداند.
func (s *PGStore) ListAccounts(ctx context.Context, input ledger.ListAccountsInput) ([]ledger.Account, error) {
	limit := input.Limit
	if limit <= 0 {
		limit = ledger.DefaultListLimit
	}
	if limit > ledger.MaxListLimit {
		limit = ledger.MaxListLimit
	}
	offset := input.Offset
	if offset < 0 {
		offset = 0
	}

	rows, err := s.pool.Query(ctx, queryListAccounts, input.IncludeInactive, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("ledgerstore: list accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]ledger.Account, 0)
	for rows.Next() {
		account, err := scanAccount(rows)
		if err != nil {
			return nil, fmt.Errorf("ledgerstore: list accounts: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledgerstore: list accounts: %w", err)
	}
	return accounts, nil
}

// DeactivateAccount حساب را به‌صورت اتمیک غیرفعال می‌کند و audit را در همان
// تراکنش می‌نویسد. اگر حساب از قبل غیرفعال باشد همان حساب را بدون ثبت audit
// تکراری برمی‌گرداند.
func (s *PGStore) DeactivateAccount(ctx context.Context, id uuid.UUID, audit ledger.AuditLog) (ledger.Account, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ledger.Account{}, fmt.Errorf("ledgerstore: begin deactivate account: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := scanAccount(tx.QueryRow(ctx, queryGetAccountForUpdate, id))
	if err != nil {
		return ledger.Account{}, mapAccountError("get account for deactivate", err)
	}
	if !current.IsActive {
		return current, nil
	}

	updated, err := scanAccount(tx.QueryRow(ctx, queryDeactivateAccount, id))
	if err != nil {
		return ledger.Account{}, mapAccountError("deactivate account", err)
	}
	if audit.EntityID == "" {
		audit.EntityID = updated.ID.String()
	}
	if err := insertAudit(ctx, tx, audit); err != nil {
		return ledger.Account{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.Account{}, fmt.Errorf("ledgerstore: commit deactivate account: %w", err)
	}
	return updated, nil
}

// IsPeriodLocked بررسی می‌کند که دوره مالی داده‌شده قفل شده باشد.
func (s *PGStore) IsPeriodLocked(ctx context.Context, period string) (bool, error) {
	var locked bool
	if err := s.pool.QueryRow(ctx, queryIsPeriodLocked, period).Scan(&locked); err != nil {
		return false, fmt.Errorf("ledgerstore: check period lock: %w", err)
	}
	return locked, nil
}

// GetJournalByIdempotencyKey سند ثبت‌شده با کلید idempotency داده‌شده را
// برمی‌گرداند. اگر کلیدی وجود نداشته باشد found=false برگردانده می‌شود.
func (s *PGStore) GetJournalByIdempotencyKey(ctx context.Context, key string) (ledger.Journal, bool, error) {
	journal, err := scanJournal(s.pool.QueryRow(ctx, queryGetJournalByIdempotencyKey, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Journal{}, false, nil
	}
	if err != nil {
		return ledger.Journal{}, false, fmt.Errorf("ledgerstore: get journal by idempotency key: %w", err)
	}
	lines, err := listJournalLines(ctx, s.pool, journal.ID)
	if err != nil {
		return ledger.Journal{}, false, err
	}
	journal.Lines = lines
	return journal, true, nil
}

// PostJournal هدر سند، سطرها و audit را در یک تراکنش درج می‌کند. شماره سند از
// identity دیتابیس با RETURNING خوانده می‌شود. در صورت تعارض unique روی کلید
// idempotency (race)، سند قبلی خوانده و با replay=true برگردانده می‌شود.
func (s *PGStore) PostJournal(ctx context.Context, journal ledger.Journal, audit ledger.AuditLog) (ledger.Journal, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ledger.Journal{}, false, fmt.Errorf("ledgerstore: begin post journal: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id := journal.ID
	if id == uuid.Nil {
		id = uuid.New()
	}
	var idempotencyKey *string
	if journal.IdempotencyKey != "" {
		key := journal.IdempotencyKey
		idempotencyKey = &key
	}

	created, err := scanJournal(tx.QueryRow(
		ctx,
		queryInsertJournal,
		id,
		journal.PostingDate,
		journal.Description,
		journal.Currency,
		journal.TotalDebitMinor,
		journal.TotalCreditMinor,
		idempotencyKey,
		journal.ReversalOfID,
	))
	if err != nil {
		resolved, replay, handled, conflictErr := s.resolveJournalUniqueViolation(ctx, tx, journal, err)
		if handled {
			return resolved, replay, conflictErr
		}
		return ledger.Journal{}, false, fmt.Errorf("ledgerstore: insert journal: %w", err)
	}

	lines := make([]ledger.JournalLine, 0, len(journal.Lines))
	for i, line := range journal.Lines {
		lineID := line.ID
		if lineID == uuid.Nil {
			lineID = uuid.New()
		}
		lineNo := line.LineNo
		if lineNo <= 0 {
			lineNo = i + 1
		}
		if _, err := tx.Exec(
			ctx,
			queryInsertJournalLine,
			lineID,
			created.ID,
			lineNo,
			line.AccountID,
			string(line.Side),
			line.AmountMinor,
			line.Description,
		); err != nil {
			return ledger.Journal{}, false, fmt.Errorf("ledgerstore: insert journal line: %w", err)
		}
		line.ID = lineID
		line.LineNo = lineNo
		lines = append(lines, line)
	}

	if audit.EntityID == "" {
		audit.EntityID = created.ID.String()
	}
	if audit.Metadata == nil {
		audit.Metadata = map[string]any{}
	}
	audit.Metadata["number"] = created.Number
	if err := insertAudit(ctx, tx, audit); err != nil {
		return ledger.Journal{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.Journal{}, false, fmt.Errorf("ledgerstore: commit post journal: %w", err)
	}
	created.Lines = lines
	return created, false, nil
}

// GetJournalByReversalOfID سند برگشتی ثبت‌شده برای سند هدف را برمی‌گرداند.
func (s *PGStore) GetJournalByReversalOfID(ctx context.Context, journalID uuid.UUID) (ledger.Journal, bool, error) {
	journal, err := scanJournal(s.pool.QueryRow(ctx, queryGetJournalByReversalOfID, journalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Journal{}, false, nil
	}
	if err != nil {
		return ledger.Journal{}, false, fmt.Errorf("ledgerstore: get journal by reversal_of_id: %w", err)
	}
	lines, err := listJournalLines(ctx, s.pool, journal.ID)
	if err != nil {
		return ledger.Journal{}, false, err
	}
	journal.Lines = lines
	return journal, true, nil
}

// LockPeriod دوره مالی را به‌صورت idempotent قفل می‌کند. فقط در صورت ایجاد
// قفل جدید، audit در همان تراکنش ثبت می‌شود.
func (s *PGStore) LockPeriod(ctx context.Context, period string, audit ledger.AuditLog) (ledger.PeriodLock, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ledger.PeriodLock{}, fmt.Errorf("ledgerstore: begin lock period: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	lock, err := scanPeriodLock(tx.QueryRow(ctx, queryInsertPeriodLock, period))
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := scanPeriodLock(tx.QueryRow(ctx, queryGetPeriodLock, period))
		if getErr != nil {
			return ledger.PeriodLock{}, fmt.Errorf("ledgerstore: get existing period lock: %w", getErr)
		}
		return existing, nil
	}
	if err != nil {
		return ledger.PeriodLock{}, fmt.Errorf("ledgerstore: insert period lock: %w", err)
	}

	if audit.EntityID == "" {
		audit.EntityID = lock.Period
	}
	if audit.Metadata == nil {
		audit.Metadata = map[string]any{}
	}
	audit.Metadata["period"] = lock.Period
	if err := insertAudit(ctx, tx, audit); err != nil {
		return ledger.PeriodLock{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.PeriodLock{}, fmt.Errorf("ledgerstore: commit lock period: %w", err)
	}
	return lock, nil
}

// ListPeriodLocks همه قفل‌های دوره را مرتب بر اساس period صعودی برمی‌گرداند.
func (s *PGStore) ListPeriodLocks(ctx context.Context) ([]ledger.PeriodLock, error) {
	rows, err := s.pool.Query(ctx, queryListPeriodLocks)
	if err != nil {
		return nil, fmt.Errorf("ledgerstore: list period locks: %w", err)
	}
	defer rows.Close()

	locks := make([]ledger.PeriodLock, 0)
	for rows.Next() {
		lock, err := scanPeriodLock(rows)
		if err != nil {
			return nil, fmt.Errorf("ledgerstore: list period locks: %w", err)
		}
		locks = append(locks, lock)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledgerstore: list period locks: %w", err)
	}
	return locks, nil
}

// GetJournal سند با شناسه داده‌شده را همراه با سطرهایش برمی‌گرداند یا خطای
// دامنه NotFound می‌دهد.
func (s *PGStore) GetJournal(ctx context.Context, id uuid.UUID) (ledger.Journal, error) {
	journal, err := scanJournal(s.pool.QueryRow(ctx, queryGetJournal, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ledger.Journal{}, ledger.NotFound(ledger.ReasonNotFound, "journal not found")
		}
		return ledger.Journal{}, fmt.Errorf("ledgerstore: get journal: %w", err)
	}
	lines, err := listJournalLines(ctx, s.pool, journal.ID)
	if err != nil {
		return ledger.Journal{}, err
	}
	journal.Lines = lines
	return journal, nil
}

// ListJournals اسناد را مرتب بر اساس number DESC همراه با سطرهایشان برمی‌گرداند.
func (s *PGStore) ListJournals(ctx context.Context, input ledger.ListJournalsInput) ([]ledger.Journal, error) {
	limit := input.Limit
	if limit <= 0 {
		limit = ledger.DefaultJournalListLimit
	}
	if limit > ledger.MaxJournalListLimit {
		limit = ledger.MaxJournalListLimit
	}
	offset := input.Offset
	if offset < 0 {
		offset = 0
	}
	var fromDate, toDate any
	if input.FromDate != "" {
		fromDate = input.FromDate
	}
	if input.ToDate != "" {
		toDate = input.ToDate
	}

	rows, err := s.pool.Query(ctx, queryListJournals, fromDate, toDate, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("ledgerstore: list journals: %w", err)
	}
	journals := make([]ledger.Journal, 0)
	for rows.Next() {
		journal, err := scanJournal(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("ledgerstore: list journals: %w", err)
		}
		journals = append(journals, journal)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("ledgerstore: list journals: %w", err)
	}
	rows.Close()

	for i := range journals {
		lines, err := listJournalLines(ctx, s.pool, journals[i].ID)
		if err != nil {
			return nil, err
		}
		journals[i].Lines = lines
	}
	return journals, nil
}

// GetTrialBalance جمع بدهکار و بستانکار هر حساب را از سطرهای اسناد با
// posting_date حداکثر تا تاریخ داده‌شده (یا همه اسناد اگر خالی باشد) محاسبه
// می‌کند و مرتب بر اساس کد حساب برمی‌گرداند.
func (s *PGStore) GetTrialBalance(ctx context.Context, asOfDate string) ([]ledger.TrialBalanceRow, error) {
	var asOf any
	if asOfDate != "" {
		asOf = asOfDate
	}

	rows, err := s.pool.Query(ctx, queryTrialBalance, asOf)
	if err != nil {
		return nil, fmt.Errorf("ledgerstore: get trial balance: %w", err)
	}
	defer rows.Close()

	out := make([]ledger.TrialBalanceRow, 0)
	for rows.Next() {
		row, err := scanTrialBalanceRow(rows)
		if err != nil {
			return nil, fmt.Errorf("ledgerstore: get trial balance: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledgerstore: get trial balance: %w", err)
	}
	return out, nil
}

// GetAccountLedger مانده قبل از from_date و سطرهای حساب را در بازه تاریخ
// داده‌شده مرتب بر اساس posting_date، شماره سند و شماره سطر برمی‌گرداند.
func (s *PGStore) GetAccountLedger(ctx context.Context, query ledger.AccountLedgerQuery) (ledger.AccountLedgerData, error) {
	var opening int64
	if query.FromDate != "" {
		if err := s.pool.QueryRow(
			ctx,
			queryAccountOpeningBalance,
			query.AccountID,
			query.FromDate,
		).Scan(&opening); err != nil {
			return ledger.AccountLedgerData{}, fmt.Errorf("ledgerstore: get account opening balance: %w", err)
		}
	}

	var fromDate, toDate any
	if query.FromDate != "" {
		fromDate = query.FromDate
	}
	if query.ToDate != "" {
		toDate = query.ToDate
	}

	rows, err := s.pool.Query(ctx, queryAccountLedger, query.AccountID, fromDate, toDate)
	if err != nil {
		return ledger.AccountLedgerData{}, fmt.Errorf("ledgerstore: get account ledger: %w", err)
	}
	defer rows.Close()

	entries := make([]ledger.AccountLedgerEntry, 0)
	for rows.Next() {
		entry, err := scanAccountLedgerEntry(rows)
		if err != nil {
			return ledger.AccountLedgerData{}, fmt.Errorf("ledgerstore: get account ledger: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return ledger.AccountLedgerData{}, fmt.Errorf("ledgerstore: get account ledger: %w", err)
	}
	return ledger.AccountLedgerData{
		Entries:             entries,
		OpeningBalanceMinor: opening,
	}, nil
}

func listJournalLines(ctx context.Context, q querier, journalID uuid.UUID) ([]ledger.JournalLine, error) {
	rows, err := q.Query(ctx, queryJournalLines, journalID)
	if err != nil {
		return nil, fmt.Errorf("ledgerstore: list journal lines: %w", err)
	}
	defer rows.Close()

	lines := make([]ledger.JournalLine, 0)
	for rows.Next() {
		line, err := scanJournalLine(rows)
		if err != nil {
			return nil, fmt.Errorf("ledgerstore: list journal lines: %w", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledgerstore: list journal lines: %w", err)
	}
	return lines, nil
}

func scanJournal(row interface{ Scan(dest ...any) error }) (ledger.Journal, error) {
	var (
		journal        ledger.Journal
		postingDate    time.Time
		idempotencyKey sql.NullString
		reversalOfID   uuid.NullUUID
	)
	if err := row.Scan(
		&journal.ID,
		&journal.Number,
		&postingDate,
		&journal.Description,
		&journal.Currency,
		&journal.TotalDebitMinor,
		&journal.TotalCreditMinor,
		&idempotencyKey,
		&reversalOfID,
		&journal.CreatedAt,
	); err != nil {
		return ledger.Journal{}, err
	}
	journal.PostingDate = postingDate
	if idempotencyKey.Valid {
		journal.IdempotencyKey = idempotencyKey.String
	}
	if reversalOfID.Valid {
		reversalID := reversalOfID.UUID
		journal.ReversalOfID = &reversalID
	}
	return journal, nil
}

func scanTrialBalanceRow(row interface{ Scan(dest ...any) error }) (ledger.TrialBalanceRow, error) {
	var (
		item ledger.TrialBalanceRow
		typ  string
	)
	if err := row.Scan(
		&item.AccountID,
		&item.AccountCode,
		&item.AccountName,
		&typ,
		&item.DebitMinor,
		&item.CreditMinor,
	); err != nil {
		return ledger.TrialBalanceRow{}, err
	}
	item.AccountType = ledger.AccountType(typ)
	item.BalanceMinor = item.DebitMinor - item.CreditMinor
	return item, nil
}

func scanAccountLedgerEntry(row interface{ Scan(dest ...any) error }) (ledger.AccountLedgerEntry, error) {
	var (
		entry ledger.AccountLedgerEntry
		side  string
	)
	if err := row.Scan(
		&entry.JournalID,
		&entry.JournalNumber,
		&entry.PostingDate,
		&entry.JournalDescription,
		&entry.LineDescription,
		&side,
		&entry.AmountMinor,
	); err != nil {
		return ledger.AccountLedgerEntry{}, err
	}
	entry.Side = ledger.EntrySide(side)
	return entry, nil
}

func scanJournalLine(row interface{ Scan(dest ...any) error }) (ledger.JournalLine, error) {
	var (
		line ledger.JournalLine
		side string
	)
	if err := row.Scan(
		&line.ID,
		&line.LineNo,
		&line.AccountID,
		&side,
		&line.AmountMinor,
		&line.Description,
	); err != nil {
		return ledger.JournalLine{}, err
	}
	line.Side = ledger.EntrySide(side)
	return line, nil
}

func (s *PGStore) resolveJournalUniqueViolation(
	ctx context.Context,
	tx pgx.Tx,
	journal ledger.Journal,
	err error,
) (ledger.Journal, bool, bool, error) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != uniqueViolationCode {
		return ledger.Journal{}, false, false, nil
	}

	switch pgErr.ConstraintName {
	case journalIdempotencyKeyIndex:
		if journal.IdempotencyKey == "" {
			return ledger.Journal{}, false, false, nil
		}
		_ = tx.Rollback(ctx)
		existing, found, lookupErr := s.GetJournalByIdempotencyKey(ctx, journal.IdempotencyKey)
		if lookupErr != nil {
			return ledger.Journal{}, false, true, lookupErr
		}
		if !found {
			return ledger.Journal{}, false, true, ledger.Conflict(ledger.ReasonIdempotencyKeyConflict, "idempotency key already used")
		}
		if journal.ReversalOfID != nil &&
			(existing.ReversalOfID == nil || *existing.ReversalOfID != *journal.ReversalOfID) {
			return ledger.Journal{}, false, true, ledger.Conflict(ledger.ReasonIdempotencyKeyConflict, "idempotency key already used")
		}
		return existing, true, true, nil

	case journalReversalOfIDConstraint:
		if journal.ReversalOfID == nil {
			return ledger.Journal{}, false, false, nil
		}
		_ = tx.Rollback(ctx)
		if journal.IdempotencyKey != "" {
			existing, found, lookupErr := s.GetJournalByIdempotencyKey(ctx, journal.IdempotencyKey)
			if lookupErr != nil {
				return ledger.Journal{}, false, true, lookupErr
			}
			if found {
				if existing.ReversalOfID != nil && *existing.ReversalOfID == *journal.ReversalOfID {
					return existing, true, true, nil
				}
				return ledger.Journal{}, false, true, ledger.Conflict(ledger.ReasonIdempotencyKeyConflict, "idempotency key already used")
			}
		}
		_, reversed, lookupErr := s.GetJournalByReversalOfID(ctx, *journal.ReversalOfID)
		if lookupErr != nil {
			return ledger.Journal{}, false, true, lookupErr
		}
		if reversed {
			return ledger.Journal{}, false, true, ledger.FailedPrecondition(ledger.ReasonJournalAlreadyReversed, "journal already reversed")
		}
		return ledger.Journal{}, false, false, nil

	default:
		return ledger.Journal{}, false, false, nil
	}
}

func scanPeriodLock(row interface{ Scan(dest ...any) error }) (ledger.PeriodLock, error) {
	var lock ledger.PeriodLock
	if err := row.Scan(&lock.Period, &lock.LockedAt); err != nil {
		return ledger.PeriodLock{}, err
	}
	return lock, nil
}

func scanAccount(row interface{ Scan(dest ...any) error }) (ledger.Account, error) {
	var (
		account ledger.Account
		typ     string
	)
	if err := row.Scan(
		&account.ID,
		&account.Code,
		&account.Name,
		&typ,
		&account.IsActive,
		&account.CreatedAt,
		&account.UpdatedAt,
	); err != nil {
		return ledger.Account{}, err
	}
	account.Type = ledger.AccountType(typ)
	return account, nil
}

func insertAudit(ctx context.Context, tx pgx.Tx, audit ledger.AuditLog) error {
	metadata := audit.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("ledgerstore: marshal audit metadata: %w", err)
	}
	actorID := audit.ActorID
	if actorID == "" {
		actorID = "system"
	}
	if _, err := tx.Exec(ctx, queryInsertAudit, actorID, audit.Action, audit.EntityType, audit.EntityID, string(raw)); err != nil {
		return fmt.Errorf("ledgerstore: insert audit log: %w", err)
	}
	return nil
}

func mapAccountError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.NotFound(ledger.ReasonAccountNotFound, "account not found")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
		return ledger.AlreadyExists(ledger.ReasonAccountCodeExists, "account code already exists")
	}
	return fmt.Errorf("ledgerstore: %s: %w", op, err)
}
