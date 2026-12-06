package store

import (
	"database/sql"
	"errors"
)

type Student struct {
	ID         int64
	Name       string
	RollNumber string
	ClassID    int64
	ClassName  string
}

// StudentFilter holds the search box, class dropdown and page number.
type StudentFilter struct {
	Query   string
	ClassID int64
	Page    int
	PerPage int
}

const studentColumns = `
	s.id, s.name, s.roll_number, s.class_id, c.name
	FROM students s
	JOIN classes c ON c.id = s.class_id`

func scanStudent(r scanner) (Student, error) {
	var st Student
	err := r.Scan(&st.ID, &st.Name, &st.RollNumber, &st.ClassID, &st.ClassName)
	return st, err
}

// ListStudents returns one page of students matching the filter.
func (s *Store) ListStudents(f StudentFilter) ([]Student, Page, error) {
	where := " WHERE (? = '' OR s.name LIKE ? OR s.roll_number = ?) AND (? = 0 OR s.class_id = ?)"
	args := []any{f.Query, like(f.Query), f.Query, f.ClassID, f.ClassID}

	page := Page{Number: max(f.Page, 1), PerPage: f.PerPage}
	total, err := s.count("SELECT COUNT(*) FROM students s"+where, args...)
	if err != nil {
		return nil, page, err
	}
	page.Total = total
	if page.Number > page.Pages() {
		page.Number = page.Pages()
	}

	rows, err := s.DB.Query(
		"SELECT"+studentColumns+where+
			" ORDER BY c.id, CAST(s.roll_number AS INTEGER), s.roll_number LIMIT ? OFFSET ?",
		append(args, page.PerPage, page.Offset())...)
	list, err := collect(rows, err, scanStudent)
	return list, page, err
}

// StudentsInClass returns every student of one class ordered by roll number.
func (s *Store) StudentsInClass(classID int64) ([]Student, error) {
	rows, err := s.DB.Query("SELECT"+studentColumns+
		" WHERE s.class_id = ? ORDER BY CAST(s.roll_number AS INTEGER), s.roll_number", classID)
	return collect(rows, err, scanStudent)
}

func (s *Store) GetStudent(id int64) (Student, error) {
	st, err := scanStudent(s.DB.QueryRow("SELECT"+studentColumns+" WHERE s.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

func (s *Store) CreateStudent(st Student) (int64, error) {
	res, err := s.DB.Exec(
		"INSERT INTO students (name, roll_number, class_id) VALUES (?, ?, ?)",
		st.Name, st.RollNumber, st.ClassID)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateStudent(st Student) error {
	return checkAffected(s.DB.Exec(
		"UPDATE students SET name = ?, roll_number = ?, class_id = ? WHERE id = ?",
		st.Name, st.RollNumber, st.ClassID, st.ID))
}

// DeleteStudent refuses to delete a student who already has records.
func (s *Store) DeleteStudent(id int64) error {
	used, err := s.exists(`
		SELECT (SELECT COUNT(*) FROM attendance WHERE student_id = ?) +
		       (SELECT COUNT(*) FROM marks WHERE student_id = ?)`, id, id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return s.deleteWithAccount("student_id", "DELETE FROM students WHERE id = ?", id)
}

// deleteWithAccount deletes a person and their login account in one transaction.
// column is "student_id", "teacher_id" or "parent_id" (fixed strings, never user input).
func (s *Store) deleteWithAccount(column, deleteQuery string, id int64, extra ...string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, q := range extra {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM users WHERE "+column+" = ?", id); err != nil {
		return err
	}
	if err := checkAffected(tx.Exec(deleteQuery, id)); err != nil {
		return err
	}
	return tx.Commit()
}

// RollTaken reports whether another student in the class already has the roll number.
func (s *Store) RollTaken(classID int64, roll string, exceptID int64) (bool, error) {
	return s.exists(
		"SELECT COUNT(*) FROM students WHERE class_id = ? AND roll_number = ? AND id <> ?",
		classID, roll, exceptID)
}
