-- 010: remember who marked attendance and when.
ALTER TABLE attendance ADD COLUMN recorded_by INTEGER REFERENCES users(id);
ALTER TABLE attendance ADD COLUMN recorded_at TEXT;
CREATE INDEX idx_attendance_student_date ON attendance(student_id, attendance_date);
