-- 004: marks.subject was free text. Replace it with subject_id REFERENCES subjects(id).
-- Existing rows (0 at the time of writing) are converted by matching the subject
-- name; rows whose subject name does not exist are kept in marks_unmatched.

CREATE TABLE marks_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id INTEGER NOT NULL,
    exam_id INTEGER NOT NULL,
    subject_id INTEGER NOT NULL,
    score REAL NOT NULL CHECK (score >= 0),
    max_score REAL NOT NULL CHECK (max_score > 0 AND score <= max_score),
    FOREIGN KEY (student_id) REFERENCES students(id),
    FOREIGN KEY (exam_id) REFERENCES exams(id),
    FOREIGN KEY (subject_id) REFERENCES subjects(id),
    UNIQUE (student_id, exam_id, subject_id)
);

INSERT INTO marks_new (id, student_id, exam_id, subject_id, score, max_score)
SELECT m.id, m.student_id, m.exam_id, s.id, m.score, m.max_score
FROM marks m
JOIN subjects s ON s.name = m.subject;

CREATE TABLE marks_unmatched AS
SELECT * FROM marks
WHERE subject NOT IN (SELECT name FROM subjects);

DROP TABLE marks;
ALTER TABLE marks_new RENAME TO marks;
CREATE INDEX idx_marks_exam ON marks(exam_id, subject_id);
