package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

const (
	sessionCookie   = "session"
	csrfCookie      = "csrf_token"
	sessionLifetime = 12 * time.Hour
)

type ctxKey string

const (
	userKey ctxKey = "user"
	csrfKey ctxKey = "csrf"
)

// randomToken returns n random bytes as URL-safe text.
func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // the OS random source never fails in practice
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashToken signs a session token with SESSION_SECRET. Only this hash is stored.
func (a *App) hashToken(token string) string {
	mac := hmac.New(sha256.New, []byte(a.Config.SessionSecret))
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// startSession creates a session row and sends the HttpOnly cookie.
func (a *App) startSession(w http.ResponseWriter, userID int64) error {
	token := randomToken(32)
	expires := time.Now().Add(sessionLifetime)
	err := a.Store.CreateSession(a.hashToken(token), userID, expires.UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,                 // JavaScript cannot read it
		SameSite: http.SameSiteLaxMode, // not sent on cross-site POSTs
		Secure:   a.Config.SecureCookies,
	})
	return nil
}

// endSession deletes the session row and clears the cookie.
func (a *App) endSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		a.Store.DeleteSession(a.hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
}

// userFromSession looks up the signed-in user (nil when logged out).
func (a *App) userFromSession(r *http.Request) *store.User {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	u, err := a.Store.UserBySession(a.hashToken(c.Value))
	if err != nil {
		return nil
	}
	return &u
}

// currentUser returns the signed-in user stored in the request context.
func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(userKey).(*store.User)
	return u
}

// csrfToken returns the token that every POST form must send back.
func csrfToken(r *http.Request) string {
	t, _ := r.Context().Value(csrfKey).(string)
	return t
}

func withValue(r *http.Request, key ctxKey, value any) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), key, value))
}
