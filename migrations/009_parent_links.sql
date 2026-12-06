-- 009: link parents to their children (a child can have several parents).
CREATE TABLE parent_students (
    parent_id INTEGER NOT NULL REFERENCES parents(id),
    student_id INTEGER NOT NULL REFERENCES students(id),
    relation TEXT NOT NULL DEFAULT 'guardian',   -- mother, father, guardian
    PRIMARY KEY (parent_id, student_id)
);
CREATE INDEX idx_parent_students_student ON parent_students(student_id);
