package handlers

import (
	"log"
	"net/http"
)

// audit records who changed what. A failure is logged but never blocks the user.
func (a *App) audit(r *http.Request, action, entity string, entityID int64, details string) {
	var userID int64
	username := "system"
	if u := currentUser(r); u != nil {
		userID, username = u.ID, u.Username
	}
	if err := a.Store.AddAudit(userID, username, action, entity, entityID, details); err != nil {
		log.Printf("audit log: %v", err)
	}
}
