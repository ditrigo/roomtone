CREATE TABLE session_endings (
    hash BLOB PRIMARY KEY,
    reason TEXT NOT NULL CHECK (reason IN ('session_expired', 'session_revoked', 'account_disabled', 'signed_out')),
    retained_until INTEGER NOT NULL
) STRICT;

CREATE INDEX session_endings_expiration ON session_endings(retained_until);
