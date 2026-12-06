-- 006: login accounts and sessions.

-- Parents (details and linking to children come with the Parents feature).
CREATE TABLE parents (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    phone TEXT,
    email TEXT,
    address TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT NOT NULL UNIQUE COLLATE NOCASE,
    password_hash TEXT NOT NULL,                 -- bcrypt
    role TEXT NOT NULL CHECK (role IN ('admin', 'teacher', 'student', 'parent')),
    teacher_id INTEGER UNIQUE REFERENCES teachers(id),
    student_id INTEGER UNIQUE REFERENCES students(id),
    parent_id INTEGER UNIQUE REFERENCES parents(id),
    active INTEGER NOT NULL DEFAULT 1,
    must_change_password INTEGER NOT NULL DEFAULT 1,
    failed_logins INTEGER NOT NULL DEFAULT 0,
    locked_until TEXT,                           -- UTC 'YYYY-MM-DD HH:MM:SS'
    last_login_at TEXT,
    previous_login_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- a teacher account points to a teacher, a student account to a student, etc.
    CHECK ((role = 'teacher') = (teacher_id IS NOT NULL)),
    CHECK ((role = 'student') = (student_id IS NOT NULL)),
    CHECK ((role = 'parent') = (parent_id IS NOT NULL))
);

-- The cookie holds a random token; only its HMAC (keyed with SESSION_SECRET) is stored,
-- so a copy of the database cannot be used to log in.
CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
