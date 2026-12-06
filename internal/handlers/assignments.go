package handlers

import (
	"errors"
	"net/http"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// assignResult turns a store error into the right message and redirect.
func (a *App) assignResult(w http.ResponseWriter, r *http.Request, target string, err error, ok, inUse string) {
	switch {
	case errors.Is(err, store.ErrNotQualified):
		a.redirectError(w, r, target, "That teacher is not assigned to this subject. Add it on the Teacher subjects page first.")
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, target, inUse)
	case errors.Is(err, store.ErrNotFound):
		a.redirectError(w, r, target, "That assignment no longer exists.")
	case store.IsForeignKey(err):
		a.redirectError(w, r, target, "Choose an existing teacher, subject and class.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.redirect(w, r, target, ok)
	}
}

// ---------- teacher subjects ----------

func (a *App) TeacherSubjectsList(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.ListTeacherSubjects()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	teachers, err := a.Store.TeacherOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	subjects, err := a.Store.SubjectOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "teacher_subjects", View{
		Title: "Teacher subjects",
		Data:  map[string]any{"Assignments": list, "Teachers": teachers, "Subjects": subjects},
	})
}

func (a *App) TeacherSubjectAssign(w http.ResponseWriter, r *http.Request) {
	teacherID, subjectID := formID(r, "teacher_id"), formID(r, "subject_id")
	if teacherID == 0 || subjectID == 0 {
		a.redirectError(w, r, "/teacher-subjects", "Choose a teacher and a subject.")
		return
	}
	err := a.Store.AssignTeacherSubject(teacherID, subjectID)
	if err == nil {
		a.audit(r, "assign", "teacher_subject", teacherID, "subject "+r.FormValue("subject_id"))
	}
	a.assignResult(w, r, "/teacher-subjects", err, "Subject assigned to teacher.", "")
}

func (a *App) TeacherSubjectRemove(w http.ResponseWriter, r *http.Request) {
	teacherID := formID(r, "teacher_id")
	err := a.Store.RemoveTeacherSubject(teacherID, formID(r, "subject_id"))
	if err == nil {
		a.audit(r, "remove", "teacher_subject", teacherID, "subject "+r.FormValue("subject_id"))
	}
	a.assignResult(w, r, "/teacher-subjects", err, "Assignment removed.",
		"This teacher heads or teaches this subject in a class. Remove that first.")
}

// ---------- subject heads ----------

func (a *App) SubjectHeadsList(w http.ResponseWriter, r *http.Request) {
	heads, err := a.Store.ListSubjectHeads()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	pairs, err := a.Store.ListTeacherSubjects()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "subject_heads", View{
		Title: "Subject heads",
		Data:  map[string]any{"Heads": heads, "Pairs": pairs},
	})
}

func (a *App) SubjectHeadAssign(w http.ResponseWriter, r *http.Request) {
	subjectID, teacherID := formID(r, "subject_id"), formID(r, "teacher_id")
	err := a.Store.SetSubjectHead(subjectID, teacherID)
	if err == nil {
		a.audit(r, "assign", "subject_head", subjectID, "teacher "+r.FormValue("teacher_id"))
	}
	a.assignResult(w, r, "/subject-heads", err, "Subject head saved.", "")
}

func (a *App) SubjectHeadRemove(w http.ResponseWriter, r *http.Request) {
	subjectID := formID(r, "subject_id")
	err := a.Store.RemoveSubjectHead(subjectID)
	if err == nil {
		a.audit(r, "remove", "subject_head", subjectID, "")
	}
	a.assignResult(w, r, "/subject-heads", err, "Subject head removed.", "")
}

// ---------- class subjects ----------

func (a *App) ClassSubjectsList(w http.ResponseWriter, r *http.Request) {
	classID := queryID(r, "class_id")
	list, err := a.Store.ListClassSubjects(classID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	subjects, err := a.Store.SubjectOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "class_subjects", View{
		Title: "Class subjects",
		Data: map[string]any{"ClassSubjects": list, "Classes": classes,
			"Subjects": subjects, "ClassID": classID},
	})
}

func (a *App) ClassSubjectAssign(w http.ResponseWriter, r *http.Request) {
	classID, subjectID := formID(r, "class_id"), formID(r, "subject_id")
	if classID == 0 || subjectID == 0 {
		a.redirectError(w, r, back(r, "/class-subjects"), "Choose a class and a subject.")
		return
	}
	err := a.Store.AssignClassSubject(classID, subjectID)
	if err == nil {
		a.audit(r, "assign", "class_subject", classID, "subject "+r.FormValue("subject_id"))
	}
	a.assignResult(w, r, back(r, "/class-subjects"), err, "Subject added to class.", "")
}

func (a *App) ClassSubjectRemove(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.RemoveClassSubject(id)
	if err == nil {
		a.audit(r, "remove", "class_subject", id, "")
	}
	a.assignResult(w, r, back(r, "/class-subjects"), err, "Subject removed from class.",
		"Teachers are assigned to this subject in this class. Remove them first.")
}

// ---------- subject teachers per class ----------

func (a *App) ClassSubjectTeachersList(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.ListClassSubjectTeachers()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classSubjects, err := a.Store.ListClassSubjects(0)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	pairs, err := a.Store.ListTeacherSubjects()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "class_subject_teachers", View{
		Title: "Subject teachers",
		Data:  map[string]any{"Assignments": list, "ClassSubjects": classSubjects, "Pairs": pairs},
	})
}

func (a *App) ClassSubjectTeacherAssign(w http.ResponseWriter, r *http.Request) {
	csID, teacherID := formID(r, "class_subject_id"), formID(r, "teacher_id")
	err := a.Store.AssignClassSubjectTeacher(csID, teacherID)
	if err == nil {
		a.audit(r, "assign", "class_subject_teacher", csID, "teacher "+r.FormValue("teacher_id"))
	}
	a.assignResult(w, r, "/class-subject-teachers", err, "Teacher assigned.", "")
}

func (a *App) ClassSubjectTeacherRemove(w http.ResponseWriter, r *http.Request) {
	csID := formID(r, "class_subject_id")
	err := a.Store.RemoveClassSubjectTeacher(csID, formID(r, "teacher_id"))
	if err == nil {
		a.audit(r, "remove", "class_subject_teacher", csID, "teacher "+r.FormValue("teacher_id"))
	}
	a.assignResult(w, r, "/class-subject-teachers", err, "Teacher removed.", "")
}
