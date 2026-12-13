-- webmcp-kit reference schema: accounts, allow-list, sessions, OAuth, device requests and audit.
-- Times are unix milliseconds; secrets are stored only as SHA-256 hashes (32-byte BLOBs).

CREATE TABLE account (
    id               INTEGER PRIMARY KEY,
    issuer           TEXT    NOT NULL,
    subject          TEXT    NOT NULL,
    email            TEXT    NOT NULL UNIQUE CHECK (length(email) BETWEEN 3 AND 254),
    name             TEXT    NOT NULL CHECK (length(name) <= 200),
    admin            INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1)),
    created_at       INTEGER NOT NULL,
    last_login_at    INTEGER,
    disabled_at      INTEGER,
    binding_reset_at INTEGER,
    UNIQUE (issuer, subject)
) STRICT;

CREATE TABLE allowlist_entry (
    email    TEXT    PRIMARY KEY CHECK (length(email) BETWEEN 3 AND 254),
    source   TEXT    NOT NULL,
    added_by TEXT    NOT NULL,
    added_at INTEGER NOT NULL,
    note     TEXT    CHECK (note IS NULL OR length(note) <= 200)
) STRICT;

CREATE TABLE session (
    hash         BLOB    PRIMARY KEY CHECK (length(hash) = 32),
    account_id   INTEGER NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
) STRICT;
CREATE INDEX session_expires ON session (expires_at);
CREATE INDEX session_account ON session (account_id);

CREATE TABLE oauth_client (
    id            TEXT    PRIMARY KEY,
    name          TEXT    NOT NULL CHECK (length(name) <= 100),
    redirect_uris TEXT    NOT NULL,
    static        INTEGER NOT NULL DEFAULT 0 CHECK (static IN (0, 1)),
    created_at    INTEGER NOT NULL,
    last_used_at  INTEGER NOT NULL
) STRICT;
CREATE INDEX oauth_client_last_used ON oauth_client (last_used_at);

CREATE TABLE oauth_code (
    hash         BLOB    PRIMARY KEY CHECK (length(hash) = 32),
    client_id    TEXT    NOT NULL REFERENCES oauth_client (id) ON DELETE CASCADE,
    account_id   INTEGER NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    redirect_uri TEXT    NOT NULL,
    challenge    TEXT    NOT NULL,
    resource     TEXT    NOT NULL,
    scope        TEXT    NOT NULL,
    expires_at   INTEGER NOT NULL
) STRICT;

CREATE TABLE oauth_grant (
    id                 INTEGER PRIMARY KEY,
    client_id          TEXT    NOT NULL REFERENCES oauth_client (id) ON DELETE CASCADE,
    account_id         INTEGER NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    resource           TEXT    NOT NULL,
    scope              TEXT    NOT NULL,
    access_hash        BLOB    UNIQUE CHECK (access_hash IS NULL OR length(access_hash) = 32),
    access_expires_at  INTEGER NOT NULL,
    refresh_hash       BLOB    UNIQUE CHECK (refresh_hash IS NULL OR length(refresh_hash) = 32),
    prev_refresh_hash  BLOB,
    refresh_expires_at INTEGER NOT NULL,
    created_at         INTEGER NOT NULL,
    last_used_at       INTEGER NOT NULL,
    revoked_at         INTEGER
) STRICT;
CREATE INDEX oauth_grant_account ON oauth_grant (account_id);
CREATE INDEX oauth_grant_client ON oauth_grant (client_id);
CREATE INDEX oauth_grant_prev_refresh ON oauth_grant (prev_refresh_hash);

CREATE TABLE oauth_consent (
    client_id  TEXT    NOT NULL REFERENCES oauth_client (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    resource   TEXT    NOT NULL,
    scope      TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (client_id, account_id, resource)
) STRICT;

CREATE TABLE device_request (
    id             INTEGER PRIMARY KEY,
    device_hash    BLOB    NOT NULL UNIQUE CHECK (length(device_hash) = 32),
    user_code      TEXT    NOT NULL,
    client_id      TEXT    NOT NULL REFERENCES oauth_client (id) ON DELETE CASCADE,
    hints          TEXT    NOT NULL CHECK (length(hints) <= 1024),
    status         TEXT    NOT NULL CHECK (status IN ('pending', 'approved', 'denied', 'issued', 'expired', 'cancelled')),
    decision       TEXT,
    approved_by    INTEGER REFERENCES account (id) ON DELETE SET NULL,
    credential_ref TEXT,
    interval_s     INTEGER NOT NULL,
    created_at     INTEGER NOT NULL,
    expires_at     INTEGER NOT NULL,
    last_poll_at   INTEGER
) STRICT;
CREATE UNIQUE INDEX device_request_pending_code ON device_request (user_code) WHERE status = 'pending';
CREATE INDEX device_request_expires ON device_request (expires_at);
CREATE INDEX device_request_approver ON device_request (approved_by);

CREATE TABLE audit_entry (
    id          INTEGER PRIMARY KEY,
    at          INTEGER NOT NULL,
    actor_id    INTEGER,
    actor       TEXT    NOT NULL,
    action      TEXT    NOT NULL,
    target_type TEXT    NOT NULL,
    target      TEXT    NOT NULL,
    outcome     TEXT    NOT NULL CHECK (outcome IN ('ok', 'denied', 'failed')),
    remote_addr TEXT    NOT NULL,
    request_id  TEXT    NOT NULL,
    detail      TEXT    NOT NULL CHECK (length(detail) <= 4096)
) STRICT;
CREATE INDEX audit_entry_at ON audit_entry (at);
CREATE INDEX audit_entry_action ON audit_entry (action, id);
CREATE INDEX audit_entry_outcome ON audit_entry (outcome, id);
CREATE INDEX audit_entry_actor ON audit_entry (actor_id, id);
