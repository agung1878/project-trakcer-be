package httpapi

import (
	"net/http"

	"project_tracker/internal/domain"
	"project_tracker/internal/service"
)

func (a *API) getMembers(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	items, version, err := a.store.Members(r.Context(), id)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": items, "version": version})
}
func (a *API) replaceMembers(w http.ResponseWriter, r *http.Request) {
	id, expected, err := mutation(r)
	if err != nil {
		a.error(w, err)
		return
	}
	var input struct {
		Members *[]domain.Member `json:"members"`
	}
	if err = decode(w, r, &input); err == nil && input.Members == nil {
		err = &service.ValidationError{Field: "members", Message: "must be an array; [] explicitly clears the team"}
	}
	if err == nil {
		err = service.Members(*input.Members)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	version, err := a.store.ReplaceMembers(r.Context(), id, expected, *input.Members)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": *input.Members, "version": version})
}
func (a *API) getProjectStakeholders(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	items, version, err := a.store.ProjectStakeholders(r.Context(), id)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": items, "version": version})
}
func (a *API) replaceProjectStakeholders(w http.ResponseWriter, r *http.Request) {
	id, expected, err := mutation(r)
	if err != nil {
		a.error(w, err)
		return
	}
	var input struct {
		IDs *[]string `json:"ids"`
	}
	if err = decode(w, r, &input); err == nil && input.IDs == nil {
		err = &service.ValidationError{Field: "ids", Message: "must be an array; [] explicitly clears membership"}
	}
	if err == nil {
		err = service.IDs("ids", *input.IDs)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	version, err := a.store.ReplaceProjectStakeholders(r.Context(), id, expected, *input.IDs)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": *input.IDs, "version": version})
}
func (a *API) activities(w http.ResponseWriter, r *http.Request) {
	items, err := a.store.Activities(r.Context())
	if err != nil {
		a.error(w, err)
		return
	}
	write(w, 200, map[string]any{"data": items})
}
func (a *API) getRACI(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	items, version, err := a.store.RACI(r.Context(), id)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": items, "version": version})
}
func (a *API) replaceRACI(w http.ResponseWriter, r *http.Request) {
	id, expected, err := mutation(r)
	if err != nil {
		a.error(w, err)
		return
	}
	var input struct {
		Assignments *[]domain.RACIAssignment `json:"assignments"`
	}
	if err = decode(w, r, &input); err == nil && input.Assignments == nil {
		err = &service.ValidationError{Field: "assignments", Message: "must be an array; [] explicitly clears RACI"}
	}
	if err == nil {
		err = service.RACI(*input.Assignments)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	version, err := a.store.ReplaceRACI(r.Context(), id, expected, *input.Assignments)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": *input.Assignments, "version": version})
}
