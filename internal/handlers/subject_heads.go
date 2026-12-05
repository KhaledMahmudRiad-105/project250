package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"strconv"
)

type SubjectHeadTeacher struct {
	ID   int
	Name string
}

type SubjectHeadAssignment struct {
	SubjectID   int
	SubjectName string
	HeadID      int
	HeadName    string
	Assigned    bool
	Teachers    []SubjectHeadTeacher
}

type SubjectHeadPageData struct {
	Assignments []SubjectHeadAssignment
	Message     string
}

type SubjectHeadHandler struct {
	DB   *sql.DB
	Page *template.Template
}

func NewSubjectHeadHandler(database *sql.DB) (*SubjectHeadHandler, error) {
	page, err := template.ParseFiles("templates/subject_heads.html")
	if err != nil {
		return nil, err
	}

	return &SubjectHeadHandler{
		DB:   database,
		Page: page,
	}, nil
}

func (h *SubjectHeadHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT s.id, s.name, COALESCE(sh.teacher_id, 0),
		       COALESCE(t.name, '')
		FROM subjects s
		LEFT JOIN subject_heads sh ON sh.subject_id = s.id
		LEFT JOIN teachers t ON t.id = sh.teacher_id
		ORDER BY s.name
	`)
	if err != nil {
		http.Error(w, "Could not load subject heads", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	assignments := []SubjectHeadAssignment{}

	for rows.Next() {
		var a SubjectHeadAssignment

		if err := rows.Scan(&a.SubjectID, &a.SubjectName, &a.HeadID, &a.HeadName); err != nil {
			http.Error(w, "Could not read subject heads", http.StatusInternalServerError)
			return
		}

		a.Assigned = a.HeadID != 0
		assignments = append(assignments, a)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Could not read subject heads", http.StatusInternalServerError)
		return
	}

	for i := range assignments {
		teacherRows, err := h.DB.Query(`
			SELECT t.id, t.name
			FROM teachers t
			JOIN teacher_subjects ts ON ts.teacher_id = t.id
			WHERE ts.subject_id = ?
			ORDER BY t.name
		`, assignments[i].SubjectID)
		if err != nil {
			http.Error(w, "Could not load eligible teachers", http.StatusInternalServerError)
			return
		}

		for teacherRows.Next() {
			var teacher SubjectHeadTeacher

			if err := teacherRows.Scan(&teacher.ID, &teacher.Name); err != nil {
				teacherRows.Close()
				http.Error(w, "Could not read eligible teachers", http.StatusInternalServerError)
				return
			}

			assignments[i].Teachers = append(assignments[i].Teachers, teacher)
		}

		if err := teacherRows.Err(); err != nil {
			teacherRows.Close()
			http.Error(w, "Could not read eligible teachers", http.StatusInternalServerError)
			return
		}

		teacherRows.Close()
	}

	data := SubjectHeadPageData{
		Assignments: assignments,
		Message:     r.URL.Query().Get("message"),
	}

	if err := h.Page.Execute(w, data); err != nil {
		http.Error(w, "Could not render subject heads", http.StatusInternalServerError)
	}
}

func (h *SubjectHeadHandler) Assign(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	subjectID, err := strconv.Atoi(r.FormValue("subject_id"))
	if err != nil || subjectID < 1 {
		http.Error(w, "Invalid subject ID", http.StatusBadRequest)
		return
	}

	teacherID, err := strconv.Atoi(r.FormValue("teacher_id"))
	if err != nil || teacherID < 1 {
		http.Error(w, "Invalid teacher ID", http.StatusBadRequest)
		return
	}

	var eligible int

	err = h.DB.QueryRow(`
		SELECT COUNT(*)
		FROM teacher_subjects
		WHERE teacher_id = ? AND subject_id = ?
	`, teacherID, subjectID).Scan(&eligible)

	if err != nil {
		http.Error(w, "Could not verify teacher subject", http.StatusInternalServerError)
		return
	}

	if eligible == 0 {
		http.Error(w, "Teacher is not assigned to this subject", http.StatusBadRequest)
		return
	}

	_, err = h.DB.Exec(`
		INSERT INTO subject_heads (subject_id, teacher_id)
		VALUES (?, ?)
		ON CONFLICT(subject_id) DO UPDATE SET teacher_id = excluded.teacher_id
	`, subjectID, teacherID)

	if err != nil {
		http.Error(w, "Could not assign subject head. The teacher may already be Head of another subject.", http.StatusConflict)
		return
	}

	http.Redirect(w, r, "/subject-heads?message=Subject+Head+assigned+successfully", http.StatusSeeOther)
}

func (h *SubjectHeadHandler) Remove(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	subjectID, err := strconv.Atoi(r.FormValue("subject_id"))
	if err != nil || subjectID < 1 {
		http.Error(w, "Invalid subject ID", http.StatusBadRequest)
		return
	}

	result, err := h.DB.Exec(`
		DELETE FROM subject_heads
		WHERE subject_id = ?
	`, subjectID)

	if err != nil {
		http.Error(w, "Could not remove subject head", http.StatusConflict)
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

	http.Redirect(w, r, "/subject-heads?message=Subject+Head+removed+successfully", http.StatusSeeOther)
}
