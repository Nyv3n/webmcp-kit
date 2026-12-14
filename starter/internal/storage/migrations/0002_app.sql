-- The app's own tables, after the kit's reference schema (0001). Add new migrations as 0003_*.sql, ...
-- Script credentials issued through the device grant (kind "script", shown once, stored as a hash).
CREATE TABLE script_credential (
    hash       BLOB    PRIMARY KEY CHECK (length(hash) = 32),
    account_id INTEGER NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    hint       TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE INDEX script_credential_account ON script_credential (account_id);
