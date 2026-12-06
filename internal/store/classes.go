package store

import "errors"

// ErrTaken means the teacher already holds that kind of position elsewhere.
var ErrTaken = errors.New("already assigned elsewhere")

type Class struct {
	ID               int64
	Name             string
	Students         int
	ClassTeacherID   int64
	ClassTeacherName string
	Sections         []Section
}

type Section struct {
	ID       int64
	ClassID  int64
	Name     string
	Students int
}

// ListClasses returns every class with its student count, class teacher and sections.
func (s *Store) ListClasses() ([]Class, error) {
	rows, err := s.DB.Query(`
		SELECT c.id, c.name,
		       (SELECT COUNT(*) FROM students st WHERE st.class_id = c.id),
		       COALESCE(ct.teacher_id, 0), COALESCE(t.name, '')
		FROM classes c
		LEFT JOIN class_teachers ct ON ct.class_id = c.id
		LEFT JOIN teachers t ON t.id = ct.teacher_id
		ORDER BY c.id`)
	classes, err := collect(rows, err, func(r scanner) (Class, error) {
		var c Class
		err := r.Scan(&c.ID, &c.Name, &c.Students, &c.ClassTeacherID, &c.ClassTeacherName)
		return c, err
	})
	if err != nil {
		return nil, err
	}

	sections, err := s.ListSections()
	if err != nil {
		return nil, err
	}
	for i := range classes {
		for _, sec := range sections {
			if sec.ClassID == classes[i].ID {
				classes[i].Sections = append(classes[i].Sections, sec)
			}
		}
	}
	return classes, nil
}

// ClassOptions is used by every "Class" dropdown. Classes are never created from free text.
func (s *Store) ClassOptions() ([]Option, error) {
	return s.options("SELECT id, name FROM classes ORDER BY id")
}

func (s *Store) ClassExists(id int64) (bool, error) {
	return s.exists("SELECT COUNT(*) FROM classes WHERE id = ?", id)
}

func (s *Store) ClassName(id int64) (string, error) {
	var name string
	err := s.DB.QueryRow("SELECT name FROM classes WHERE id = ?", id).Scan(&name)
	return name, err
}

