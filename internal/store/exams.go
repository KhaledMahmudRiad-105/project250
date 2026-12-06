package store

import (
	"database/sql"
	"errors"
)

// ErrPublished means the results are published and marks are locked.
var ErrPublished = errors.New("results are published")

type Exam struct {
	ID        int64
	Name      string
	Date      string
	Published bool
	Papers    int
}

func (s *Store) ListExams() ([]Exam, error) {
	rows, err := s.DB.Query(`
		SELECT e.id, e.name, COALESCE(e.exam_date, ''), e.published,
		       (SELECT COUNT(*) FROM exam_papers p WHERE p.exam_id = e.id)
		FROM exams e ORDER BY COALESCE(e.exam_date, '') DESC, e.id DESC`)
	return collect(rows, err, scanExam)
}

func scanExam(r scanner) (Exam, error) {
	var e Exam
	err := r.Scan(&e.ID, &e.Name, &e.Date, &e.Published, &e.Papers)
	return e, err
}

func (s *Store) GetExam(id int64) (Exam, error) {
	e, err := scanExam(s.DB.QueryRow(`
		SELECT e.id, e.name, COALESCE(e.exam_date, ''), e.published,
		       (SELECT COUNT(*) FROM exam_papers p WHERE p.exam_id = e.id)
		FROM exams e WHERE e.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

func (s *Store) CreateExam(name, date string) (int64, error) {
	res, err := s.DB.Exec("INSERT INTO exams (name, exam_date) VALUES (?, ?)", name, nullStr(date))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteExam refuses once marks have been entered.
func (s *Store) DeleteExam(id int64) error {
	used, err := s.exists("SELECT COUNT(*) FROM marks WHERE exam_id = ?", id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		"DELETE FROM exam_papers WHERE exam_id = ?",
		"DELETE FROM report_remarks WHERE exam_id = ?",
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	if err := checkAffected(tx.Exec("DELETE FROM exams WHERE id = ?", id)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetPublished(examID int64, published bool) error {
	return checkAffected(s.DB.Exec("UPDATE exams SET published = ? WHERE id = ?", published, examID))
}

// ---------- papers ----------

type Paper struct {
	ID          int64
	ExamID      int64
	ExamName    string
	Published   bool
	ClassID     int64
	ClassName   string
	SubjectID   int64
	SubjectName string
	FullMarks   float64
	PassMarks   float64
	Entered     int // how many marks are saved
	Students    int // students in the class
}

const paperSelect = `
	SELECT p.id, p.exam_id, e.name, e.published, p.class_id, c.name, p.subject_id, sub.name,
	       p.full_marks, p.pass_marks,
	       (SELECT COUNT(*) FROM marks m JOIN students st ON st.id = m.student_id
	        WHERE m.exam_id = p.exam_id AND m.subject_id = p.subject_id AND st.class_id = p.class_id),
	       (SELECT COUNT(*) FROM students st WHERE st.class_id = p.class_id)
	FROM exam_papers p
	JOIN exams e ON e.id = p.exam_id
	JOIN classes c ON c.id = p.class_id
	JOIN subjects sub ON sub.id = p.subject_id`

func scanPaper(r scanner) (Paper, error) {
	var p Paper
	err := r.Scan(&p.ID, &p.ExamID, &p.ExamName, &p.Published, &p.ClassID, &p.ClassName,
		&p.SubjectID, &p.SubjectName, &p.FullMarks, &p.PassMarks, &p.Entered, &p.Students)
	return p, err
}

// ListPapers lists the papers of an exam (examID 0 = every exam).
func (s *Store) ListPapers(examID int64) ([]Paper, error) {
	rows, err := s.DB.Query(paperSelect+`
		WHERE ? = 0 OR p.exam_id = ?
		ORDER BY e.id DESC, c.id, sub.name`, examID, examID)
	return collect(rows, err, scanPaper)
}

// TeacherPapers lists the papers a teacher may enter marks for.
func (s *Store) TeacherPapers(teacherID int64) ([]Paper, error) {
	rows, err := s.DB.Query(paperSelect+`
		WHERE EXISTS (
			SELECT 1 FROM class_subject_teachers cst
			JOIN class_subjects cs ON cs.id = cst.class_subject_id
			WHERE cst.teacher_id = ? AND cs.class_id = p.class_id AND cs.subject_id = p.subject_id)
		ORDER BY e.id DESC, c.id, sub.name`, teacherID)
	return collect(rows, err, scanPaper)
}

func (s *Store) GetPaper(id int64) (Paper, error) {
	p, err := scanPaper(s.DB.QueryRow(paperSelect+" WHERE p.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// AddPapers adds a paper for each given subject of a class (skipping existing ones).
// Only subjects the class actually studies are accepted.
func (s *Store) AddPapers(examID, classID int64, subjectIDs []int64, full, pass float64) (int, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	added := 0
	for _, subjectID := range subjectIDs {
		res, err := tx.Exec(`
			INSERT INTO exam_papers (exam_id, class_id, subject_id, full_marks, pass_marks)
			SELECT ?, class_id, subject_id, ?, ? FROM class_subjects
			WHERE class_id = ? AND subject_id = ?
			ON CONFLICT (exam_id, class_id, subject_id) DO NOTHING`,
			examID, full, pass, classID, subjectID)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		added += int(n)
	}
	return added, tx.Commit()
}

// DeletePaper refuses once marks exist for it.
func (s *Store) DeletePaper(id int64) error {
	p, err := s.GetPaper(id)
	if err != nil {
		return err
	}
	if p.Entered > 0 {
		return ErrInUse
	}
	return checkAffected(s.DB.Exec("DELETE FROM exam_papers WHERE id = ?", id))
}

// ---------- marks ----------

type MarkRow struct {
	Student
	Score    float64
	HasScore bool
}

// MarksSheet lists the class of a paper with any saved marks.
func (s *Store) MarksSheet(p Paper) ([]MarkRow, error) {
	students, err := s.StudentsInClass(p.ClassID)
	if err != nil {
		return nil, err
	}
	scores := map[int64]float64{}
	rows, err := s.DB.Query(`SELECT student_id, score FROM marks WHERE exam_id = ? AND subject_id = ?`,
		p.ExamID, p.SubjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var score float64
		if err := rows.Scan(&id, &score); err != nil {
			return nil, err
		}
		scores[id] = score
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]MarkRow, len(students))
	for i, st := range students {
		score, ok := scores[st.ID]
		out[i] = MarkRow{Student: st, Score: score, HasScore: ok}
	}
	return out, nil
}

// SaveMarks stores all marks of one paper in one transaction. A nil score
// removes the mark. Scores must already be validated (0..full marks).
func (s *Store) SaveMarks(p Paper, scores map[int64]*float64) error {
	if published, err := s.exists("SELECT COUNT(*) FROM exams WHERE id = ? AND published = 1", p.ExamID); err != nil {
		return err
	} else if published {
		return ErrPublished
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for studentID, score := range scores {
		if score == nil {
			_, err = tx.Exec("DELETE FROM marks WHERE student_id = ? AND exam_id = ? AND subject_id = ?",
				studentID, p.ExamID, p.SubjectID)
		} else {
			_, err = tx.Exec(`
				INSERT INTO marks (student_id, exam_id, subject_id, score, max_score)
				SELECT id, ?, ?, ?, ? FROM students WHERE id = ? AND class_id = ?
				ON CONFLICT (student_id, exam_id, subject_id) DO UPDATE SET
					score = excluded.score, max_score = excluded.max_score`,
				p.ExamID, p.SubjectID, *score, p.FullMarks, studentID, p.ClassID)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- grading scale ----------

type Grade struct {
	ID         int64
	MinPercent float64
	Grade      string
	GPA        float64
}

// ListGrades returns the scale from the highest band to the lowest.
func (s *Store) ListGrades() ([]Grade, error) {
	rows, err := s.DB.Query("SELECT id, min_percent, grade, gpa FROM grades ORDER BY min_percent DESC")
	return collect(rows, err, func(r scanner) (Grade, error) {
		var g Grade
		err := r.Scan(&g.ID, &g.MinPercent, &g.Grade, &g.GPA)
		return g, err
	})
}

func (s *Store) AddGrade(g Grade) error {
	_, err := s.DB.Exec("INSERT INTO grades (min_percent, grade, gpa) VALUES (?, ?, ?)",
		g.MinPercent, g.Grade, g.GPA)
	return err
}

func (s *Store) DeleteGrade(id int64) error {
	return checkAffected(s.DB.Exec("DELETE FROM grades WHERE id = ?", id))
}

// GradeFor finds the grade for a percentage. grades must be sorted high to low.
func GradeFor(percent float64, grades []Grade) (string, float64) {
	for _, g := range grades {
		if percent >= g.MinPercent {
			return g.Grade, g.GPA
		}
	}
	return "F", 0
}

// ---------- remarks ----------

func (s *Store) Remarks(examID, classID int64) (map[int64]string, error) {
	rows, err := s.DB.Query(`
		SELECT r.student_id, r.remark FROM report_remarks r
		JOIN students st ON st.id = r.student_id
		WHERE r.exam_id = ? AND (? = 0 OR st.class_id = ?)`, examID, classID, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var remark string
		if err := rows.Scan(&id, &remark); err != nil {
			return nil, err
		}
		out[id] = remark
	}
	return out, rows.Err()
}

// SaveRemarks stores the remarks of a class; empty text removes a remark.
func (s *Store) SaveRemarks(examID, classID, userID int64, remarks map[int64]string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for studentID, text := range remarks {
		if text == "" {
			_, err = tx.Exec("DELETE FROM report_remarks WHERE exam_id = ? AND student_id = ?", examID, studentID)
		} else {
			_, err = tx.Exec(`
				INSERT INTO report_remarks (exam_id, student_id, remark, written_by, updated_at)
				SELECT ?, id, ?, ?, ? FROM students WHERE id = ? AND class_id = ?
				ON CONFLICT (exam_id, student_id) DO UPDATE SET
					remark = excluded.remark, written_by = excluded.written_by, updated_at = excluded.updated_at`,
				examID, text, nullInt(userID), Now(), studentID, classID)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
