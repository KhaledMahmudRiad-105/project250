package handlers

import (
	"net/http"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// myStudent returns the student whose pages a student or parent is looking at.
// Students always see themselves. Parents see one of their linked children
// (chosen with ?student=ID); they can never pick a child that is not theirs.
// ok is false when a response has already been written.
func (a *App) myStudent(w http.ResponseWriter, r *http.Request) (st store.Student, children []store.Child, ok bool) {
	u := currentUser(r)
	switch u.Role {
	case "student":
		st, err := a.Store.GetStudent(u.StudentID)
		if err != nil {
			a.serverError(w, r, err)
			return st, nil, false
		}
		return st, nil, true

	case "parent":
		children, err := a.Store.ParentChildren(u.ParentID)
		if err != nil {
			a.serverError(w, r, err)
			return st, nil, false
		}
		if len(children) == 0 {
			a.fail(w, r, http.StatusNotFound,
				"No children are linked to your account yet. Please contact the school office.")
			return st, nil, false
		}
		wanted := queryID(r, "student")
		for _, c := range children {
			if c.ID == wanted {
				return c.Student, children, true
			}
		}
		return children[0].Student, children, true
	}

	a.forbidden(w, r)
	return st, nil, false
}

// MyProfile shows the student's own profile (or a parent's child).
func (a *App) MyProfile(w http.ResponseWriter, r *http.Request) {
	st, children, ok := a.myStudent(w, r)
	if !ok {
		return
	}
	a.renderProfile(w, r, st, children)
}
