-- 007: optional sections inside a class (Class 5-A, 5-B).
CREATE TABLE sections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_id INTEGER NOT NULL REFERENCES classes(id),
    name TEXT NOT NULL,               -- "A", "B", ...
    UNIQUE (class_id, name)
);

ALTER TABLE students ADD COLUMN section_id INTEGER REFERENCES sections(id);
