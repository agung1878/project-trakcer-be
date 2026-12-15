package httpapi

import (
	"fmt"
	"net/http"

	"project_tracker/internal/domain"
	"project_tracker/internal/service"
)

func (a *API) listStages(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	items, version, err := a.store.ListStages(r.Context(), id)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": items, "version": version})
}
func (a *API) getStage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.error(w, err)
		return
	}
	stageID, err := pathID(r, "stageID")
	if err != nil {
		a.error(w, err)
		return
	}
	item, version, err := a.store.GetStage(r.Context(), id, stageID)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]any{"data": item, "version": version})
}
func (a *API) saveStage(w http.ResponseWriter, r *http.Request) {
	id, expected, err := mutation(r)
	if err != nil {
		a.error(w, err)
		return
	}
	var stageID int64
	if r.Method == "PUT" {
		stageID, err = pathID(r, "stageID")
		if err != nil {
			a.error(w, err)
			return
		}
	}
	var input domain.StageInput
	if err = decode(w, r, &input); err == nil {
		err = service.Stage(&input)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	item, version, err := a.store.SaveStage(r.Context(), id, stageID, expected, input)
	if err != nil {
		a.error(w, err)
		return
	}
	status := 200
	if r.Method == "POST" {
		status = 201
		w.Header().Set("Location", fmt.Sprintf("/api/v1/projects/%d/stages/%d", id, item.ID))
	}
	etag(w, version)
	write(w, status, map[string]any{"data": item, "version": version})
}
func (a *API) deleteStage(w http.ResponseWriter, r *http.Request) {
	id, expected, err := mutation(r)
	if err != nil {
		a.error(w, err)
		return
	}
	stageID, err := pathID(r, "stageID")
	if err != nil {
		a.error(w, err)
		return
	}
	version, err := a.store.DeleteStage(r.Context(), id, stageID, expected)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 204, nil)
}
func (a *API) reorderStages(w http.ResponseWriter, r *http.Request) {
	id, expected, err := mutation(r)
	if err != nil {
		a.error(w, err)
		return
	}
	var input struct {
		IDs *[]int64 `json:"ids"`
	}
	if err = decode(w, r, &input); err == nil && input.IDs == nil {
		err = &service.ValidationError{Field: "ids", Message: "must be an array, including [] for an empty project"}
	}
	if err == nil {
		err = service.IDs("ids", *input.IDs)
	}
	if err != nil {
		a.error(w, err)
		return
	}
	version, err := a.store.ReorderStages(r.Context(), id, expected, *input.IDs)
	if err != nil {
		a.error(w, err)
		return
	}
	etag(w, version)
	write(w, 200, map[string]int64{"version": version})
}
