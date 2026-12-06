-- 014: notices with an audience, pinning and an expiry date.
CREATE TABLE notices (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    audience TEXT NOT NULL CHECK (audience IN ('all', 'teachers', 'students', 'class')),
    class_id INTEGER REFERENCES classes(id),
    pinned INTEGER NOT NULL DEFAULT 0,
    expires_on TEXT,                      -- last day it is shown; NULL = never expires
    posted_by INTEGER REFERENCES users(id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((audience = 'class') = (class_id IS NOT NULL))
);
