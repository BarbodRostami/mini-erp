// Package ledgerstore پیاده‌سازی PostgreSQL برای Store حسابداری ledger را با
// pgx فراهم می‌کند.
package ledgerstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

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

	uniqueViolationCode = "23505"
)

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
