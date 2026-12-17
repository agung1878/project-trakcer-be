package httpapi

import (
	"fmt"
	"net/http"

	"project_tracker/internal/domain"
	"project_tracker/internal/repository"
	"project_tracker/internal/service"
)

func (a *API) listPeople(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pagination(r)
	if err != nil {
		a.error(w, err)
		return
	}
	items, err := a.store.ListPeople(r.Context(), limit, offset)
	if err != nil {
		a.error(w, err)
		return
	}
	page(w, items, limit, offset)
}
func (a *API) getPerson(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	p, err := a.store.GetPerson(r.Context(), id)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, p.Version)
	write(w, 200, p)
}
func (a *API) savePerson(w http.ResponseWriter, r *http.Request) {
	var id string
	var version int64
	var err error
	if r.Method == "PUT" {
		id, version, err = mutation(r)
		if err != nil {
			a.error(w, err)
			return
		}
	}
	var input domain.PersonInput
	if err = decode(w, r, &input); err == nil {
		err = service.Person(&input)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	if !permitted(current(r), "accounts.manage") {
		if id == "" && input.JabatanID != nil {
			a.error(w, repository.ErrForbidden)
			return
		}
		if id != "" {
			old, e := a.store.GetPerson(r.Context(), id)
			if e != nil {
				a.error(w, e)
				return
			}
			if (old.JabatanID == nil) != (input.JabatanID == nil) || (old.JabatanID != nil && input.JabatanID != nil && *old.JabatanID != *input.JabatanID) {
				a.error(w, repository.ErrForbidden)
				return
			}
		}
	}
	var result domain.Person
	status := 200
	if r.Method == "POST" {
		result, err = a.store.CreatePerson(r.Context(), input)
		status = 201
	} else {
		result, err = a.store.UpdatePerson(r.Context(), id, version, input)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	if status == 201 {
		w.Header().Set("Location", fmt.Sprintf("/api/v1/people/%s", result.ID))
	}
	etag(w, result.Version)
	write(w, status, result)
}
func (a *API) deletePerson(w http.ResponseWriter, r *http.Request) {
	id, version, err := mutation(r)
	if err == nil && !permitted(current(r), "accounts.manage") {
		person, e := a.store.GetPerson(r.Context(), id)
		if e != nil {
			a.error(w, e)
			return
		}
		if person.Username != "" || person.HasPassword {
			a.error(w, repository.ErrForbidden)
			return
		}
	}
	if err == nil {
		err = a.store.DeletePerson(r.Context(), id, version)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	write(w, 204, nil)
}
func (a *API) listStakeholders(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pagination(r)
	if err != nil {
		a.error(w, err)
		return
	}
	items, err := a.store.ListStakeholders(r.Context(), limit, offset)
	if err != nil {
		a.error(w, err)
		return
	}
	page(w, items, limit, offset)
}
func (a *API) getStakeholder(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	p, err := a.store.GetStakeholder(r.Context(), id)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, p.Version)
	write(w, 200, p)
}
func (a *API) saveStakeholder(w http.ResponseWriter, r *http.Request) {
	var id string
	var version int64
	var err error
	if r.Method == "PUT" {
		id, version, err = mutation(r)
		if err != nil {
			a.error(w, err)
			return
		}
	}
	var input domain.StakeholderInput
	if err = decode(w, r, &input); err == nil {
		err = service.Stakeholder(&input)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	var result domain.Stakeholder
	status := 200
	if r.Method == "POST" {
		result, err = a.store.CreateStakeholder(r.Context(), input)
		status = 201
	} else {
		result, err = a.store.UpdateStakeholder(r.Context(), id, version, input)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	if status == 201 {
		w.Header().Set("Location", fmt.Sprintf("/api/v1/stakeholders/%s", result.ID))
	}
	etag(w, result.Version)
	write(w, status, result)
}
func (a *API) deleteStakeholder(w http.ResponseWriter, r *http.Request) {
	id, version, err := mutation(r)
	if err == nil {
		err = a.store.DeleteStakeholder(r.Context(), id, version)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	write(w, 204, nil)
}
