-- 002: subjects and every assignment table that used to be created by the
-- one-off programs in cmd/ (dbmigrate, dbphase2migrate, dbmultisubjectmigrate).

CREATE TABLE IF NOT EXISTS subjects (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE
);

-- Which subjects a teacher is qualified to teach.
CREATE TABLE IF NOT EXISTS teacher_subjects (
    teacher_id INTEGER NOT NULL,
    subject_id INTEGER NOT NULL,
    PRIMARY KEY (teacher_id, subject_id),
    FOREIGN KEY (teacher_id) REFERENCES teachers(id),
    FOREIGN KEY (subject_id) REFERENCES subjects(id)
);

-- One head per subject; the head must teach that subject.
CREATE TABLE IF NOT EXISTS subject_heads (
    subject_id INTEGER PRIMARY KEY,
    teacher_id INTEGER NOT NULL UNIQUE,
    FOREIGN KEY (teacher_id, subject_id) REFERENCES teacher_subjects(teacher_id, subject_id)
);

-- Which subjects each class studies.
CREATE TABLE IF NOT EXISTS class_subjects (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_id INTEGER NOT NULL,
    subject_id INTEGER NOT NULL,
    UNIQUE (class_id, subject_id),
    UNIQUE (id, subject_id),
    FOREIGN KEY (class_id) REFERENCES classes(id),
    FOREIGN KEY (subject_id) REFERENCES subjects(id)
);

-- Who teaches a subject in a class. The composite keys guarantee the teacher
-- is qualified for exactly the subject of that class_subject row.
CREATE TABLE IF NOT EXISTS class_subject_teachers (
    class_subject_id INTEGER NOT NULL,
    teacher_id INTEGER NOT NULL,
    subject_id INTEGER NOT NULL,
    PRIMARY KEY (class_subject_id, teacher_id),
    FOREIGN KEY (class_subject_id, subject_id) REFERENCES class_subjects(id, subject_id),
    FOREIGN KEY (teacher_id, subject_id) REFERENCES teacher_subjects(teacher_id, subject_id)
);

-- One class teacher per class, and a teacher leads at most one class.
CREATE TABLE IF NOT EXISTS class_teachers (
    class_id INTEGER PRIMARY KEY,
    teacher_id INTEGER NOT NULL UNIQUE,
    FOREIGN KEY (class_id) REFERENCES classes(id),
    FOREIGN KEY (teacher_id) REFERENCES teachers(id)
);

-- Principal and vice-principal.
CREATE TABLE IF NOT EXISTS school_roles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    role TEXT NOT NULL UNIQUE CHECK (role IN ('principal', 'vice_principal')),
    teacher_id INTEGER NOT NULL UNIQUE,
    FOREIGN KEY (teacher_id) REFERENCES teachers(id)
);
