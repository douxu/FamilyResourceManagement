-- Inventory items. Dates are stored as RFC3339 strings so the schema stays
-- portable and easy to inspect with the sqlite3 CLI.
CREATE TABLE IF NOT EXISTS items (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    category        TEXT NOT NULL DEFAULT '',
    location        TEXT NOT NULL DEFAULT '',
    quantity_amount REAL NOT NULL DEFAULT 0 CHECK (quantity_amount >= 0),
    quantity_unit   TEXT NOT NULL DEFAULT '',
    expiry_date     TEXT,
    purchased_at    TEXT,
    notes           TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_items_name        ON items (name);
CREATE INDEX IF NOT EXISTS idx_items_category    ON items (category);
CREATE INDEX IF NOT EXISTS idx_items_location    ON items (location);
CREATE INDEX IF NOT EXISTS idx_items_expiry_date ON items (expiry_date);
