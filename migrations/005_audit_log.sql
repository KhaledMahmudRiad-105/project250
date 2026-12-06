-- 005: audit trail of who created, edited or deleted what, and when.
CREATE TABLE audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER,              -- NULL for actions done before login existed / by the system
    username TEXT NOT NULL DEFAULT 'system',
    action TEXT NOT NULL,         -- create, update, delete, assign, ...
    entity TEXT NOT NULL,         -- student, teacher, ...
    entity_id INTEGER,
    details TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_audit_created ON audit_log(created_at);
