package store

type Class struct {
	ID               int64
	Name             string
	Students         int
	ClassTeacherID   int64
	ClassTeacherName string
}

// ListClasses returns every class with its student count and class teacher.
func (s *Store) ListClasses() ([]Class, error) {
	rows, err := s.DB.Query(`
		SELECT c.id, c.name,
		       (SELECT COUNT(*) FROM students st WHERE st.class_id = c.id),
		       COALESCE(ct.teacher_id, 0), COALESCE(t.name, '')
		FROM classes c
		LEFT JOIN class_teachers ct ON ct.class_id = c.id
		LEFT JOIN teachers t ON t.id = ct.teacher_id
		ORDER BY c.id`)
	return collect(rows, err, func(r scanner) (Class, error) {
		var c Class
		err := r.Scan(&c.ID, &c.Name, &c.Students, &c.ClassTeacherID, &c.ClassTeacherName)
		return c, err
	})
}

// ClassOptions is used by every "Class" dropdown. Classes are never created from free text.
func (s *Store) ClassOptions() ([]Option, error) {
	return s.options("SELECT id, name FROM classes ORDER BY id")
}

func (s *Store) ClassExists(id int64) (bool, error) {
	return s.exists("SELECT COUNT(*) FROM classes WHERE id = ?", id)
}
