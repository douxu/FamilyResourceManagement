-- Family ownership, users and API tokens.
--
-- Existing items are assigned to the synthetic "legacy" family so that the
-- migration is lossless. An operator can later claim them with:
--   frmctl bootstrap --family "..." --user "..." --claim-legacy

CREATE TABLE IF NOT EXISTS families (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id         TEXT PRIMARY KEY,
    family_id  TEXT NOT NULL,
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (family_id) REFERENCES families (id)
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id           TEXT PRIMARY KEY,
    family_id    TEXT NOT NULL,
    user_id      TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    token_prefix TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    revoked_at   TEXT,
    FOREIGN KEY (family_id) REFERENCES families (id),
    FOREIGN KEY (user_id) REFERENCES users (id)
);

CREATE INDEX IF NOT EXISTS idx_users_family_id     ON users (family_id);
CREATE INDEX IF NOT EXISTS idx_api_tokens_family_id ON api_tokens (family_id);

INSERT OR IGNORE INTO families (id, name, created_at)
VALUES ('legacy', 'Legacy Household', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

ALTER TABLE items ADD COLUMN family_id TEXT NOT NULL DEFAULT 'legacy';

CREATE INDEX IF NOT EXISTS idx_items_family_name     ON items (family_id, name);
CREATE INDEX IF NOT EXISTS idx_items_family_category ON items (family_id, category);
CREATE INDEX IF NOT EXISTS idx_items_family_location ON items (family_id, location);
CREATE INDEX IF NOT EXISTS idx_items_family_expiry   ON items (family_id, expiry_date);
