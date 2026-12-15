package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"project_tracker/internal/domain"
	"project_tracker/internal/service"
)

func (a *API) listProjects(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pagination(r)
	if err != nil {
		a.error(w, err)
		return
	}
	q := r.URL.Query()
	f := domain.ProjectFilter{Query: q.Get("q"), Status: q.Get("status"), Limit: limit, Offset: offset}
	if !utf8.ValidString(f.Query) || strings.ContainsRune(f.Query, 0) || utf8.RuneCountInString(f.Query) > 200 {
		a.error(w, &service.ValidationError{Field: "q", Message: "must contain valid text without NUL characters and at most 200 characters"})
		return
	}
	if f.Status != "" && !service.Status(f.Status) {
		a.error(w, &service.ValidationError{Field: "status", Message: "is unknown"})
		return
	}
	if value := q.Get("pic_id"); value != "" {
		f.PICID, err = strconv.ParseInt(value, 10, 64)
		if err != nil || f.PICID <= 0 {
			a.error(w, &httpError{400, "invalid_id", "pic_id must be positive"})
			return
		}
	}
	items, err := a.store.ListProjects(r.Context(), f)
	if err != nil {
		a.error(w, err)
		return
	}
	page(w, items, limit, offset)
}
func (a *API) getProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	p, err := a.store.GetProject(r.Context(), id)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, p.Version)
	write(w, 200, p)
}
func (a *API) saveProject(w http.ResponseWriter, r *http.Request) {
	var id, version int64
	var err error
	if r.Method == "PUT" {
		id, version, err = mutation(r)
		if err != nil {
			a.error(w, err)
			return
		}
	}
	var input domain.ProjectInput
	if err = decode(w, r, &input); err == nil {
		err = service.Project(&input)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	var result domain.Project
	status := 200
	if r.Method == "POST" {
		result, err = a.store.CreateProject(r.Context(), input)
		status = 201
	} else {
		result, err = a.store.UpdateProject(r.Context(), id, version, input)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	if status == 201 {
		w.Header().Set("Location", fmt.Sprintf("/api/v1/projects/%d", result.ID))
	}
	etag(w, result.Version)
	write(w, status, result)
}
func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	id, version, err := mutation(r)
	if err == nil {
		err = a.store.DeleteProject(r.Context(), id, version)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	write(w, 204, nil)
}
