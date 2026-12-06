package handlers

import "net/http"

// Dashboard shows the cards the signed-in role may use, grouped by section.
func (a *App) Dashboard(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	a.render(w, r, http.StatusOK, "dashboard", View{
		Title: "Dashboard",
		Data:  map[string]any{"Sections": sectionsFor(u.Role)},
	})
}
