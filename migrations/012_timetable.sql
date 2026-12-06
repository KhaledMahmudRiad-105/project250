-- 012: weekly timetable. day: 0 = Sunday ... 6 = Saturday; period 1..8.
-- The two UNIQUE rules make double-booking impossible:
--   a class has one lesson per period, and a teacher is in one place per period.
CREATE TABLE timetable (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_id INTEGER NOT NULL REFERENCES classes(id),
    day INTEGER NOT NULL CHECK (day BETWEEN 0 AND 6),
    period INTEGER NOT NULL CHECK (period BETWEEN 1 AND 8),
    subject_id INTEGER NOT NULL REFERENCES subjects(id),
    teacher_id INTEGER NOT NULL REFERENCES teachers(id),
    room TEXT,
    UNIQUE (class_id, day, period),
    UNIQUE (teacher_id, day, period),
    FOREIGN KEY (teacher_id, subject_id) REFERENCES teacher_subjects(teacher_id, subject_id)
);
