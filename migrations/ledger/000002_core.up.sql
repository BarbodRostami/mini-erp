CREATE TABLE ledger.accounts (
    id UUID PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('asset', 'liability', 'equity', 'income', 'expense')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ledger.journals (
    id UUID PRIMARY KEY,
    number BIGINT GENERATED ALWAYS AS IDENTITY UNIQUE NOT NULL,
    posting_date DATE NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    currency TEXT NOT NULL,
    total_debit_minor BIGINT NOT NULL,
    total_credit_minor BIGINT NOT NULL,
    idempotency_key TEXT NULL,
    reversal_of_id UUID NULL UNIQUE REFERENCES ledger.journals (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (total_debit_minor > 0 AND total_debit_minor = total_credit_minor)
);

CREATE UNIQUE INDEX journals_idempotency_key_uidx
    ON ledger.journals (idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE TABLE ledger.journal_lines (
    id UUID PRIMARY KEY,
    journal_id UUID NOT NULL REFERENCES ledger.journals (id),
    line_no INT NOT NULL,
    account_id UUID NOT NULL REFERENCES ledger.accounts (id),
    side TEXT NOT NULL CHECK (side IN ('debit', 'credit')),
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (journal_id, line_no)
);

CREATE INDEX journal_lines_journal_id_idx ON ledger.journal_lines (journal_id);
CREATE INDEX journal_lines_account_id_idx ON ledger.journal_lines (account_id);

CREATE TABLE ledger.period_locks (
    period TEXT PRIMARY KEY CHECK (period ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    locked_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ledger.audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id TEXT NOT NULL DEFAULT 'system',
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX audit_logs_entity_idx ON ledger.audit_logs (entity_type, entity_id);
