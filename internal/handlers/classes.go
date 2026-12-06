package handlers

import (
	"errors"
	"net/http"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// ClassesPage shows classes, sections, class teachers and the principal / vice-principal.
func (a *App) ClassesPage(w http.ResponseWriter, r *http.Request) {
	a.renderClasses(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderClasses(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	classes, err := a.Store.ListClasses()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	teachers, err := a.Store.TeacherOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	roles, err := a.Store.SchoolRoles()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "classes", View{
		Title: "Classes and subjects", Form: form, Errors: errs,
		Data: map[string]any{"Classes": classes, "Teachers": teachers, "Roles": roles},
	})
}

func (a *App) ClassCreate(w http.ResponseWriter, r *http.Request) {
	name := formText(r, "name")
	errs := fieldErrors{}
	errs.required("name", name, "Class name")
	errs.maxLen("name", name, 50, "Class name")
	if !errs.any() {
		id, err := a.Store.CreateClass(name)
		if store.IsUnique(err) {
			errs["name"] = "A class with this name already exists."
		} else if err != nil {
			a.serverError(w, r, err)
			return
		} else {
			a.audit(r, "create", "class", id, name)
			a.redirect(w, r, "/classes", "Class "+name+" added.")
			return
		}
	}
	a.renderClasses(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
}

func (a *App) ClassRename(w http.ResponseWriter, r *http.Request) {
	id, name := formID(r, "id"), formText(r, "name")
	if name == "" || len(name) > 50 {
		a.redirectError(w, r, "/classes", "Enter a class name (up to 50 characters).")
		return
	}
	err := a.Store.RenameClass(id, name)
	switch {
	case store.IsUnique(err):
		a.redirectError(w, r, "/classes", "A class with this name already exists.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "update", "class", id, name)
		a.redirect(w, r, "/classes", "Class renamed.")
	}
}

func (a *App) ClassDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteClass(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, "/classes", "Only an empty class (no students, subjects, sections or class teacher) can be deleted.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "class", id, "")
		a.redirect(w, r, "/classes", "Class deleted.")
	}
}

func (a *App) ClassTeacherSet(w http.ResponseWriter, r *http.Request) {
	classID, teacherID := formID(r, "class_id"), formID(r, "teacher_id")
	if classID == 0 || teacherID == 0 {
		a.redirectError(w, r, "/classes", "Choose a teacher.")
		return
	}
	err := a.Store.SetClassTeacher(classID, teacherID)
	switch {
	case errors.Is(err, store.ErrTaken):
		a.redirectError(w, r, "/classes", "That teacher is already the class teacher of another class.")
	case store.IsForeignKey(err):
		a.redirectError(w, r, "/classes", "Choose an existing class and teacher.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "assign", "class_teacher", classID, "teacher "+r.FormValue("teacher_id"))
		a.redirect(w, r, "/classes", "Class teacher saved.")
	}
}

func (a *App) ClassTeacherRemove(w http.ResponseWriter, r *http.Request) {
	classID := formID(r, "class_id")
	if err := a.Store.RemoveClassTeacher(classID); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "remove", "class_teacher", classID, "")
	a.redirect(w, r, "/classes", "Class teacher removed.")
}

func (a *App) SectionCreate(w http.ResponseWriter, r *http.Request) {
	classID, name := formID(r, "class_id"), formText(r, "name")
	if classID == 0 || name == "" || len(name) > 10 {
		a.redirectError(w, r, "/classes", "Enter a short section name such as A or B.")
		return
	}
	err := a.Store.CreateSection(classID, name)
	switch {
	case store.IsUnique(err):
		a.redirectError(w, r, "/classes", "That section already exists in this class.")
	case store.IsForeignKey(err):
		a.redirectError(w, r, "/classes", "Choose an existing class.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "create", "section", classID, name)
		a.redirect(w, r, "/classes", "Section "+name+" added.")
	}
}

func (a *App) SectionDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteSection(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, "/classes", "Move the students out of this section first.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "section", id, "")
		a.redirect(w, r, "/classes", "Section deleted.")
	}
}

func validSchoolRole(role string) bool { return role == "principal" || role == "vice_principal" }

func (a *App) SchoolRoleSet(w http.ResponseWriter, r *http.Request) {
	role, teacherID := r.FormValue("role"), formID(r, "teacher_id")
	if !validSchoolRole(role) || teacherID == 0 {
		a.redirectError(w, r, "/classes", "Choose a teacher.")
		return
	}
	err := a.Store.SetSchoolRole(role, teacherID)
	switch {
	case errors.Is(err, store.ErrTaken):
		a.redirectError(w, r, "/classes", "One teacher cannot be both principal and vice-principal.")
	case store.IsForeignKey(err):
		a.redirectError(w, r, "/classes", "Choose an existing teacher.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "assign", role, teacherID, "")
		a.redirect(w, r, "/classes", "Saved.")
	}
}

func (a *App) SchoolRoleRemove(w http.ResponseWriter, r *http.Request) {
	role := r.FormValue("role")
	if !validSchoolRole(role) {
		a.notFound(w, r)
		return
	}
	if err := a.Store.RemoveSchoolRole(role); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "remove", role, 0, "")
	a.redirect(w, r, "/classes", "Removed.")
}
