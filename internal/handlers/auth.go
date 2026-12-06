package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

const (
	maxFailedLogins = 5
	lockDuration    = 10 * time.Minute
	minPasswordLen  = 8
)

// portal describes one of the separate login pages.
type portal struct {
	Role  string
	Title string
	Hint  string // what to type as username
}

var portals = map[string]portal{
	"admin":   {"admin", "Admin login", "Username"},
	"teacher": {"teacher", "Teacher login", "Username or email"},
	"student": {"student", "Student login", "Student ID (e.g. S0241) or class-roll (e.g. 5-12)"},
	"parent":  {"parent", "Parent login", "Username"},
}

func hashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

func checkPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// dummyHash is compared when the username does not exist, so a wrong username
// takes as long as a wrong password (attackers cannot discover usernames by timing).
var dummyHash, _ = hashPassword("not-a-real-password")

// LoginChoose is the landing page at /login: Admin / Teacher / Student / Parent.
func (a *App) LoginChoose(w http.ResponseWriter, r *http.Request) {
	if currentUser(r) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, r, http.StatusOK, "login_choose", View{Title: "Sign in"})
}

// LoginForm shows the login page for one portal.
func (a *App) LoginForm(w http.ResponseWriter, r *http.Request) {
	p, ok := portals[r.PathValue("role")]
	if !ok {
		a.notFound(w, r)
		return
	}
	if currentUser(r) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, r, http.StatusOK, "login", View{Title: p.Title, Data: p})
}

// Login checks the username and password for one portal.
func (a *App) Login(w http.ResponseWriter, r *http.Request) {
	p, ok := portals[r.PathValue("role")]
	if !ok {
		a.notFound(w, r)
		return
	}
	username := formText(r, "username")
	password := r.FormValue("password")

	fail := func(message string) {
		a.render(w, r, http.StatusUnauthorized, "login", View{
			Title: p.Title, Data: p,
			Form:   map[string]string{"username": username},
			Errors: map[string]string{"login": message},
		})
	}
	const wrong = "Wrong username or password."

	if username == "" || password == "" {
		fail("Enter your username and password.")
		return
	}

	u, err := a.Store.FindLoginUser(username)
	if errors.Is(err, store.ErrNotFound) {
		checkPassword(dummyHash, password) // same work as a real check
		fail(wrong)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	if u.Locked() {
		fail("Too many failed attempts. This account is locked for a few minutes; try again later.")
		return
	}

	// Wrong password, or the right account used on the wrong portal
	// (a student cannot sign in at /login/admin): both count as a failure.
	if !checkPassword(u.PasswordHash, password) || u.Role != p.Role {
		locked, err := a.Store.RecordLoginFailure(u.ID, maxFailedLogins, lockDuration)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if locked {
			fail("Too many failed attempts. This account is locked for 10 minutes.")
			return
		}
		fail(wrong)
		return
	}

	if !u.Active {
		fail("This account has been deactivated. Please contact the school administrator.")
		return
	}

	if err := a.Store.RecordLoginSuccess(u.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.Store.DeleteExpiredSessions()
	if err := a.startSession(w, u.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.auditAs(u, "login", "user", u.ID, p.Role+" portal")

	if u.MustChange {
		http.Redirect(w, r, "/password", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// Logout destroys the session.
func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	role := "admin"
	if u := currentUser(r); u != nil {
		role = u.Role
	}
	a.endSession(w, r)
	a.redirect(w, r, "/login/"+role, "You have been signed out.")
}

// PasswordForm lets any signed-in user change their own password.
func (a *App) PasswordForm(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "password", View{Title: "Change password"})
}

func (a *App) PasswordChange(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	current := r.FormValue("current_password")
	next := r.FormValue("new_password")
	confirm := r.FormValue("confirm_password")

	errs := fieldErrors{}
	if !checkPassword(u.PasswordHash, current) {
		errs["current_password"] = "Your current password is not correct."
	}
	if msg := passwordProblem(next); msg != "" {
		errs["new_password"] = msg
	} else if next == current {
		errs["new_password"] = "Choose a password different from the current one."
	}
	if next != confirm {
		errs["confirm_password"] = "The two new passwords do not match."
	}
	if errs.any() {
		a.render(w, r, http.StatusUnprocessableEntity, "password", View{Title: "Change password", Errors: errs})
		return
	}

	hash, err := hashPassword(next)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := a.Store.SetPassword(u.ID, hash, false); err != nil {
		a.serverError(w, r, err)
		return
	}
	// Sign out other devices, then start a fresh session here.
	a.Store.DeleteUserSessions(u.ID)
	if err := a.startSession(w, u.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "change_password", "user", u.ID, "")
	a.redirect(w, r, "/", "Your password has been changed.")
}

// passwordProblem returns why a new password is not acceptable ("" if fine).
func passwordProblem(p string) string {
	switch {
	case len(p) < minPasswordLen:
		return "Use at least 8 characters."
	case len(p) > 72:
		return "Use at most 72 characters."
	case strings.TrimSpace(p) == "":
		return "The password cannot be only spaces."
	}
	return ""
}

// SeedAdmin creates the first admin account when there is none.
// The password comes from ADMIN_PASSWORD, or a random one is printed once.
func (a *App) SeedAdmin(username, password string) error {
	n, err := a.Store.CountAdmins()
	if err != nil || n > 0 {
		return err
	}
	if username == "" {
		username = "admin"
	}
	generated := password == ""
	if generated {
		password = randomToken(9)
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	_, err = a.Store.CreateUser(store.User{Username: username, Role: "admin", MustChange: true}, hash)
	if err != nil {
		return err
	}
	if generated {
		log.Printf("FIRST ADMIN CREATED  username=%s  password=%s  (shown only once; you must change it at first sign-in)", username, password)
	} else {
		log.Printf("First admin created: username=%s (password from ADMIN_PASSWORD; change it at first sign-in)", username)
	}
	return nil
}

// auditAs records an action for a user who is not in the request context yet (login).
func (a *App) auditAs(u store.User, action, entity string, id int64, details string) {
	if err := a.Store.AddAudit(u.ID, u.Username, action, entity, id, details); err != nil {
		log.Printf("audit log: %v", err)
	}
}
