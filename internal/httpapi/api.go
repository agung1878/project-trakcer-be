// Package httpapi exposes the local-development CRUD API. OAuth middleware will
// replace the loopback-only boundary in the authentication milestone.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"project_tracker/internal/domain"
	"project_tracker/internal/repository"
	"project_tracker/internal/service"
)

type API struct {
	handler http.Handler
	store   *repository.Store
	log     *slog.Logger
}
type responseError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}
type httpError struct {
	status        int
	code, message string
}

func (e *httpError) Error() string { return e.message }

func New(store *repository.Store, logger *slog.Logger) http.Handler {
	a := &API{store: store, log: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("GET /api/v1/auth/me", a.me)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("POST /api/v1/auth/password", a.password)
	mux.HandleFunc("PUT /api/v1/people/{id}/account", a.account)
	for _, kind := range []string{"jabatan", "permissions"} {
		mux.HandleFunc("GET /api/v1/"+kind, a.masters)
		mux.HandleFunc("POST /api/v1/"+kind, a.masters)
		mux.HandleFunc("PUT /api/v1/"+kind+"/{id}", a.masters)
		mux.HandleFunc("DELETE /api/v1/"+kind+"/{id}", a.masters)
	}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := store.Pool.Ping(r.Context()); err != nil {
			fail(w, 503, "not_ready", "database is unavailable", "")
			return
		}
		write(w, 200, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("GET /api/v1/projects", a.listProjects)
	mux.HandleFunc("POST /api/v1/projects", a.saveProject)
	mux.HandleFunc("GET /api/v1/projects/{id}", a.getProject)
	mux.HandleFunc("PUT /api/v1/projects/{id}", a.saveProject)
	mux.HandleFunc("DELETE /api/v1/projects/{id}", a.deleteProject)
	mux.HandleFunc("GET /api/v1/people", a.listPeople)
	mux.HandleFunc("POST /api/v1/people", a.savePerson)
	mux.HandleFunc("GET /api/v1/people/{id}", a.getPerson)
	mux.HandleFunc("PUT /api/v1/people/{id}", a.savePerson)
	mux.HandleFunc("DELETE /api/v1/people/{id}", a.deletePerson)
	mux.HandleFunc("GET /api/v1/stakeholders", a.listStakeholders)
	mux.HandleFunc("POST /api/v1/stakeholders", a.saveStakeholder)
	mux.HandleFunc("GET /api/v1/stakeholders/{id}", a.getStakeholder)
	mux.HandleFunc("PUT /api/v1/stakeholders/{id}", a.saveStakeholder)
	mux.HandleFunc("DELETE /api/v1/stakeholders/{id}", a.deleteStakeholder)
	mux.HandleFunc("GET /api/v1/projects/{id}/stages", a.listStages)
	mux.HandleFunc("POST /api/v1/projects/{id}/stages", a.saveStage)
	mux.HandleFunc("PUT /api/v1/projects/{id}/stages/order", a.reorderStages)
	mux.HandleFunc("GET /api/v1/projects/{id}/stages/{stageID}", a.getStage)
	mux.HandleFunc("PUT /api/v1/projects/{id}/stages/{stageID}", a.saveStage)
	mux.HandleFunc("DELETE /api/v1/projects/{id}/stages/{stageID}", a.deleteStage)
	mux.HandleFunc("GET /api/v1/projects/{id}/members", a.getMembers)
	mux.HandleFunc("PUT /api/v1/projects/{id}/members", a.replaceMembers)
	mux.HandleFunc("GET /api/v1/projects/{id}/stakeholders", a.getProjectStakeholders)
	mux.HandleFunc("PUT /api/v1/projects/{id}/stakeholders", a.replaceProjectStakeholders)
	mux.HandleFunc("GET /api/v1/raci-activities", a.activities)
	mux.HandleFunc("GET /api/v1/projects/{id}/raci", a.getRACI)
	mux.HandleFunc("PUT /api/v1/projects/{id}/raci", a.replaceRACI)
	a.handler = a.boundary(a.authorize(mux))
	return a
}

func (a *API) boundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		// Trust the socket peer only, never X-Forwarded-For. Host and browser
		// checks also prevent remote sites from driving this unauthenticated API.
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip, parseErr := netip.ParseAddr(host)
		requestHost := r.Host
		if h, _, e := net.SplitHostPort(r.Host); e == nil {
			requestHost = h
		}
		requestHost = strings.Trim(requestHost, "[]")
		hostIP, hostErr := netip.ParseAddr(requestHost)
		localHost := requestHost == "localhost" || (hostErr == nil && hostIP.IsLoopback())
		if err != nil || parseErr != nil || !ip.IsLoopback() || !localHost {
			fail(w, 403, "local_only", "this CRUD milestone accepts loopback clients and hosts only", "")
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" {
			fail(w, 403, "cross_site", "cross-site requests are not accepted", "")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			fail(w, 403, "origin_denied", "request origin is not allowed", "")
			return
		}
		if r.Method == "POST" || r.Method == "PUT" {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "application/json" {
				fail(w, 415, "content_type", "Content-Type must be application/json", "")
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func write(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(v)
	}
}
func fail(w http.ResponseWriter, status int, code, message, field string) {
	write(w, status, map[string]any{"error": responseError{code, message, field}})
}
func (a *API) error(w http.ResponseWriter, err error) {
	var validation *service.ValidationError
	var client *httpError
	switch {
	case errors.Is(err, repository.ErrSession):
		fail(w, 401, "unauthenticated", err.Error(), "")
	case errors.Is(err, repository.ErrCredentials):
		fail(w, 401, "invalid_credentials", err.Error(), "")
	case errors.Is(err, repository.ErrForbidden):
		fail(w, 403, "forbidden", err.Error(), "")
	case errors.Is(err, repository.ErrRate):
		fail(w, 429, "rate_limited", err.Error(), "")
	case errors.As(err, &validation):
		fail(w, 422, "validation", validation.Message, validation.Field)
	case errors.As(err, &client):
		fail(w, client.status, client.code, client.message, "")
	case errors.Is(err, repository.ErrNotFound):
		fail(w, 404, "not_found", err.Error(), "")
	case errors.Is(err, repository.ErrConflict):
		fail(w, 409, "version_conflict", err.Error(), "")
	case errors.Is(err, repository.ErrReference):
		fail(w, 409, "reference_conflict", err.Error(), "")
	case errors.Is(err, repository.ErrConstraint):
		fail(w, 422, "constraint", err.Error(), "")
	case errors.Is(err, repository.ErrParentCycle):
		fail(w, 422, "invalid_parent", err.Error(), "parent_project_id")
	case errors.Is(err, repository.ErrOrder):
		fail(w, 422, "validation", err.Error(), "ids")
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, 504, "timeout", "request timed out", "")
	default:
		a.log.Error("request failed", "error", err)
		fail(w, 500, "internal", "an internal error occurred", "")
	}
}
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return bodyError(err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return bodyError(err)
		}
		return &httpError{400, "invalid_json", "body must contain exactly one JSON object"}
	}
	return nil
}
func bodyError(err error) error {
	var max *http.MaxBytesError
	if errors.As(err, &max) {
		return &httpError{413, "body_too_large", "request body exceeds 1 MiB"}
	}
	return &httpError{400, "invalid_json", "body must be a JSON object with known fields and valid value types"}
}
func pathID(r *http.Request, key string) (string, error) {
	id := r.PathValue(key)
	if !domain.ValidID(id) {
		return "", &httpError{400, "invalid_id", key + " must be a UUID"}
	}
	return id, nil
}
func expected(r *http.Request) (int64, error) {
	if len(r.Header.Values("If-Match")) > 1 {
		return 0, &httpError{400, "invalid_version", "If-Match must contain exactly one version"}
	}
	v := r.Header.Get("If-Match")
	if v == "" {
		return 0, &httpError{428, "version_required", "If-Match with the current quoted version is required"}
	}
	if len(v) < 3 || v[0] != '"' || v[len(v)-1] != '"' {
		return 0, &httpError{400, "invalid_version", "If-Match must be a single quoted positive integer"}
	}
	n, err := strconv.ParseInt(v[1:len(v)-1], 10, 64)
	if err != nil || n < 1 || v != fmt.Sprintf("\"%d\"", n) {
		return 0, &httpError{400, "invalid_version", "If-Match must be a single quoted positive integer"}
	}
	return n, nil
}
func mutation(r *http.Request) (string, int64, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return "", 0, err
	}
	v, err := expected(r)
	return id, v, err
}
func etag(w http.ResponseWriter, version int64) {
	w.Header().Set("ETag", fmt.Sprintf("\"%d\"", version))
}
func pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for _, item := range []struct {
		key      string
		dst      *int
		min, max int
	}{
		{"limit", &limit, 1, 100}, {"offset", &offset, 0, 1000000},
	} {
		if value, ok := r.URL.Query()[item.key]; ok {
			if len(value) != 1 {
				return 0, 0, &httpError{400, "pagination", "duplicate pagination parameter"}
			}
			n, err := strconv.Atoi(value[0])
			if err != nil || n < item.min || n > item.max {
				return 0, 0, &httpError{400, "pagination", fmt.Sprintf("%s must be between %d and %d", item.key, item.min, item.max)}
			}
			*item.dst = n
		}
	}
	return limit, offset, nil
}
func page[T any](w http.ResponseWriter, items []T, limit, offset int) {
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	write(w, 200, domain.Page[T]{Data: items, Limit: limit, Offset: offset, HasMore: hasMore})
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }
