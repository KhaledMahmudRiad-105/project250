package handlers

import (
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"
)

const maxBodyBytes = 12 << 20 // 12 MB (photo uploads and CSV imports included)

// isPublic lists the only paths a logged-out visitor may open.
func isPublic(path string) bool {
	return path == "/login" || strings.HasPrefix(path, "/login/") ||
		strings.HasPrefix(path, "/static/") || path == "/health" || path == "/lang"
}

// secureHeaders adds a few cheap browser protections to every response.
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// loadUser puts the signed-in user (if any) into the request context.
func (a *App) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := a.userFromSession(r); u != nil {
			r = withValue(r, userKey, u)
		}
		next.ServeHTTP(w, r)
	})
}

// csrf gives every browser a random token cookie and checks that each POST
// form sends the same token back in its hidden csrf_token field. Another site
// cannot read our cookie, so it cannot build a valid form.
func (a *App) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, err := r.Cookie(csrfCookie); err == nil && len(c.Value) >= 32 {
			token = c.Value
		} else {
			token = randomToken(32)
			http.SetCookie(w, &http.Cookie{
				Name: csrfCookie, Value: token, Path: "/", HttpOnly: true,
				SameSite: http.SameSiteLaxMode, Secure: a.Config.SecureCookies,
			})
		}
		r = withValue(r, csrfKey, token)

		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
			var err error
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				err = r.ParseMultipartForm(maxBodyBytes)
			} else {
				err = r.ParseForm()
			}
			if err != nil {
				a.fail(w, r, http.StatusBadRequest, "The form could not be read (it may be too large).")
				return
			}
			sent := r.PostForm.Get("csrf_token")
			if subtle.ConstantTimeCompare([]byte(sent), []byte(token)) != 1 {
				a.fail(w, r, http.StatusForbidden,
					"Your form has expired. Go back, reload the page and try again.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requireLogin blocks everything except public paths for logged-out visitors,
// and sends users who must change their password to the password page.
func (a *App) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublic(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		u := currentUser(r)
		if u == nil {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
			} else {
				a.fail(w, r, http.StatusUnauthorized, "Please sign in first.")
			}
			return
		}
		if u.MustChange && r.URL.Path != "/password" && r.URL.Path != "/logout" {
			setFlash(w, "warn", "Please choose a new password before continuing.")
			http.Redirect(w, r, "/password", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// only allows the handler for the given roles (RequireRole).
func (a *App) only(roles []string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if !slices.Contains(roles, u.Role) {
			a.forbidden(w, r)
			return
		}
		h(w, r)
	}
}
