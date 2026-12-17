package httpapi

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"os"
	"project_tracker/internal/domain"
	"project_tracker/internal/repository"
	"project_tracker/internal/service"
	"slices"
	"strings"
	"time"
)

type sessionKey struct{}

func current(r *http.Request) domain.Session { return r.Context().Value(sessionKey{}).(domain.Session) }
func permitted(view domain.Session, code string) bool {
	return view.Superadmin || slices.Contains(view.Permissions, code)
}
func (a *API) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") || r.URL.Path == "/api/v1/auth/login" {
			next.ServeHTTP(w, r)
			return
		}
		cookie, e := r.Cookie("tracker_session")
		if e != nil {
			a.error(w, repository.ErrSession)
			return
		}
		view, e := a.store.Session(r.Context(), cookie.Value)
		if e != nil {
			a.error(w, e)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(view.CSRF)) != 1 {
			fail(w, 403, "csrf", "invalid CSRF token", "")
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/")
		if view.Person.MustChange && path != "auth/me" && path != "auth/password" && path != "auth/logout" {
			fail(w, 403, "password_change_required", "change your initial password before continuing", "")
			return
		}
		code := ""
		parts := strings.Split(path, "/")
		resource := parts[0]
		switch resource {
		case "auth":
		case "jabatan":
			if r.Method != "GET" {
				code = "jabatan.manage"
			}
		case "permissions":
			code = "permissions.manage"
			if r.Method == "GET" && permitted(view, "jabatan.manage") {
				code = ""
			}
		case "people":
			if r.Method == "GET" && permitted(view, "accounts.manage") {
				break
			}
			if len(parts) > 2 && parts[2] == "account" {
				code = "accounts.manage"
			} else {
				code = resource + "." + actionName(r.Method)
			}
		case "projects", "stakeholders":
			code = resource + "." + actionName(r.Method)
			if resource == "projects" && len(parts) > 2 && r.Method != "GET" {
				code = "projects.edit"
			}
		case "raci-activities":
			code = "projects.view"
		default:
			code = "unknown"
		}
		if code != "" && !permitted(view, code) {
			a.error(w, repository.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, view)))
	})
}
func actionName(method string) string {
	switch method {
	case "GET", "HEAD":
		return "view"
	case "POST":
		return "create"
	case "PUT", "PATCH":
		return "edit"
	default:
		return "delete"
	}
}
func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if e := decode(w, r, &in); e != nil {
		a.error(w, e)
		return
	}
	if len(in.Username) > 200 || len(in.Password) > 256 {
		a.error(w, repository.ErrCredentials)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	view, token, e := a.store.Login(r.Context(), in.Username, in.Password, ip)
	if e != nil {
		a.error(w, e)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "tracker_session", Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil || os.Getenv("SESSION_COOKIE_SECURE") == "true", SameSite: http.SameSiteStrictMode, MaxAge: 8 * 3600})
	write(w, 200, view)
}
func (a *API) me(w http.ResponseWriter, r *http.Request) { write(w, 200, current(r)) }
func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "tracker_session", Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(1, 0)})
}
func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	cookie, _ := r.Cookie("tracker_session")
	if e := a.store.Logout(r.Context(), cookie.Value); e != nil {
		a.error(w, e)
		return
	}
	clearCookie(w)
	write(w, 204, nil)
}
func (a *API) password(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current_password"`
		Next    string `json:"new_password"`
	}
	if e := decode(w, r, &in); e != nil {
		a.error(w, e)
		return
	}
	if e := a.store.ChangePassword(r.Context(), current(r).Person.ID, in.Current, in.Next); e != nil {
		a.error(w, e)
		return
	}
	clearCookie(w)
	write(w, 204, nil)
}
func (a *API) account(w http.ResponseWriter, r *http.Request) {
	id, version, e := mutation(r)
	if e != nil {
		a.error(w, e)
		return
	}
	var in domain.AccountInput
	if e = decode(w, r, &in); e != nil {
		a.error(w, e)
		return
	}
	if len(in.Username) > 200 || len(in.Email) > 254 || strings.ContainsAny(in.Username, " \t\r\n") || (in.Email != "" && !strings.Contains(in.Email, "@")) || (in.JabatanID != nil && !domain.ValidID(*in.JabatanID)) {
		a.error(w, &service.ValidationError{Field: "account", Message: "invalid username, email, or Jabatan"})
		return
	}
	person, e := a.store.SaveAccount(r.Context(), id, version, in)
	if e != nil {
		a.error(w, e)
		return
	}
	etag(w, person.Version)
	write(w, 200, person)
}
func (a *API) masters(w http.ResponseWriter, r *http.Request) {
	kind := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")[0]
	id := ""
	var version int64
	var e error
	if r.Method == "GET" {
		if kind == "jabatan" {
			v, e := a.store.Jabatan(r.Context())
			if e != nil {
				a.error(w, e)
				return
			}
			write(w, 200, map[string]any{"data": v})
		} else {
			v, e := a.store.Permissions(r.Context())
			if e != nil {
				a.error(w, e)
				return
			}
			write(w, 200, map[string]any{"data": v})
		}
		return
	}
	if r.Method != "POST" {
		id, version, e = mutation(r)
		if e != nil {
			a.error(w, e)
			return
		}
	}
	if r.Method == "DELETE" {
		if e = a.store.DeleteMaster(r.Context(), kind, id, version); e != nil {
			a.error(w, e)
			return
		}
		write(w, 204, nil)
		return
	}
	status := 200
	if r.Method == "POST" {
		status = 201
	}
	if kind == "jabatan" {
		var in domain.JabatanInput
		if e = decode(w, r, &in); e == nil {
			if strings.TrimSpace(in.Name) == "" || len(in.Name) > 200 || len(in.Notes) > 10000 {
				e = &service.ValidationError{Field: "nama", Message: "name is required (max 200 characters)"}
			}
		}
		if e == nil {
			e = service.IDs("permission_ids", in.PermissionIDs)
		}
		if e != nil {
			a.error(w, e)
			return
		}
		v, e := a.store.SaveJabatan(r.Context(), id, version, in)
		if e != nil {
			a.error(w, e)
			return
		}
		etag(w, v.Version)
		write(w, status, v)
	} else {
		var in domain.PermissionInput
		if e = decode(w, r, &in); e == nil {
			if strings.TrimSpace(in.Name) == "" || len(in.Name) > 200 || len(in.Code) > 100 || strings.TrimSpace(in.Code) == "" {
				e = &service.ValidationError{Field: "code", Message: "code and name are required"}
			}
		}
		if e != nil {
			a.error(w, e)
			return
		}
		v, e := a.store.SavePermission(r.Context(), id, version, in)
		if e != nil {
			a.error(w, e)
			return
		}
		etag(w, v.Version)
		write(w, status, v)
	}
}
