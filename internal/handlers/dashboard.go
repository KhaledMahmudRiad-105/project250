package handlers

import "net/http"

// Dashboard shows the cards the signed-in role may use, grouped by section.
// Admins also get the stats strip.
func (a *App) Dashboard(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	data := map[string]any{"Sections": sectionsFor(u.Role)}

	if u.Role == "admin" {
		stats, err := a.Store.DashboardStats(today())
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Stats"] = stats
	}

	a.render(w, r, http.StatusOK, "dashboard", View{Title: "Dashboard", Data: data})
}

// Settings lets every user pick the language (cookie) and theme (localStorage).
func (a *App) Settings(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "settings", View{Title: "Settings"})
}
