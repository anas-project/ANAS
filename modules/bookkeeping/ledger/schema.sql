CREATE TABLE bk_ledger (
    id text PRIMARY KEY,
    issuer text NOT NULL,
    subject text NOT NULL,
    UNIQUE (issuer, subject)
);
CREATE TABLE bk_material (
    ledger_id text NOT NULL REFERENCES bk_ledger(id),
    id text NOT NULL,
    metadata jsonb NOT NULL,
    PRIMARY KEY (ledger_id, id)
);
CREATE TABLE bk_transaction (
    ledger_id text NOT NULL REFERENCES bk_ledger(id),
    id text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('expense','income','refund','transfer','credit_card_repayment')),
    description text NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    PRIMARY KEY (ledger_id, id)
);
CREATE TABLE bk_fund (
    ledger_id text NOT NULL,
    transaction_id text NOT NULL,
    id text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('payment','receipt','refund')),
    amount numeric NOT NULL CHECK (amount >= 0 AND amount <> 'NaN'::numeric AND amount <> 'Infinity'::numeric),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3,12}$'),
    occurred_on date,
    booked_on date,
    PRIMARY KEY (ledger_id, transaction_id, id),
    FOREIGN KEY (ledger_id, transaction_id) REFERENCES bk_transaction(ledger_id, id) ON DELETE CASCADE
);
CREATE TABLE bk_evidence (
    ledger_id text NOT NULL,
    transaction_id text NOT NULL,
    id text NOT NULL,
    category text NOT NULL CHECK (category IN ('shopping','payment','bank','receipt','invoice')),
    fund_id text,
    material_id text NOT NULL,
    locator text NOT NULL,
    fields jsonb NOT NULL,
    PRIMARY KEY (ledger_id, transaction_id, id),
    FOREIGN KEY (ledger_id, transaction_id) REFERENCES bk_transaction(ledger_id, id) ON DELETE CASCADE,
    FOREIGN KEY (ledger_id, transaction_id, fund_id) REFERENCES bk_fund(ledger_id, transaction_id, id),
    FOREIGN KEY (ledger_id, material_id) REFERENCES bk_material(ledger_id, id)
);
CREATE TABLE bk_attachment (
    ledger_id text NOT NULL,
    transaction_id text NOT NULL,
    evidence_id text NOT NULL,
    material_id text NOT NULL,
    PRIMARY KEY (ledger_id, transaction_id, evidence_id, material_id),
    FOREIGN KEY (ledger_id, transaction_id, evidence_id) REFERENCES bk_evidence(ledger_id, transaction_id, id) ON DELETE CASCADE,
    FOREIGN KEY (ledger_id, material_id) REFERENCES bk_material(ledger_id, id)
);
CREATE TABLE bk_flow (
    state_hash text PRIMARY KEY,
    browser_hash text NOT NULL,
    nonce text NOT NULL,
    verifier text NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE TABLE bk_session (
    token_hash text PRIMARY KEY,
    ledger_id text NOT NULL REFERENCES bk_ledger(id),
    sid text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    authenticated_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE TABLE bk_logout (
    issuer text NOT NULL,
    jti text NOT NULL,
    subject text NOT NULL,
    sid text NOT NULL,
    issued_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (issuer, jti)
);
