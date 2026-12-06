package store

import (
	"database/sql"
	"errors"
)

type Parent struct {
	ID         int64
	Name       string
	Phone      string
	Email      string
	Address    string
	Children   string // comma separated names (for lists)
	HasAccount bool
}

type ParentFilter struct {
	Query   string
	Page    int
	PerPage int
}

func (s *Store) ListParents(f ParentFilter) ([]Parent, Page, error) {
	where := " WHERE ? = '' OR p.name LIKE ? OR p.phone LIKE ? OR p.email LIKE ?"
	args := []any{f.Query, like(f.Query), like(f.Query), like(f.Query)}
	page := Page{Number: max(f.Page, 1), PerPage: f.PerPage}
	total, err := s.count("SELECT COUNT(*) FROM parents p"+where, args...)
	if err != nil {
		return nil, page, err
	}
	page.Total = total
	rows, err := s.DB.Query(`
		SELECT p.id, p.name, COALESCE(p.phone, ''), COALESCE(p.email, ''), COALESCE(p.address, ''),
		       COALESCE((SELECT GROUP_CONCAT(st.name, ', ') FROM parent_students ps
		                 JOIN students st ON st.id = ps.student_id WHERE ps.parent_id = p.id), ''),
		       EXISTS (SELECT 1 FROM users u WHERE u.parent_id = p.id)
		FROM parents p`+where+" ORDER BY p.name LIMIT ? OFFSET ?",
		append(args, page.PerPage, page.Offset())...)
	list, err := collect(rows, err, scanParent)
	return list, page, err
}

func scanParent(r scanner) (Parent, error) {
	var p Parent
	err := r.Scan(&p.ID, &p.Name, &p.Phone, &p.Email, &p.Address, &p.Children, &p.HasAccount)
	return p, err
}

func (s *Store) GetParent(id int64) (Parent, error) {
	p, err := scanParent(s.DB.QueryRow(`
		SELECT p.id, p.name, COALESCE(p.phone, ''), COALESCE(p.email, ''), COALESCE(p.address, ''), '',
		       EXISTS (SELECT 1 FROM users u WHERE u.parent_id = p.id)
		FROM parents p WHERE p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *Store) CreateParent(p Parent) (int64, error) {
	res, err := s.DB.Exec("INSERT INTO parents (name, phone, email, address) VALUES (?, ?, ?, ?)",
		p.Name, nullStr(p.Phone), nullStr(p.Email), nullStr(p.Address))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateParent(p Parent) error {
	return checkAffected(s.DB.Exec(
		"UPDATE parents SET name = ?, phone = ?, email = ?, address = ? WHERE id = ?",
		p.Name, nullStr(p.Phone), nullStr(p.Email), nullStr(p.Address), p.ID))
}

// DeleteParent removes the parent, their child links and their login account.
func (s *Store) DeleteParent(id int64) error {
	return s.deleteWithAccount("parent_id", "DELETE FROM parents WHERE id = ?", id,
		"DELETE FROM parent_students WHERE parent_id = ?")
}

// LinkChild connects a parent to a student (relation: mother, father, guardian).
func (s *Store) LinkChild(parentID, studentID int64, relation string) error {
	_, err := s.DB.Exec(`INSERT INTO parent_students (parent_id, student_id, relation) VALUES (?, ?, ?)
		ON CONFLICT (parent_id, student_id) DO UPDATE SET relation = excluded.relation`,
		parentID, studentID, relation)
	return err
}

func (s *Store) UnlinkChild(parentID, studentID int64) error {
	return checkAffected(s.DB.Exec(
		"DELETE FROM parent_students WHERE parent_id = ? AND student_id = ?", parentID, studentID))
}

// Child is a linked student with the relation.
type Child struct {
	Student
	Relation string
}

func (s *Store) ParentChildren(parentID int64) ([]Child, error) {
	rows, err := s.DB.Query("SELECT ps.relation,"+studentColumns+`
		JOIN parent_students ps ON ps.student_id = s.id
		WHERE ps.parent_id = ?`+studentOrder, parentID)
	return collect(rows, err, func(r scanner) (Child, error) {
		var c Child
		st := &c.Student
		err := r.Scan(&c.Relation, &st.ID, &st.Name, &st.RollNumber, &st.ClassID, &st.ClassName,
			&st.SectionID, &st.SectionName, &st.DateOfBirth, &st.Gender, &st.Address,
			&st.GuardianName, &st.GuardianPhone, &st.Photo)
		return c, err
	})
}

func (s *Store) ParentHasChild(parentID, studentID int64) (bool, error) {
	return s.exists("SELECT COUNT(*) FROM parent_students WHERE parent_id = ? AND student_id = ?",
		parentID, studentID)
}

// StudentParents lists the parents linked to a student.
func (s *Store) StudentParents(studentID int64) ([]Parent, error) {
	rows, err := s.DB.Query(`
		SELECT p.id, p.name, COALESCE(p.phone, ''), COALESCE(p.email, ''), COALESCE(p.address, ''),
		       ps.relation, EXISTS (SELECT 1 FROM users u WHERE u.parent_id = p.id)
		FROM parents p JOIN parent_students ps ON ps.parent_id = p.id
		WHERE ps.student_id = ? ORDER BY p.name`, studentID)
	return collect(rows, err, scanParent)
}

// ParentsWithoutAccount lists parents who cannot log in yet.
func (s *Store) ParentsWithoutAccount() ([]Option, error) {
	return s.options(`SELECT id, name FROM parents
		WHERE id NOT IN (SELECT parent_id FROM users WHERE parent_id IS NOT NULL) ORDER BY name`)
}

// DirectoryEntry is one row of the school directory.
type DirectoryEntry struct {
	Student
	Parents string // "Name (phone), Name (phone)"
}

func (s *Store) Directory(f StudentFilter) ([]DirectoryEntry, Page, error) {
	students, page, err := s.ListStudents(f)
	if err != nil {
		return nil, page, err
	}
	out := make([]DirectoryEntry, len(students))
	for i, st := range students {
		out[i].Student = st
		err := s.DB.QueryRow(`
			SELECT COALESCE(GROUP_CONCAT(p.name || COALESCE(' (' || p.phone || ')', ''), ', '), '')
			FROM parents p JOIN parent_students ps ON ps.parent_id = p.id
			WHERE ps.student_id = ?`, st.ID).Scan(&out[i].Parents)
		if err != nil {
			return nil, page, err
		}
	}
	return out, page, nil
}
