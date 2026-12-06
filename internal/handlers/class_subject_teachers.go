package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"strconv"
)

type ClassSubjectTeacherAssignment struct {
	ClassSubjectID int
	ClassName      string
	SubjectName    string
	TeacherID      int
	TeacherName    string
}

type ClassSubjectOption struct {
	ID          int
	ClassName   string
	SubjectID   int
	SubjectName string
}

type EligibleTeacherOption struct {
	TeacherID   int
	TeacherName string
	SubjectID   int
	SubjectName string
}

type ClassSubjectTeacherData struct {
	Assignments   []ClassSubjectTeacherAssignment
	ClassSubjects []ClassSubjectOption
	Teachers      []EligibleTeacherOption
	Message       string
}

type ClassSubjectTeacherHandler struct {
	DB   *sql.DB
	Page *template.Template
}

func NewClassSubjectTeacherHandler(database *sql.DB) (*ClassSubjectTeacherHandler, error) {
	page, err := template.ParseFiles("templates/class_subject_teachers.html")
	if err != nil {
		return nil, err
	}

	return &ClassSubjectTeacherHandler{
		DB:   database,
		Page: page,
	}, nil
}

func (h *ClassSubjectTeacherHandler) List(w http.ResponseWriter, r *http.Request) {
	data := ClassSubjectTeacherData{
		Assignments:   []ClassSubjectTeacherAssignment{},
		ClassSubjects: []ClassSubjectOption{},
		Teachers:      []EligibleTeacherOption{},
		Message:       r.URL.Query().Get("message"),
	}

	rows, err := h.DB.Query(`
		SELECT
			cst.class_subject_id,
			c.name,
			s.name,
			cst.teacher_id,
			t.name
		FROM class_subject_teachers cst
		JOIN class_subjects cs ON cs.id = cst.class_subject_id
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects s ON s.id = cst.subject_id
		JOIN teachers t ON t.id = cst.teacher_id
		ORDER BY c.id, s.name, t.name
	`)
	if err != nil {
		http.Error(w, "Failed to load assignments", http.StatusInternalServerError)
		return
	}

	for rows.Next() {
		var a ClassSubjectTeacherAssignment

		if err := rows.Scan(
			&a.ClassSubjectID,
			&a.ClassName,
			&a.SubjectName,
			&a.TeacherID,
			&a.TeacherName,
		); err != nil {
			rows.Close()
			http.Error(w, "Failed to read assignments", http.StatusInternalServerError)
			return
		}

		data.Assignments = append(data.Assignments, a)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "Failed to read assignments", http.StatusInternalServerError)
		return
	}
	rows.Close()

	rows, err = h.DB.Query(`
		SELECT
			cs.id,
			c.name,
			s.id,
			s.name
		FROM class_subjects cs
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects s ON s.id = cs.subject_id
		ORDER BY c.id, s.name
	`)
	if err != nil {
		http.Error(w, "Failed to load class subjects", http.StatusInternalServerError)
		return
	}

	for rows.Next() {
		var option ClassSubjectOption

		if err := rows.Scan(
			&option.ID,
			&option.ClassName,
			&option.SubjectID,
			&option.SubjectName,
		); err != nil {
			rows.Close()
			http.Error(w, "Failed to read class subjects", http.StatusInternalServerError)
			return
		}

		data.ClassSubjects = append(data.ClassSubjects, option)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "Failed to read class subjects", http.StatusInternalServerError)
		return
	}
	rows.Close()

	rows, err = h.DB.Query(`
		SELECT
			ts.teacher_id,
			t.name,
			ts.subject_id,
			s.name
		FROM teacher_subjects ts
		JOIN teachers t ON t.id = ts.teacher_id
		JOIN subjects s ON s.id = ts.subject_id
		ORDER BY s.name, t.name
	`)
	if err != nil {
		http.Error(w, "Failed to load eligible teachers", http.StatusInternalServerError)
		return
	}

	for rows.Next() {
		var option EligibleTeacherOption

		if err := rows.Scan(
			&option.TeacherID,
			&option.TeacherName,
			&option.SubjectID,
			&option.SubjectName,
		); err != nil {
			rows.Close()
			http.Error(w, "Failed to read eligible teachers", http.StatusInternalServerError)
			return
		}

		data.Teachers = append(data.Teachers, option)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "Failed to read eligible teachers", http.StatusInternalServerError)
		return
	}
	rows.Close()

	if err := h.Page.Execute(w, data); err != nil {
		http.Error(w, "Failed to render page", http.StatusInternalServerError)
		return
	}
}

func (h *ClassSubjectTeacherHandler) Assign(w http.ResponseWriter, r *http.Request) {
	classSubjectID, err := strconv.Atoi(r.FormValue("class_subject_id"))
	if err != nil || classSubjectID <= 0 {
		http.Error(w, "Invalid class-subject selection", http.StatusBadRequest)
		return
	}

	teacherID, err := strconv.Atoi(r.FormValue("teacher_id"))
	if err != nil || teacherID <= 0 {
		http.Error(w, "Invalid teacher selection", http.StatusBadRequest)
		return
	}

	var subjectID int

	err = h.DB.QueryRow(`
		SELECT subject_id
		FROM class_subjects
		WHERE id = ?
	`, classSubjectID).Scan(&subjectID)

	if err == sql.ErrNoRows {
		http.Error(w, "Class-subject assignment not found", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "Failed to verify class-subject assignment", http.StatusInternalServerError)
		return
	}

	var eligible int

	err = h.DB.QueryRow(`
		SELECT COUNT(*)
		FROM teacher_subjects
		WHERE teacher_id = ? AND subject_id = ?
	`, teacherID, subjectID).Scan(&eligible)

	if err != nil {
		http.Error(w, "Failed to verify teacher eligibility", http.StatusInternalServerError)
		return
	}

	if eligible == 0 {
		http.Error(w, "This teacher is not assigned to teach this subject", http.StatusBadRequest)
		return
	}

	_, err = h.DB.Exec(`
		INSERT INTO class_subject_teachers (
			class_subject_id,
			teacher_id,
			subject_id
		)
		VALUES (?, ?, ?)
		ON CONFLICT(class_subject_id, teacher_id) DO NOTHING
	`, classSubjectID, teacherID, subjectID)

	if err != nil {
		http.Error(w, "Failed to assign teacher", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/class-subject-teachers?message=Teacher+assigned+successfully", http.StatusSeeOther)
}

func (h *ClassSubjectTeacherHandler) Remove(w http.ResponseWriter, r *http.Request) {
	classSubjectID, err := strconv.Atoi(r.FormValue("class_subject_id"))
	if err != nil || classSubjectID <= 0 {
		http.Error(w, "Invalid class-subject selection", http.StatusBadRequest)
		return
	}

	teacherID, err := strconv.Atoi(r.FormValue("teacher_id"))
	if err != nil || teacherID <= 0 {
		http.Error(w, "Invalid teacher selection", http.StatusBadRequest)
		return
	}

	result, err := h.DB.Exec(`
		DELETE FROM class_subject_teachers
		WHERE class_subject_id = ? AND teacher_id = ?
	`, classSubjectID, teacherID)

	if err != nil {
		http.Error(w, "Failed to remove teacher assignment", http.StatusInternalServerError)
		return
	}

	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Failed to verify removal", http.StatusInternalServerError)
		return
	}

	message := "Teacher+assignment+removed"
	if affected == 0 {
		message = "Assignment+not+found"
	}

	http.Redirect(w, r, "/class-subject-teachers?message="+message, http.StatusSeeOther)
}
