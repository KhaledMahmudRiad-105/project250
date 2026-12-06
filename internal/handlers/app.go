// Package handlers contains the HTTP handlers. They read the request, call
// internal/store for data, and render a template inside the shared layout.
package handlers

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// Config holds settings read from the environment / .env file.
type Config struct {
	SessionSecret string // used to sign session tokens before they are stored
	UploadDir     string // where student photos are saved
	DBPath        string // used by the backup download
	SecureCookies bool   // set true when the site runs behind HTTPS
	TemplateDir   string
}

// App holds everything the handlers need.
type App struct {
	DB     *sql.DB
	Store  *store.Store
	Config Config
	pages  map[string]*template.Template
}

// New parses every template once at startup.
func New(database *sql.DB, cfg Config) (*App, error) {
	if cfg.TemplateDir == "" {
		cfg.TemplateDir = "templates"
	}
	a := &App{DB: database, Store: store.New(database), Config: cfg}
	assetVersion = hashFiles(filepath.Join(filepath.Dir(cfg.TemplateDir), "static", "css", "app.css"),
		filepath.Join(filepath.Dir(cfg.TemplateDir), "static", "js", "app.js"))
	if err := a.loadTemplates(); err != nil {
		return nil, err
	}
	return a, nil
}

// assetVersion is a short hash of the CSS and JS files (see the "asset" function).
var assetVersion = "1"

func hashFiles(paths ...string) string {
	h := sha256.New()
	for _, p := range paths {
		if data, err := os.ReadFile(p); err == nil {
			h.Write(data)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:10]
}

var templateFuncs = template.FuncMap{
	"add": func(a, b int) int { return a + b },
	"pct": func(f float64) string { return fmt.Sprintf("%.1f%%", f) },
	"num": func(f float64) string {
		if f == float64(int64(f)) {
			return fmt.Sprintf("%d", int64(f))
		}
		return fmt.Sprintf("%.2f", f)
	},
	"money": func(f float64) string { return fmt.Sprintf("৳%.2f", f) },
	"datetime": func(s string) string {
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05Z"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.Local().Format("2 Jan 2006, 15:04")
			}
		}
		return s
	},
	"str": func(v any) string { return fmt.Sprint(v) },
	// asset adds ?v=<content hash> to a CSS/JS link, so after an update the
	// browser downloads the new file instead of using an old cached copy.
	"asset": func(path string) string { return path + "?v=" + assetVersion },
	"list":  func(items ...string) []string { return items },
	"initial": func(name string) string {
		for _, r := range name {
			return strings.ToUpper(string(r))
		}
		return "?"
	},
	"width": func(pct float64) string { // for progress bars: style="width: 42%"
		return fmt.Sprintf("%.0f%%", min(max(pct, 0), 100))
	},
	"title": func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
	"roleTitle": func(role string) string {
		switch role {
		case "admin":
			return "Admin"
		case "teacher":
			return "Teacher"
		case "student":
			return "Student"
		case "parent":
			return "Parent"
		}
		return role
	},
}

// loadTemplates builds one template set per page: layout.html + the page file.
func (a *App) loadTemplates() error {
	files, err := filepath.Glob(filepath.Join(a.Config.TemplateDir, "*.html"))
	if err != nil {
		return err
	}
	layout := filepath.Join(a.Config.TemplateDir, "layout.html")
	a.pages = map[string]*template.Template{}
	for _, file := range files {
		if file == layout {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(file), ".html")
		t, err := template.New(name).Funcs(templateFuncs).ParseFiles(layout, file)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", file, err)
		}
		a.pages[name] = t
	}
	return nil
}

// View is what every template receives. Pages put their own data in Data.
type View struct {
	Title     string
	User      *store.User
	CSRF      string
	Flash     string
	FlashKind string // "ok" or "error"
	Nav       []NavGroup
	Path      string
	Form      map[string]string // what the user typed (kept after a validation error)
	Errors    map[string]string // field name -> message
	Data      any
}

// Value returns what the user typed into a field (empty string if nothing).
func (v View) Value(field string) string {
	return v.Form[field]
}

// render executes a page inside the layout. It buffers the output so a
// template error can still turn into a proper error page.
func (a *App) render(w http.ResponseWriter, r *http.Request, status int, page string, v View) {
	t, ok := a.pages[page]
	if !ok {
		log.Printf("missing template %q", page)
		http.Error(w, "Page not available", http.StatusInternalServerError)
		return
	}

	a.fillView(w, r, &v)

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", v); err != nil {
		log.Printf("rendering %s: %v", page, err)
		if page != "error" {
			a.fail(w, r, http.StatusInternalServerError, "The page could not be displayed.")
		} else {
			http.Error(w, "Something went wrong", http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// fillView adds everything the layout needs: user, language, CSRF token, flash, nav.
func (a *App) fillView(w http.ResponseWriter, r *http.Request, v *View) {
	v.User = currentUser(r)
	v.CSRF = csrfToken(r)
	v.Path = r.URL.Path
	v.Flash, v.FlashKind = takeFlash(w, r)
	if v.Form == nil {
		v.Form = map[string]string{}
	}
	if v.User != nil {
		v.Nav = navFor(v.User.Role, r.URL.Path)
	}
}

// fail shows the styled error page instead of a plain-text http.Error.
func (a *App) fail(w http.ResponseWriter, r *http.Request, status int, message string) {
	a.render(w, r, status, "error", View{
		Title: http.StatusText(status),
		Data:  map[string]any{"Status": status, "Message": message},
	})
}

// serverError logs the real error and shows a friendly message.
func (a *App) serverError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	a.fail(w, r, http.StatusInternalServerError, "Something went wrong. Please try again.")
}

func (a *App) notFound(w http.ResponseWriter, r *http.Request) {
	a.fail(w, r, http.StatusNotFound, "We could not find that page or record.")
}

func (a *App) forbidden(w http.ResponseWriter, r *http.Request) {
	a.fail(w, r, http.StatusForbidden, "You do not have permission to do that.")
}

// ---------- flash messages (stored in a short-lived cookie) ----------

const flashCookie = "flash"

func setFlash(w http.ResponseWriter, kind, message string) {
	http.SetCookie(w, &http.Cookie{
		Name:     flashCookie,
		Value:    url.QueryEscape(kind + "|" + message),
		Path:     "/",
		MaxAge:   60,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// takeFlash reads the flash cookie once and deletes it.
func takeFlash(w http.ResponseWriter, r *http.Request) (message, kind string) {
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return "", ""
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: "", Path: "/", MaxAge: -1})
	raw, err := url.QueryUnescape(c.Value)
	if err != nil {
		return "", ""
	}
	kind, message, ok := strings.Cut(raw, "|")
	if !ok {
		return "", ""
	}
	return message, kind
}

// redirect sends the browser to target and shows a success message there.
func (a *App) redirect(w http.ResponseWriter, r *http.Request, target, message string) {
	if message != "" {
		setFlash(w, "ok", message)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// redirectError sends the browser to target and shows an error message there.
func (a *App) redirectError(w http.ResponseWriter, r *http.Request, target, message string) {
	setFlash(w, "error", message)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// back returns the page the form was posted from (falls back to def).
func back(r *http.Request, def string) string {
	if ref, err := url.Parse(r.Referer()); err == nil && ref.Path != "" && ref.Host == r.Host {
		return ref.RequestURI()
	}
	return def
}
