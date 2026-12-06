package store

// ClassDay is one class's attendance on one date.
type ClassDay struct {
	ClassID   int64
	ClassName string
	Students  int
	Marked    int
	Attended  int // present + late
	Absent    int
}

// Percent of marked students who attended.
func (c ClassDay) Percent() float64 {
	if c.Marked == 0 {
		return 0
	}
	return 100 * float64(c.Attended) / float64(c.Marked)
}

// Taken reports whether every student of the class has been marked.
func (c ClassDay) Taken() bool { return c.Students > 0 && c.Marked >= c.Students }

// AttendanceOn returns one row per class for a date (classIDs nil = every class).
func (s *Store) AttendanceOn(date string, classIDs []int64) ([]ClassDay, error) {
	rows, err := s.DB.Query(`
		SELECT c.id, c.name,
		       (SELECT COUNT(*) FROM students st WHERE st.class_id = c.id),
		       COUNT(a.id),
		       COALESCE(SUM(a.status IN ('present', 'late')), 0),
		       COALESCE(SUM(a.status = 'absent'), 0)
		FROM classes c
		LEFT JOIN students st ON st.class_id = c.id
		LEFT JOIN attendance a ON a.student_id = st.id AND a.attendance_date = ?
		GROUP BY c.id ORDER BY c.id`, date)
	list, err := collect(rows, err, func(r scanner) (ClassDay, error) {
		var d ClassDay
		err := r.Scan(&d.ClassID, &d.ClassName, &d.Students, &d.Marked, &d.Attended, &d.Absent)
		return d, err
	})
	if err != nil || classIDs == nil {
		return list, err
	}
	return filterByClass(list, classIDs, func(d ClassDay) int64 { return d.ClassID }), nil
}

// ExamClassIDs lists the classes that have papers in an exam.
func (s *Store) ExamClassIDs(examID int64) ([]int64, error) {
	rows, err := s.DB.Query("SELECT DISTINCT class_id FROM exam_papers WHERE exam_id = ? ORDER BY class_id", examID)
	return collect(rows, err, func(r scanner) (int64, error) {
		var id int64
		err := r.Scan(&id)
		return id, err
	})
}
