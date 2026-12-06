package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"strconv"
)

type ClassSubjectAssignment struct {
	ID          int
	ClassID     int
	ClassName   string
	SubjectID   int
	SubjectName string
}

type ClassOption struct {
	ID   int
	Name string
}

type ClassSubjectData struct {
	Assignments []ClassSubjectAssignment
	Classes     []ClassOption
	Subjects    []Subject
	Message     string
}

type ClassSubjectHandler struct {
	DB   *sql.DB
	Page *template.Template
}

func NewClassSubjectHandler(database *sql.DB) (*ClassSubjectHandler, error) {
	page, err := template.ParseFiles("templates/class_subjects.html")
	if err != nil {
		return nil, err
	}

	return &ClassSubjectHandler{
		DB:   database,
		Page: page,
	}, nil
}

func (h *ClassSubjectHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT cs.id, cs.class_id, c.name, cs.subject_id, s.name
		FROM class_subjects cs
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects s ON s.id = cs.subject_id
		ORDER BY c.id, s.name
	`)
	if err != nil {
		http.Error(w, "Could not load class-subject assignments", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	assignments := []ClassSubjectAssignment{}

	for rows.Next() {
		var a ClassSubjectAssignment

		if err := rows.Scan(
			&a.ID,
			&a.ClassID,
			&a.ClassName,
			&a.SubjectID,
			&a.SubjectName,
		); err != nil {
			http.Error(w, "Could not read class-subject assignments", http.StatusInternalServerError)
			return
		}

		assignments = append(assignments, a)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Could not read class-subject assignments", http.StatusInternalServerError)
		return
	}

	classRows, err := h.DB.Query(`
		SELECT id, name
		FROM classes
		WHERE name LIKE 'Class %'
		ORDER BY id
	`)
	if err != nil {
		http.Error(w, "Could not load classes", http.StatusInternalServerError)
		return
	}
	defer classRows.Close()

	classes := []ClassOption{}

	for classRows.Next() {
		var c ClassOption

		if err := classRows.Scan(&c.ID, &c.Name); err != nil {
			http.Error(w, "Could not read classes", http.StatusInternalServerError)
			return
		}

		classes = append(classes, c)
	}

	if err := classRows.Err(); err != nil {
		http.Error(w, "Could not read classes", http.StatusInternalServerError)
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

	data := ClassSubjectData{
		Assignments: assignments,
		Classes:     classes,
		Subjects:    subjects,
		Message:     r.URL.Query().Get("message"),
	}

	if err := h.Page.Execute(w, data); err != nil {
		http.Error(w, "Could not render class-subject assignments", http.StatusInternalServerError)
	}
}

func (h *ClassSubjectHandler) Assign(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	classID, err := strconv.Atoi(r.FormValue("class_id"))
	if err != nil || classID < 1 {
		http.Error(w, "Invalid class ID", http.StatusBadRequest)
		return
	}

	subjectID, err := strconv.Atoi(r.FormValue("subject_id"))
	if err != nil || subjectID < 1 {
		http.Error(w, "Invalid subject ID", http.StatusBadRequest)
		return
	}

	result, err := h.DB.Exec(`
		INSERT INTO class_subjects (class_id, subject_id)
		VALUES (?, ?)
		ON CONFLICT(class_id, subject_id) DO NOTHING
	`, classID, subjectID)

	if err != nil {
		http.Error(w, "Could not assign subject to class", http.StatusBadRequest)
		return
	}

	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Could not verify assignment", http.StatusInternalServerError)
		return
	}

	if affected == 0 {
		http.Redirect(w, r, "/class-subjects?message=This+subject+is+already+assigned", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/class-subjects?message=Subject+assigned+successfully", http.StatusSeeOther)
}

func (h *ClassSubjectHandler) Remove(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id < 1 {
		http.Error(w, "Invalid assignment ID", http.StatusBadRequest)
		return
	}

	result, err := h.DB.Exec(`
		DELETE FROM class_subjects
		WHERE id = ?
	`, id)

	if err != nil {
		http.Error(w, "Could not remove assignment. It may already be in use.", http.StatusConflict)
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

	http.Redirect(w, r, "/class-subjects?message=Assignment+removed+successfully", http.StatusSeeOther)
}
