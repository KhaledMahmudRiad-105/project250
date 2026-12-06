-- 015: school calendar (holidays, exams, events).
CREATE TABLE events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    event_date TEXT NOT NULL,
    end_date TEXT,                        -- for holidays that last several days
    kind TEXT NOT NULL CHECK (kind IN ('holiday', 'exam', 'event')),
    description TEXT NOT NULL DEFAULT '',
    created_by INTEGER REFERENCES users(id),
    CHECK (end_date IS NULL OR end_date >= event_date)
);
CREATE INDEX idx_events_date ON events(event_date);
