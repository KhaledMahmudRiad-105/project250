-- 011: exams with papers (class + subject + full/pass marks), grading scale,
-- report remarks and publishing.

ALTER TABLE exams ADD COLUMN published INTEGER NOT NULL DEFAULT 0;

-- One paper = one subject of one class in an exam.
CREATE TABLE exam_papers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    exam_id INTEGER NOT NULL REFERENCES exams(id),
    class_id INTEGER NOT NULL REFERENCES classes(id),
    subject_id INTEGER NOT NULL REFERENCES subjects(id),
    full_marks REAL NOT NULL CHECK (full_marks > 0),
    pass_marks REAL NOT NULL CHECK (pass_marks >= 0 AND pass_marks <= full_marks),
    UNIQUE (exam_id, class_id, subject_id)
);

-- Admin-defined grade table: a percentage at or above min_percent earns the grade.
CREATE TABLE grades (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    min_percent REAL NOT NULL UNIQUE CHECK (min_percent >= 0 AND min_percent <= 100),
    grade TEXT NOT NULL UNIQUE,
    gpa REAL NOT NULL CHECK (gpa >= 0 AND gpa <= 5)
);
INSERT INTO grades (min_percent, grade, gpa) VALUES
    (80, 'A+', 5.0), (70, 'A', 4.0), (60, 'A-', 3.5), (50, 'B', 3.0),
    (40, 'C', 2.0), (33, 'D', 1.0), (0, 'F', 0.0);

-- Teacher / report-card remarks per student per exam.
CREATE TABLE report_remarks (
    exam_id INTEGER NOT NULL REFERENCES exams(id),
    student_id INTEGER NOT NULL REFERENCES students(id),
    remark TEXT NOT NULL,
    written_by INTEGER REFERENCES users(id),
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (exam_id, student_id)
);
