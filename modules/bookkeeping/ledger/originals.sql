CREATE TABLE bk_original (
    ledger_id text NOT NULL,
    material_id text NOT NULL,
    body bytea NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes = octet_length(body)),
    sha256 text NOT NULL CHECK (sha256 ~ '^[a-f0-9]{64}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ledger_id, material_id),
    FOREIGN KEY (ledger_id, material_id) REFERENCES bk_material(ledger_id, id) ON DELETE CASCADE
);
CREATE INDEX bk_original_created ON bk_original(ledger_id, created_at DESC, material_id);
