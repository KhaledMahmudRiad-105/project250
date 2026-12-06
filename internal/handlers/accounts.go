package handlers

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// studentUsername is the rule for student login names: S + zero-padded student ID.
func studentUsername(studentID int64) string {
	return fmt.Sprintf("S%04d", studentID)
}

func (a *App) AccountsList(w http.ResponseWriter, r *http.Request) {
	a.renderAccounts(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderAccounts(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	q := r.URL.Query()
	users, page, err := a.Store.ListUsers(store.UserFilter{
		Query: q.Get("q"), Role: q.Get("role"), Page: pageParam(r), PerPage: perPage,
	})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	teachers, err := a.Store.TeachersWithoutAccount()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	without, err := a.Store.StudentsWithoutAccount()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	parents, err := a.Store.ParentsWithoutAccount()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "accounts", View{
		Title: "Accounts", Form: form, Errors: errs,
		Data: map[string]any{
			"Users": users, "Query": q.Get("q"), "Role": q.Get("role"),
			"Pager":                  newPager(r, page.Number, page.Pages(), page.Total),
			"TeachersWithoutAccount": teachers,
			"StudentsWithoutAccount": len(without),
			"ParentsWithoutAccount":  parents,
		},
	})
}

// AccountCreate makes one admin, teacher, student or parent account.
func (a *App) AccountCreate(w http.ResponseWriter, r *http.Request) {
	u := store.User{Role: r.FormValue("role"), Username: formText(r, "username"), MustChange: true}
	password := r.FormValue("password")
	errs := fieldErrors{}

	switch u.Role {
	case "admin":
	case "teacher":
		u.TeacherID = formID(r, "teacher_id")
		if u.TeacherID == 0 {
			errs["teacher_id"] = "Choose a teacher."
		} else if u.Username == "" {
			if t, err := a.Store.GetTeacher(u.TeacherID); err == nil && t.Email != "" {
				u.Username = t.Email
			}
		}
	case "student":
		u.StudentID = formID(r, "student_id")
		if _, err := a.Store.GetStudent(u.StudentID); err != nil {
			errs["student_id"] = "Enter an existing student ID (shown on the Students page)."
		} else if u.Username == "" {
			u.Username = studentUsername(u.StudentID)
		}
	case "parent":
		u.ParentID = formID(r, "parent_id")
		if u.ParentID == 0 {
			errs["parent_id"] = "Choose a parent."
		}
	default:
		errs["role"] = "Choose a role."
	}

	errs.required("username", u.Username, "Username")
	errs.maxLen("username", u.Username, 100, "Username")
	if u.Username != "" {
		if taken, err := a.Store.UsernameTaken(u.Username); err != nil {
			a.serverError(w, r, err)
			return
		} else if taken {
			errs["username"] = "This username is already used."
		}
	}
	generated := password == ""
	if generated {
		password = randomToken(6)
	} else if msg := passwordProblem(password); msg != "" {
		errs["password"] = msg
	}
	if errs.any() {
		a.renderAccounts(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
		return
	}

	hash, err := hashPassword(password)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	id, err := a.Store.CreateUser(u, hash)
	if store.IsUnique(err) {
		errs["username"] = "That person already has an account, or the username is taken."
		a.renderAccounts(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "user", id, u.Role+" "+u.Username)
	msg := "Account " + u.Username + " created."
	if generated {
		msg += " Temporary password: " + password + " (shown once; they must change it at first sign-in)."
	}
	a.redirect(w, r, "/accounts", msg)
}

// AccountResetPassword gives the account a new temporary password.
func (a *App) AccountResetPassword(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	target, err := a.Store.GetUser(id)
	if err != nil {
		a.notFound(w, r)
		return
	}
	password := randomToken(6)
	hash, err := hashPassword(password)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := a.Store.SetPassword(id, hash, true); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.Store.DeleteUserSessions(id)
	a.audit(r, "reset_password", "user", id, target.Username)
	a.redirect(w, r, back(r, "/accounts"),
		"New temporary password for "+target.Username+": "+password+" (shown once; must be changed at next sign-in).")
}

// AccountSetActive deactivates or re-activates an account.
func (a *App) AccountSetActive(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	active := r.FormValue("active") == "1"
	if !active && id == currentUser(r).ID {
		a.redirectError(w, r, back(r, "/accounts"), "You cannot deactivate your own account.")
		return
	}
	err := a.Store.SetActive(id, active)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	action := "deactivate"
	if active {
		action = "activate"
	}
	a.audit(r, action, "user", id, "")
	a.redirect(w, r, back(r, "/accounts"), "Account "+action+"d.")
}

// AccountsBulkStudents creates an account for every student who has none and
// downloads the one-time password list as CSV. Rule: username = S + student ID,
// password = random 8 characters, must be changed at first sign-in.
func (a *App) AccountsBulkStudents(w http.ResponseWriter, r *http.Request) {
	students, err := a.Store.StudentsWithoutAccount()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if len(students) == 0 {
		a.redirectError(w, r, "/accounts", "Every student already has an account.")
		return
	}

	// bcrypt is deliberately slow, so hash the passwords on all CPU cores.
	passwords := make([]string, len(students))
	hashes := make([]string, len(students))
	var wg sync.WaitGroup
	jobs := make(chan int)
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				passwords[i] = randomToken(6)
				hashes[i], _ = hashPassword(passwords[i])
			}
		}()
	}
	for i := range students {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	tx, err := a.DB.Begin()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer tx.Rollback()
	for i, st := range students {
		if hashes[i] == "" {
			a.serverError(w, r, errors.New("hashing failed"))
			return
		}
		_, err := tx.Exec(`INSERT INTO users (username, password_hash, role, student_id, must_change_password)
			VALUES (?, ?, 'student', ?, 1)`, studentUsername(st.ID), hashes[i], st.ID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "bulk_create", "user", 0, strconv.Itoa(len(students))+" student accounts")

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="student-accounts-one-time-passwords.csv"`)
	out := csv.NewWriter(w)
	out.Write([]string{"username", "temporary_password", "name", "class", "roll"})
	for i, st := range students {
		out.Write([]string{studentUsername(st.ID), passwords[i], st.Name, st.ClassName, st.RollNumber})
	}
	out.Flush()
}
