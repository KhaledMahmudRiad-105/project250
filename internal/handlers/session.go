package handlers

import (
	"net/http"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// Temporary until login is added: nobody is signed in and there is no CSRF token.
func currentUser(r *http.Request) *store.User { return nil }
func csrfToken(r *http.Request) string        { return "" }
