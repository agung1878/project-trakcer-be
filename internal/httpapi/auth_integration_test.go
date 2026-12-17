package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"project_tracker/internal/domain"
	"strings"
	"testing"
)

func rawAuth(h http.Handler, method, path string, body any, cookie *http.Cookie, csrf string, version int64) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	r := localRequest(method, path, string(data))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if csrf != "" {
		r.Header.Set("X-CSRF-Token", csrf)
	}
	if version > 0 {
		r.Header.Set("If-Match", fmt.Sprintf(`"%d"`, version))
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func loginTest(t *testing.T, h http.Handler, username, password string) (domain.Session, *http.Cookie) {
	t.Helper()
	w := rawAuth(h, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, nil, "", 0)
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	var view domain.Session
	if e := json.Unmarshal(w.Body.Bytes(), &view); e != nil {
		t.Fatal(e)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("missing protected session cookie")
	}
	if strings.Contains(w.Body.String(), "password_hash") {
		t.Fatal("hash leaked")
	}
	return view, cookies[0]
}
func TestAuthPermissionsIntegration(t *testing.T) {
	store := integrationStore(t)
	h := New(store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	if w := rawAuth(h, "GET", "/api/v1/projects", nil, nil, "", 0); w.Code != 401 {
		t.Fatal("anonymous API allowed")
	}
	root, cookie := loginTest(t, h, "SUPERADMIN", "test-password-2027")
	if w := rawAuth(h, "POST", "/api/v1/projects", map[string]string{}, cookie, "", 0); w.Code != 403 {
		t.Fatal("missing CSRF allowed")
	}
	perms, e := store.Permissions(ctx)
	if e != nil {
		t.Fatal(e)
	}
	var viewID string
	for _, p := range perms {
		if p.Code == "projects.view" {
			viewID = p.ID
		}
	}
	role := call[domain.Jabatan](t, h, "POST", "/api/v1/jabatan", 0, domain.JabatanInput{Name: "Reader", Active: true, PermissionIDs: []string{viewID}}, 201)
	person := call[domain.Person](t, h, "POST", "/api/v1/people", 0, domain.PersonInput{Name: "Reader fiktif"}, 201)
	person = call[domain.Person](t, h, "PUT", "/api/v1/people/"+person.ID+"/account", person.Version, domain.AccountInput{Username: "reader", Email: "reader@example.test", JabatanID: &role.ID, Active: true, Password: "reader-password-2027"}, 200)
	reader, readerCookie := loginTest(t, h, "reader", "reader-password-2027")
	if !reader.Person.MustChange {
		t.Fatal("new account did not require password change")
	}
	if w := rawAuth(h, "GET", "/api/v1/projects", nil, readerCookie, "", 0); w.Code != 403 {
		t.Fatal("initial password access allowed")
	}
	changed := rawAuth(h, "POST", "/api/v1/auth/password", map[string]string{"current_password": "reader-password-2027", "new_password": "reader-new-password-2027"}, readerCookie, reader.CSRF, 0)
	if changed.Code != 204 {
		t.Fatalf("change password: %s", changed.Body)
	}
	if w := rawAuth(h, "GET", "/api/v1/auth/me", nil, readerCookie, "", 0); w.Code != 401 {
		t.Fatal("old session survived password change")
	}
	reader, readerCookie = loginTest(t, h, "reader", "reader-new-password-2027")
	if w := rawAuth(h, "GET", "/api/v1/projects", nil, readerCookie, "", 0); w.Code != 200 {
		t.Fatalf("reader denied: %s", w.Body)
	}
	if w := rawAuth(h, "POST", "/api/v1/projects", map[string]string{}, readerCookie, reader.CSRF, 0); w.Code != 403 {
		t.Fatal("reader wrote project")
	}
	if w := rawAuth(h, "PUT", "/api/v1/people/"+person.ID+"/account", person.PersonInput, readerCookie, reader.CSRF, person.Version); w.Code != 403 {
		t.Fatal("reader escalated role")
	}
	role.PermissionIDs = []string{}
	role = call[domain.Jabatan](t, h, "PUT", "/api/v1/jabatan/"+role.ID, role.Version, role.JabatanInput, 200)
	if w := rawAuth(h, "GET", "/api/v1/projects", nil, readerCookie, "", 0); w.Code != 403 {
		t.Fatal("permission removal not immediate")
	}
	// Protect the final active superadmin and system permission keys.
	w := rawAuth(h, "PUT", "/api/v1/people/"+root.Person.ID+"/account", domain.AccountInput{Username: "superadmin", JabatanID: root.Person.JabatanID, Active: false}, cookie, root.CSRF, root.Person.Version)
	if w.Code != 403 {
		t.Fatalf("last admin deactivated: %d %s", w.Code, w.Body)
	}
	demote := root.Person.PersonInput
	demote.JabatanID = nil
	call[any](t, h, "PUT", "/api/v1/people/"+root.Person.ID, root.Person.Version, demote, 403)
	call[any](t, h, "DELETE", "/api/v1/permissions/"+viewID, 1, nil, 403)
	if w := rawAuth(h, "POST", "/api/v1/auth/logout", map[string]string{}, readerCookie, reader.CSRF, 0); w.Code != 204 {
		t.Fatal("logout failed")
	}
	if w := rawAuth(h, "GET", "/api/v1/auth/me", nil, readerCookie, "", 0); w.Code != 401 {
		t.Fatal("logged-out session accepted")
	}
	if e = store.Bootstrap(ctx, "a-different-password-2027"); e != nil {
		t.Fatal(e)
	}
	loginTest(t, h, "superadmin", "test-password-2027")
	for i := 0; i < 11; i++ {
		w = rawAuth(h, "POST", "/api/v1/auth/login", map[string]string{"username": "unknown", "password": "incorrect-password"}, nil, "", 0)
	}
	if w.Code != 429 {
		t.Fatal("login rate limit missing")
	}
}