func (s *Store) CreateClass(name string) (int64, error) {
	res, err := s.DB.Exec("INSERT INTO classes (name) VALUES (?)", name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) RenameClass(id int64, name string) error {
	return checkAffected(s.DB.Exec("UPDATE classes SET name = ? WHERE id = ?", name, id))
}

// DeleteClass refuses while the class has students, subjects or other records.
func (s *Store) DeleteClass(id int64) error {
	used, err := s.exists(`
		SELECT (SELECT COUNT(*) FROM students WHERE class_id = ?) +
		       (SELECT COUNT(*) FROM class_subjects WHERE class_id = ?) +
		       (SELECT COUNT(*) FROM class_teachers WHERE class_id = ?) +
		       (SELECT COUNT(*) FROM sections WHERE class_id = ?)`, id, id, id, id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return checkAffected(s.DB.Exec("DELETE FROM classes WHERE id = ?", id))
}

// ---------- class teachers ----------

// SetClassTeacher makes a teacher the class teacher. A teacher leads at most one class.
func (s *Store) SetClassTeacher(classID, teacherID int64) error {
	busy, err := s.exists("SELECT COUNT(*) FROM class_teachers WHERE teacher_id = ? AND class_id <> ?",
		teacherID, classID)
	if err != nil {
		return err
	}
	if busy {
		return ErrTaken
	}
	_, err = s.DB.Exec(`INSERT INTO class_teachers (class_id, teacher_id) VALUES (?, ?)
		ON CONFLICT (class_id) DO UPDATE SET teacher_id = excluded.teacher_id`, classID, teacherID)
	return err
}

func (s *Store) RemoveClassTeacher(classID int64) error {
	return checkAffected(s.DB.Exec("DELETE FROM class_teachers WHERE class_id = ?", classID))
}

// ---------- sections ----------

func (s *Store) ListSections() ([]Section, error) {
	rows, err := s.DB.Query(`
		SELECT sec.id, sec.class_id, sec.name,
		       (SELECT COUNT(*) FROM students st WHERE st.section_id = sec.id)
		FROM sections sec ORDER BY sec.class_id, sec.name`)
	return collect(rows, err, func(r scanner) (Section, error) {
		var sec Section
		err := r.Scan(&sec.ID, &sec.ClassID, &sec.Name, &sec.Students)
		return sec, err
	})
}

func (s *Store) CreateSection(classID int64, name string) error {
	_, err := s.DB.Exec("INSERT INTO sections (class_id, name) VALUES (?, ?)", classID, name)
	return err
}

// SectionInClass checks that a section belongs to the class (0 = no section is always fine).
func (s *Store) SectionInClass(sectionID, classID int64) (bool, error) {
	if sectionID == 0 {
		return true, nil
	}
	return s.exists("SELECT COUNT(*) FROM sections WHERE id = ? AND class_id = ?", sectionID, classID)
}

func (s *Store) DeleteSection(id int64) error {
	used, err := s.exists("SELECT COUNT(*) FROM students WHERE section_id = ?", id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return checkAffected(s.DB.Exec("DELETE FROM sections WHERE id = ?", id))
}

// ---------- principal and vice-principal ----------

type SchoolRole struct {
	Role        string // principal, vice_principal
	TeacherID   int64
	TeacherName string
}

// SchoolRoles returns both leadership roles (TeacherID 0 when empty).
func (s *Store) SchoolRoles() ([]SchoolRole, error) {
	out := []SchoolRole{{Role: "principal"}, {Role: "vice_principal"}}
	for i := range out {
		err := s.DB.QueryRow(`
			SELECT COALESCE(MAX(sr.teacher_id), 0), COALESCE(MAX(t.name), '')
			FROM school_roles sr JOIN teachers t ON t.id = sr.teacher_id
			WHERE sr.role = ?`, out[i].Role).Scan(&out[i].TeacherID, &out[i].TeacherName)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SetSchoolRole gives a role to a teacher. One teacher cannot hold both roles.
func (s *Store) SetSchoolRole(role string, teacherID int64) error {
	busy, err := s.exists("SELECT COUNT(*) FROM school_roles WHERE teacher_id = ? AND role <> ?", teacherID, role)
	if err != nil {
		return err
	}
	if busy {
		return ErrTaken
	}
	_, err = s.DB.Exec(`INSERT INTO school_roles (role, teacher_id) VALUES (?, ?)
		ON CONFLICT (role) DO UPDATE SET teacher_id = excluded.teacher_id`, role, teacherID)
	return err
}

func (s *Store) RemoveSchoolRole(role string) error {
	return checkAffected(s.DB.Exec("DELETE FROM school_roles WHERE role = ?", role))
}

// ---------- teacher scope (used for authorization) ----------

// TeacherClassIDs lists classes a teacher leads or teaches a subject in.
func (s *Store) TeacherClassIDs(teacherID int64) ([]int64, error) {
	rows, err := s.DB.Query(`
		SELECT class_id FROM class_teachers WHERE teacher_id = ?
		UNION
		SELECT cs.class_id FROM class_subject_teachers cst
		JOIN class_subjects cs ON cs.id = cst.class_subject_id
		WHERE cst.teacher_id = ?`, teacherID, teacherID)
	return collect(rows, err, func(r scanner) (int64, error) {
		var id int64
		err := r.Scan(&id)
		return id, err
	})
}

// TeacherClassOptions is the class dropdown for a teacher (only their classes).
func (s *Store) TeacherClassOptions(teacherID int64) ([]Option, error) {
	return s.options(`
		SELECT id, name FROM classes WHERE id IN (
			SELECT class_id FROM class_teachers WHERE teacher_id = ?
			UNION
			SELECT cs.class_id FROM class_subject_teachers cst
			JOIN class_subjects cs ON cs.id = cst.class_subject_id WHERE cst.teacher_id = ?)
		ORDER BY id`, teacherID, teacherID)
}

// TeachesInClass reports whether the teacher teaches subjectID in classID.
func (s *Store) TeachesInClass(teacherID, classID, subjectID int64) (bool, error) {
	return s.exists(`
		SELECT COUNT(*) FROM class_subject_teachers cst
		JOIN class_subjects cs ON cs.id = cst.class_subject_id
		WHERE cst.teacher_id = ? AND cs.class_id = ? AND cs.subject_id = ?`,
		teacherID, classID, subjectID)
}

// TeacherClassSubjects lists what a teacher teaches (or everything when teacherID is 0).
func (s *Store) TeacherClassSubjects(teacherID int64) ([]ClassSubject, error) {
	rows, err := s.DB.Query(`
		SELECT cs.id, c.id, c.name, sub.id, sub.name, ''
		FROM class_subjects cs
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects sub ON sub.id = cs.subject_id
		WHERE ? = 0 OR cs.id IN (SELECT class_subject_id FROM class_subject_teachers WHERE teacher_id = ?)
		ORDER BY c.id, sub.name`, teacherID, teacherID)
	return collect(rows, err, func(r scanner) (ClassSubject, error) {
		var cs ClassSubject
		err := r.Scan(&cs.ID, &cs.ClassID, &cs.ClassName, &cs.SubjectID, &cs.SubjectName, &cs.Teachers)
		return cs, err
	})
}
