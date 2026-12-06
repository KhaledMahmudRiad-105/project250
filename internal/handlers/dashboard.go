package handlers

import (
	"net/http"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// Dashboard shows the cards the signed-in role may use, grouped by section,
// plus upcoming events, pinned notices and birthdays. Admins also get the stats strip.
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

	in30 := time.Now().AddDate(0, 0, 30).Format("2006-01-02")
	events, err := a.Store.Events(today(), in30)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if len(events) > 5 {
		events = events[:5]
	}
	data["Events"] = events

	notices, err := a.visibleNotices(u, true)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data["Notices"] = notices

	// Birthday widget: next 7 days, for the classes this user belongs to.
	classes, err := a.readerClasses(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if classes == nil {
		data["Birthdays"], err = a.Store.UpcomingBirthdays(today(), 7, 0)
	} else {
		var all []store.Birthday
		for _, id := range classes {
			list, e := a.Store.UpcomingBirthdays(today(), 7, id)
			if e != nil {
				err = e
			}
			all = append(all, list...)
		}
		data["Birthdays"] = all
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	a.render(w, r, http.StatusOK, "dashboard", View{Title: "Dashboard", Data: data})
}

// Settings lets every user pick the language (cookie) and theme (localStorage).
func (a *App) Settings(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "settings", View{Title: "Settings"})
}
