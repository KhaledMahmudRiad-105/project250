package handlers

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// parseID turns "42" into 42. Anything that is not a positive number gives 0.
func parseID(s string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

// queryID reads a positive ID from the URL query (?id=42).
func queryID(r *http.Request, name string) int64 {
	return parseID(r.URL.Query().Get(name))
}

// formID reads a positive ID from a submitted form field.
func formID(r *http.Request, name string) int64 {
	return parseID(r.FormValue(name))
}

// formText reads a form field with surrounding spaces removed.
func formText(r *http.Request, name string) string {
	return strings.TrimSpace(r.FormValue(name))
}

// pageParam reads ?page=N (default 1).
func pageParam(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// formValues copies the submitted form so it can be shown again after an error.
func formValues(r *http.Request) map[string]string {
	out := map[string]string{}
	for key, values := range r.Form {
		if len(values) > 0 && key != "csrf_token" && !strings.Contains(key, "password") {
			out[key] = values[0]
		}
	}
	return out
}

// fieldErrors collects one message per form field.
type fieldErrors map[string]string

func (e fieldErrors) required(field, value, label string) {
	if value == "" {
		e[field] = label + " is required."
	}
}

func (e fieldErrors) maxLen(field, value string, n int, label string) {
	if utf8.RuneCountInString(value) > n {
		e[field] = label + " must be at most " + strconv.Itoa(n) + " characters."
	}
}

func (e fieldErrors) date(field, value, label string) {
	if value == "" {
		return
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		e[field] = label + " must be a valid date."
	}
}

func (e fieldErrors) any() bool { return len(e) > 0 }

// validDate reports whether s is a YYYY-MM-DD date.
func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func today() string { return time.Now().Format("2006-01-02") }

// pageURL keeps the current filters and changes only the page number.
func pageURL(r *http.Request, page int) string {
	q := url.Values{}
	for k, v := range r.URL.Query() {
		q[k] = v
	}
	q.Set("page", strconv.Itoa(page))
	return r.URL.Path + "?" + q.Encode()
}

// Pager is passed to the "pager" part of a list page.
type Pager struct {
	Number, Pages, Total int
	PrevURL, NextURL     string
}

func newPager(r *http.Request, number, pages, total int) Pager {
	p := Pager{Number: number, Pages: pages, Total: total}
	if number > 1 {
		p.PrevURL = pageURL(r, number-1)
	}
	if number < pages {
		p.NextURL = pageURL(r, number+1)
	}
	return p
}
