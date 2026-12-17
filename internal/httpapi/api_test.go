package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"project_tracker/internal/domain"
	"strings"
	"testing"

	"project_tracker/internal/repository"
)

func localRequest(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:12345"
	r.Header.Set("Content-Type", "application/json")
	return r
}
func TestHTTPValidationDoesNotReachDatabase(t *testing.T) {
	h := validationHandler()
	for _, tc := range []struct {
		name, method, path, body, version string
		status                            int
	}{
		{"missing version", "PUT", "/api/v1/projects/00000000-0000-4000-8000-000000000001", `{}`, "", 428},
		{"weak version", "DELETE", "/api/v1/people/00000000-0000-4000-8000-000000000001", ``, `W/"1"`, 400},
		{"wildcard version", "DELETE", "/api/v1/people/00000000-0000-4000-8000-000000000001", ``, `*`, 400},
		{"invalid ID", "GET", "/api/v1/projects/0", ``, "", 400},
		{"invalid pagination", "GET", "/api/v1/projects?limit=101", ``, "", 400},
		{"duplicate pagination", "GET", "/api/v1/people?limit=2&limit=3", ``, "", 400},
		{"unknown field", "POST", "/api/v1/projects", `{"unexpected":true}`, "", 400},
		{"multiple bodies", "POST", "/api/v1/people", `{} {}`, "", 400},
		{"invalid project", "POST", "/api/v1/projects", `{"nama":"X"}`, "", 422},
		{"invalid stakeholder", "POST", "/api/v1/stakeholders", `{"nama":"X","peran":"admin"}`, "", 422},
		{"omitted replacement", "PUT", "/api/v1/projects/00000000-0000-4000-8000-000000000001/members", `{}`, `"1"`, 422},
		{"null replacement", "PUT", "/api/v1/projects/00000000-0000-4000-8000-000000000001/stakeholders", `{"ids":null}`, `"1"`, 422},
		{"duplicate order", "PUT", "/api/v1/projects/00000000-0000-4000-8000-000000000001/stages/order", `{"ids":["00000000-0000-4000-8000-000000000001","00000000-0000-4000-8000-000000000001"]}`, `"1"`, 422},
		{"invalid stage", "POST", "/api/v1/projects/00000000-0000-4000-8000-000000000001/stages", `{"nama":"X","divisi":"QA","bobot":0}`, `"1"`, 422},
		{"invalid RACI", "PUT", "/api/v1/projects/00000000-0000-4000-8000-000000000001/raci", `{"assignments":[{"activity":"scope","subject":"stakeholder","value":"A"}]}`, `"1"`, 422},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := localRequest(tc.method, tc.path, tc.body)
			if tc.version != "" {
				r.Header.Set("If-Match", tc.version)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body)
			}
			var result struct {
				Error responseError `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Error.Code == "" {
				t.Fatalf("missing JSON error: %s", w.Body)
			}
		})
	}
}
func TestLocalBoundaryAndBodyLimits(t *testing.T) {
	h := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, tc := range []struct {
		name   string
		modify func(*http.Request)
		status int
	}{
		{"remote peer", func(r *http.Request) { r.RemoteAddr = "192.0.2.10:1"; r.Header.Set("X-Forwarded-For", "127.0.0.1") }, 403},
		{"foreign host", func(r *http.Request) { r.Host = "attacker.example"; r.URL.Host = "attacker.example" }, 403},
		{"foreign origin", func(r *http.Request) { r.Header.Set("Origin", "https://attacker.example") }, 403},
		{"cross site", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
		{"simple form", func(r *http.Request) { r.Method = "POST"; r.Header.Set("Content-Type", "text/plain") }, 415},
		{"local health", func(r *http.Request) {}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := localRequest("GET", "/healthz", "")
			tc.modify(r)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
		})
	}
	r := localRequest("POST", "/api/v1/auth/login", `{"username":"`+strings.Repeat("a", 1<<20)+`"}`)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 413 {
		t.Fatalf("oversized body got %d", w.Code)
	}
}
func TestRepositoryErrorsHaveSafeHTTPResponses(t *testing.T) {
	a := &API{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, tc := range []struct {
		err    error
		status int
	}{
		{repository.ErrParentCycle, 422}, {repository.ErrNotFound, 404}, {repository.ErrConflict, 409}, {repository.ErrReference, 409}, {repository.ErrConstraint, 422},
	} {
		w := httptest.NewRecorder()
		a.error(w, tc.err)
		if w.Code != tc.status {
			t.Errorf("%v returned %d", tc.err, w.Code)
		}
	}
}

func validationHandler() http.Handler {
	a := &API{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/v1/projects/{id}", a.saveProject)
	mux.HandleFunc("POST /api/v1/projects", a.saveProject)
	mux.HandleFunc("GET /api/v1/projects/{id}", a.getProject)
	mux.HandleFunc("GET /api/v1/projects", a.listProjects)
	mux.HandleFunc("DELETE /api/v1/people/{id}", a.deletePerson)
	mux.HandleFunc("GET /api/v1/people", a.listPeople)
	mux.HandleFunc("POST /api/v1/people", a.savePerson)
	mux.HandleFunc("POST /api/v1/stakeholders", a.saveStakeholder)
	mux.HandleFunc("PUT /api/v1/projects/{id}/members", a.replaceMembers)
	mux.HandleFunc("PUT /api/v1/projects/{id}/stakeholders", a.replaceProjectStakeholders)
	mux.HandleFunc("PUT /api/v1/projects/{id}/stages/order", a.reorderStages)
	mux.HandleFunc("POST /api/v1/projects/{id}/stages", a.saveStage)
	mux.HandleFunc("PUT /api/v1/projects/{id}/raci", a.replaceRACI)
	return a.boundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, domain.Session{Superadmin: true})))
	}))
}
