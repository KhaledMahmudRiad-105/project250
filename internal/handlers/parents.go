package handlers

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

func (a *App) ParentsList(w http.ResponseWriter, r *http.Request) {
	a.renderParents(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderParents(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	q := r.URL.Query().Get("q")
	parents, page, err := a.Store.ListParents(store.ParentFilter{Query: q, Page: pageParam(r), PerPage: perPage})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "parents", View{
		Title: "Parents", Form: form, Errors: errs,
		Data: map[string]any{"Parents": parents, "Query": q,
			"Pager": newPager(r, page.Number, page.Pages(), page.Total)},
	})
}

func readParentForm(r *http.Request, id int64) (store.Parent, fieldErrors) {
	p := store.Parent{ID: id, Name: formText(r, "name"), Phone: formText(r, "phone"),
		Email: formText(r, "email"), Address: formText(r, "address")}
	errs := fieldErrors{}
	errs.required("name", p.Name, "Name")
	errs.maxLen("name", p.Name, 100, "Name")
	if p.Phone != "" && !phonePattern.MatchString(p.Phone) {
		errs["phone"] = "Enter a valid phone number."
	}
	if p.Email != "" {
		if _, err := mail.ParseAddress(p.Email); err != nil {
			errs["email"] = "Enter a valid email address."
		}
	}
	errs.maxLen("address", p.Address, 200, "Address")
	return p, errs
}

func (a *App) ParentCreate(w http.ResponseWriter, r *http.Request) {
	p, errs := readParentForm(r, 0)
	if errs.any() {
		a.renderParents(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
		return
	}
	id, err := a.Store.CreateParent(p)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "parent", id, p.Name)
	a.redirect(w, r, "/parents/edit?id="+strconv.FormatInt(id, 10), "Parent added. Now link their children.")
}

func (a *App) ParentEditForm(w http.ResponseWriter, r *http.Request) {
	p, err := a.Store.GetParent(queryID(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	form := map[string]string{"id": strconv.FormatInt(p.ID, 10), "name": p.Name,
		"phone": p.Phone, "email": p.Email, "address": p.Address}
	a.renderParentForm(w, r, http.StatusOK, p, form, nil)
}

func (a *App) renderParentForm(w http.ResponseWriter, r *http.Request, status int, p store.Parent, form map[string]string, errs fieldErrors) {
	children, err := a.Store.ParentChildren(p.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "parent_form", View{
		Title: "Edit parent", Form: form, Errors: errs,
		Data: map[string]any{"Parent": p, "Children": children},
	})
}

func (a *App) ParentUpdate(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	existing, err := a.Store.GetParent(id)
	if err != nil {
		a.notFound(w, r)
		return
	}
	p, errs := readParentForm(r, id)
	if errs.any() {
		a.renderParentForm(w, r, http.StatusUnprocessableEntity, existing, formValues(r), errs)
		return
	}
	if err := a.Store.UpdateParent(p); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "update", "parent", id, p.Name)
	a.redirect(w, r, "/parents/edit?id="+strconv.FormatInt(id, 10), "Parent updated.")
}

func (a *App) ParentDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteParent(id)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "delete", "parent", id, "")
	a.redirect(w, r, "/parents", "Parent deleted.")
}

// ParentLinkChild links a parent to a student by student ID.
func (a *App) ParentLinkChild(w http.ResponseWriter, r *http.Request) {
	parentID, studentID := formID(r, "parent_id"), formID(r, "student_id")
	target := "/parents/edit?id=" + strconv.FormatInt(parentID, 10)
	relation := r.FormValue("relation")
	if relation != "mother" && relation != "father" {
		relation = "guardian"
	}
	if _, err := a.Store.GetStudent(studentID); err != nil {
		a.redirectError(w, r, target, "No student with that ID. The ID is shown on the Students page.")
		return
	}
	err := a.Store.LinkChild(parentID, studentID, relation)
	if store.IsForeignKey(err) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "link", "parent_student", parentID, "student "+r.FormValue("student_id"))
	a.redirect(w, r, target, "Child linked.")
}

func (a *App) ParentUnlinkChild(w http.ResponseWriter, r *http.Request) {
	parentID, studentID := formID(r, "parent_id"), formID(r, "student_id")
	if err := a.Store.UnlinkChild(parentID, studentID); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "unlink", "parent_student", parentID, "student "+r.FormValue("student_id"))
	a.redirect(w, r, "/parents/edit?id="+strconv.FormatInt(parentID, 10), "Child unlinked.")
}

// Directory lists students with class, guardian and parent contacts.
func (a *App) Directory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.StudentFilter{Query: q.Get("q"), ClassID: parseID(q.Get("class_id")), Page: pageParam(r), PerPage: perPage}
	entries, page, err := a.Store.Directory(f)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "directory", View{
		Title: "Directory",
		Data: map[string]any{"Entries": entries, "Classes": classes, "Query": f.Query, "ClassID": f.ClassID,
			"Pager": newPager(r, page.Number, page.Pages(), page.Total)},
	})
}

// Birthdays lists birthdays in the next 30 days.
func (a *App) Birthdays(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.UpcomingBirthdays(today(), 30, 0)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "birthdays", View{Title: "Birthdays", Data: list})
}
