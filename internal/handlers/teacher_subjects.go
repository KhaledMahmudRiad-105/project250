package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"strconv"
)

type TeacherSubjectAssignment struct {
	TeacherID   int
	TeacherName string
	SubjectID   int
	SubjectName string
}

type TeacherOption struct {
	ID   int
	Name string
}

type TeacherSubjectData struct {
	Assignments []TeacherSubjectAssignment
	Teachers    []TeacherOption
	Subjects    []Subject
	Message     string
}

type TeacherSubjectHandler struct {
	DB   *sql.DB
	Page *template.Template
}

func NewTeacherSubjectHandler(database *sql.DB) (*TeacherSubjectHandler, error) {
	page, err := template.ParseFiles("templates/teacher_subjects.html")
	if err != nil {
		return nil, err
	}

	return &TeacherSubjectHandler{
		DB:   database,
		Page: page,
	}, nil
}

func (h *TeacherSubjectHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT t.id, t.name, s.id, s.name
		FROM teacher_subjects ts
		JOIN teachers t ON t.id = ts.teacher_id
		JOIN subjects s ON s.id = ts.subject_id
		ORDER BY t.name, s.name
	`)
	if err != nil {
		http.Error(w, "Could not load teacher assignments", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	assignments := []TeacherSubjectAssignment{}

	for rows.Next() {
		var a TeacherSubjectAssignment

		if err := rows.Scan(
			&a.TeacherID,
			&a.TeacherName,
			&a.SubjectID,
			&a.SubjectName,
		); err != nil {
			http.Error(w, "Could not read teacher assignments", http.StatusInternalServerError)
			return
		}

		assignments = append(assignments, a)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Could not read teacher assignments", http.StatusInternalServerError)
		return
	}

	teacherRows, err := h.DB.Query(`
		SELECT id, name
		FROM teachers
		ORDER BY name
	`)
	if err != nil {
		http.Error(w, "Could not load teachers", http.StatusInternalServerError)
		return
	}
	defer teacherRows.Close()

	teachers := []TeacherOption{}

	for teacherRows.Next() {
		var t TeacherOption

		if err := teacherRows.Scan(&t.ID, &t.Name); err != nil {
			http.Error(w, "Could not read teachers", http.StatusInternalServerError)
			return
		}

		teachers = append(teachers, t)
	}

	if err := teacherRows.Err(); err != nil {
		http.Error(w, "Could not read teachers", http.StatusInternalServerError)
		return
	}

	subjectRows, err := h.DB.Query(`
		SELECT id, name
		FROM subjects
		ORDER BY name
	`)
	if err != nil {
		http.Error(w, "Could not load subjects", http.StatusInternalServerError)
		return
	}
	defer subjectRows.Close()

	subjects := []Subject{}

	for subjectRows.Next() {
		var s Subject

		if err := subjectRows.Scan(&s.ID, &s.Name); err != nil {
			http.Error(w, "Could not read subjects", http.StatusInternalServerError)
			return
		}

		subjects = append(subjects, s)
	}

	if err := subjectRows.Err(); err != nil {
		http.Error(w, "Could not read subjects", http.StatusInternalServerError)
		return
	}

	data := TeacherSubjectData{
		Assignments: assignments,
		Teachers:    teachers,
		Subjects:    subjects,
		Message:     r.URL.Query().Get("message"),
	}

	if err := h.Page.Execute(w, data); err != nil {
		http.Error(w, "Could not render assignments", http.StatusInternalServerError)
	}
}

func (h *TeacherSubjectHandler) Assign(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	teacherID, err := strconv.Atoi(r.FormValue("teacher_id"))
	if err != nil || teacherID < 1 {
		http.Error(w, "Invalid teacher ID", http.StatusBadRequest)
		return
	}

	subjectID, err := strconv.Atoi(r.FormValue("subject_id"))
	if err != nil || subjectID < 1 {
		http.Error(w, "Invalid subject ID", http.StatusBadRequest)
		return
	}

	result, err := h.DB.Exec(`
		INSERT INTO teacher_subjects (teacher_id, subject_id)
		VALUES (?, ?)
		ON CONFLICT(teacher_id, subject_id) DO NOTHING
	`, teacherID, subjectID)

	if err != nil {
		http.Error(w, "Could not assign subject to teacher", http.StatusBadRequest)
		return
	}

	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Could not verify assignment", http.StatusInternalServerError)
		return
	}

	if affected == 0 {
		http.Redirect(w, r, "/teacher-subjects?message=This+subject+is+already+assigned", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/teacher-subjects?message=Subject+assigned+successfully", http.StatusSeeOther)
}

func (h *TeacherSubjectHandler) Remove(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	teacherID, err := strconv.Atoi(r.FormValue("teacher_id"))
	if err != nil || teacherID < 1 {
		http.Error(w, "Invalid teacher ID", http.StatusBadRequest)
		return
	}

	subjectID, err := strconv.Atoi(r.FormValue("subject_id"))
	if err != nil || subjectID < 1 {
		http.Error(w, "Invalid subject ID", http.StatusBadRequest)
		return
	}

	result, err := h.DB.Exec(`
		DELETE FROM teacher_subjects
		WHERE teacher_id = ? AND subject_id = ?
	`, teacherID, subjectID)

	if err != nil {
		http.Error(w, "Could not remove subject assignment. It may be used by another assignment.", http.StatusConflict)
		return
	}

	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Could not verify removal", http.StatusInternalServerError)
		return
	}

	if affected == 0 {
		http.NotFound(w, r)
		return
	}

	http.Redirect(w, r, "/teacher-subjects?message=Assignment+removed+successfully", http.StatusSeeOther)
}
