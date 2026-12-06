package store

import (
	"database/sql"
	"errors"
)

type Student struct {
	ID            int64
	Name          string
	RollNumber    string
	ClassID       int64
	ClassName     string
	SectionID     int64
	SectionName   string
	DateOfBirth   string // YYYY-MM-DD or ""
	Gender        string
	Address       string
	GuardianName  string
	GuardianPhone string
	Photo         string // file name in UPLOAD_DIR/students, or ""
}

// ClassLabel is "Class 5" or "Class 5-A" when the student has a section.
func (st Student) ClassLabel() string {
	if st.SectionName != "" {
		return st.ClassName + "-" + st.SectionName
	}
	return st.ClassName
}

// StudentFilter holds the search box, class dropdown and page number.
type StudentFilter struct {
	Query   string
	ClassID int64
	Page    int
	PerPage int
}

const studentColumns = `
	s.id, s.name, s.roll_number, s.class_id, c.name,
	COALESCE(s.section_id, 0), COALESCE(sec.name, ''),
	COALESCE(s.date_of_birth, ''), COALESCE(s.gender, ''), COALESCE(s.address, ''),
	COALESCE(s.guardian_name, ''), COALESCE(s.guardian_phone, ''), COALESCE(s.photo, '')
	FROM students s
	JOIN classes c ON c.id = s.class_id
	LEFT JOIN sections sec ON sec.id = s.section_id`

func scanStudent(r scanner) (Student, error) {
	var st Student
	err := r.Scan(&st.ID, &st.Name, &st.RollNumber, &st.ClassID, &st.ClassName,
		&st.SectionID, &st.SectionName, &st.DateOfBirth, &st.Gender, &st.Address,
		&st.GuardianName, &st.GuardianPhone, &st.Photo)
	return st, err
}

const studentOrder = " ORDER BY c.id, CAST(s.roll_number AS INTEGER), s.roll_number"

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

	rows, err := s.DB.Query("SELECT"+studentColumns+where+studentOrder+" LIMIT ? OFFSET ?",
		append(args, page.PerPage, page.Offset())...)
	list, err := collect(rows, err, scanStudent)
	return list, page, err
}

// StudentsInClass returns every student of one class ordered by roll number.
func (s *Store) StudentsInClass(classID int64) ([]Student, error) {
	rows, err := s.DB.Query("SELECT"+studentColumns+" WHERE s.class_id = ?"+studentOrder, classID)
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
	res, err := s.DB.Exec(`
		INSERT INTO students (name, roll_number, class_id, section_id, date_of_birth, gender,
		                      address, guardian_name, guardian_phone)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		st.Name, st.RollNumber, st.ClassID, nullInt(st.SectionID), nullStr(st.DateOfBirth),
		nullStr(st.Gender), nullStr(st.Address), nullStr(st.GuardianName), nullStr(st.GuardianPhone))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateStudent(st Student) error {
	return checkAffected(s.DB.Exec(`
		UPDATE students SET name = ?, roll_number = ?, class_id = ?, section_id = ?,
		       date_of_birth = ?, gender = ?, address = ?, guardian_name = ?, guardian_phone = ?
		WHERE id = ?`,
		st.Name, st.RollNumber, st.ClassID, nullInt(st.SectionID), nullStr(st.DateOfBirth),
		nullStr(st.Gender), nullStr(st.Address), nullStr(st.GuardianName), nullStr(st.GuardianPhone), st.ID))
}

// SetStudentPhoto stores the photo file name and returns the old one (to delete it).
func (s *Store) SetStudentPhoto(id int64, file string) (old string, err error) {
	err = s.DB.QueryRow("SELECT COALESCE(photo, '') FROM students WHERE id = ?", id).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec("UPDATE students SET photo = ? WHERE id = ?", nullStr(file), id)
	return old, err
}

// DeleteStudent refuses to delete a student who already has school records.
func (s *Store) DeleteStudent(id int64) error {
	used, err := s.exists(`
		SELECT (SELECT COUNT(*) FROM attendance WHERE student_id = ?) +
		       (SELECT COUNT(*) FROM marks WHERE student_id = ?) +
		       (SELECT COUNT(*) FROM invoices WHERE student_id = ?)`, id, id, id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return s.deleteWithAccount("student_id", "DELETE FROM students WHERE id = ?", id,
		"DELETE FROM parent_students WHERE student_id = ?",
		"DELETE FROM report_remarks WHERE student_id = ?")
}

// deleteWithAccount deletes a person and their login account in one transaction.
// column is "student_id", "teacher_id" or "parent_id" (fixed strings, never user input).
// extra queries (each taking the id) run first, e.g. to remove links.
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

// Birthday is a student whose birthday falls within the next few days.
type Birthday struct {
	StudentID int64
	Name      string
	ClassName string
	Day       string // "12 Dec"
	InDays    int
}

// UpcomingBirthdays lists birthdays from today up to `days` days ahead
// (optionally only one class). Month and day are compared, the year is ignored.
func (s *Store) UpcomingBirthdays(today string, days int, classID int64) ([]Birthday, error) {
	rows, err := s.DB.Query(`
		WITH b AS (
			SELECT s.id, s.name, c.name AS class_name, s.date_of_birth,
			       CAST(julianday(
			           CASE WHEN strftime('%m-%d', s.date_of_birth) >= strftime('%m-%d', ?)
			                THEN strftime('%Y', ?) ELSE strftime('%Y', ?) + 1 END
			           || strftime('-%m-%d', s.date_of_birth)) - julianday(?) AS INTEGER) AS in_days
			FROM students s JOIN classes c ON c.id = s.class_id
			WHERE s.date_of_birth IS NOT NULL AND (? = 0 OR s.class_id = ?)
		)
		SELECT id, name, class_name, date_of_birth, in_days FROM b
		WHERE in_days BETWEEN 0 AND ?
		ORDER BY in_days, name`,
		today, today, today, today, classID, classID, days)
	return collect(rows, err, func(r scanner) (Birthday, error) {
		var b Birthday
		var dob string
		err := r.Scan(&b.StudentID, &b.Name, &b.ClassName, &dob, &b.InDays)
		b.Day = shortDay(dob)
		return b, err
	})
}

var monthNames = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// shortDay turns "2014-12-09" into "9 Dec".
func shortDay(date string) string {
	if len(date) != 10 {
		return date
	}
	m := int(date[5]-'0')*10 + int(date[6]-'0')
	d := date[8:10]
	if d[0] == '0' {
		d = d[1:]
	}
	if m < 1 || m > 12 {
		return date
	}
	return d + " " + monthNames[m-1]
}

// ImportStudents inserts many students in one transaction (all or nothing).
func (s *Store) ImportStudents(list []Student) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, st := range list {
		_, err := tx.Exec(`
			INSERT INTO students (name, roll_number, class_id, date_of_birth, gender, guardian_name, guardian_phone)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			st.Name, st.RollNumber, st.ClassID, nullStr(st.DateOfBirth), nullStr(st.Gender),
			nullStr(st.GuardianName), nullStr(st.GuardianPhone))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
