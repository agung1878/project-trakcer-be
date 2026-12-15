package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"project_tracker/internal/domain"
	"project_tracker/internal/repository"
	"project_tracker/migrations"
)

// Every run gets a fresh schema inside an explicitly selected test database.
// No production tables or existing schemas are truncated by this test.
func integrationStore(t *testing.T) *repository.Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set; PostgreSQL integration test skipped")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("TEST_DATABASE_URL must select a dedicated database ending in _test")
	}
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("tracker_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		admin.Close(ctx)
		t.Fatal(err)
	}
	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
		admin.Close(ctx)
	})
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.ConnConfig.RuntimeParams["DateStyle"] = "ISO, YMD"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	pool, err = pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = migrations.Apply(ctx, pool); err != nil {
		t.Fatalf("second migration run: %v", err)
	}
	if err = migrations.Check(ctx, pool); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	store := repository.New(pool, loc)
	store.Now = func() time.Time { return time.Date(2027, 1, 4, 18, 0, 0, 0, time.UTC) }
	return store
}

func integrationRequest(h http.Handler, method, path string, version int64, body any) *httptest.ResponseRecorder {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	r := localRequest(method, path, string(raw))
	if version > 0 {
		r.Header.Set("If-Match", fmt.Sprintf("\"%d\"", version))
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func call[T any](t *testing.T, h http.Handler, method, path string, version int64, body any, status int) T {
	t.Helper()
	w := integrationRequest(h, method, path, version, body)
	if w.Code != status {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	var result T
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode response: %v: %s", err, w.Body)
		}
	}
	return result
}

type stageResult struct {
	Data    domain.Stage `json:"data"`
	Version int64        `json:"version"`
}
type listResult[T any] struct {
	Data    []T   `json:"data"`
	Version int64 `json:"version"`
}
type versionResult struct {
	Version int64 `json:"version"`
}

func TestCRUDIntegration(t *testing.T) {
	store := integrationStore(t)
	h := New(store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	input := domain.ProjectInput{Code: "PRJ-01", Name: "Contoh", Client: "Fiktif", StartDate: "2027-01-01", EndDate: "2027-03-01", Status: "Berjalan"}
	p := call[domain.Project](t, h, "POST", "/api/v1/projects", 0, input, 201)
	if p.ID <= 0 || p.Version != 1 || p.Progress != 0 {
		t.Fatalf("invalid created project: %+v", p)
	}
	path := fmt.Sprintf("/api/v1/projects/%d", p.ID)
	person := call[domain.Person](t, h, "POST", "/api/v1/people", 0, domain.PersonInput{Name: "Fiktif", Division: "Product"}, 201)
	personPath := fmt.Sprintf("/api/v1/people/%d", person.ID)
	sh := call[domain.Stakeholder](t, h, "POST", "/api/v1/stakeholders", 0, domain.StakeholderInput{Name: "PIC Klien", Role: "Klien"}, 201)
	shPath := fmt.Sprintf("/api/v1/stakeholders/%d", sh.ID)
	memberBody := map[string]any{"members": []domain.Member{{PersonID: person.ID, Role: "pic"}}}
	m := call[listResult[domain.Member]](t, h, "PUT", path+"/members", p.Version, memberBody, 200)
	p.Version = m.Version
	call[any](t, h, "DELETE", personPath, person.Version, nil, 409)
	// An invalid second member must roll back the initial replacement too.
	call[any](t, h, "PUT", path+"/members", p.Version, map[string]any{"members": []domain.Member{{PersonID: person.ID, Role: "qa"}, {PersonID: 999999, Role: "prog"}}}, 409)
	team := call[listResult[domain.Member]](t, h, "GET", path+"/members", 0, nil, 200)
	if team.Version != p.Version || len(team.Data) != 1 || team.Data[0].Role != "pic" {
		t.Fatalf("replacement did not roll back: %+v", team)
	}
	personInput := person.PersonInput
	personInput.Name = "Nama baru"
	person = call[domain.Person](t, h, "PUT", personPath, person.Version, personInput, 200)
	if person.ID != team.Data[0].PersonID {
		t.Fatal("rename broke assignment identity")
	}
	filtered := call[domain.Page[domain.Project]](t, h, "GET", fmt.Sprintf("/api/v1/projects?pic_id=%d&q=contoh&status=Berjalan&limit=1", person.ID), 0, nil, 200)
	if len(filtered.Data) != 1 || filtered.Data[0].ID != p.ID {
		t.Fatalf("filter: %+v", filtered)
	}

	firstInput := domain.StageInput{Name: "Brief", Division: "Product", Weight: 1, Done: true, AssigneeIDs: []int64{person.ID}}
	first := call[stageResult](t, h, "POST", path+"/stages", p.Version, firstInput, 201)
	if first.Data.DoneAt != "2027-01-05" {
		t.Fatalf("completion ignored report timezone: %s", first.Data.DoneAt)
	}
	second := call[stageResult](t, h, "POST", path+"/stages", first.Version, domain.StageInput{Name: "Build", Division: "Programmer", Weight: 3}, 201)
	p = call[domain.Project](t, h, "GET", path, 0, nil, 200)
	if p.Progress != 25 || p.TotalStages != 2 || p.CompletedStages != 1 {
		t.Fatalf("weighted progress: %+v", p)
	}
	stagePath := fmt.Sprintf("%s/stages/%d", path, first.Data.ID)
	edited := first.Data.StageInput
	edited.Name = "Brief revised"
	edited.DoneAt = ""
	first = call[stageResult](t, h, "PUT", stagePath, p.Version, edited, 200)
	if first.Data.DoneAt != "2027-01-05" {
		t.Fatal("editing completed stage changed completion history")
	}
	bad := first.Data.StageInput
	bad.Name = "Should roll back"
	bad.AssigneeIDs = []int64{999999}
	call[any](t, h, "PUT", stagePath, first.Version, bad, 409)
	preserved := call[stageResult](t, h, "GET", stagePath, 0, nil, 200)
	if preserved.Version != first.Version || preserved.Data.Name != first.Data.Name {
		t.Fatal("failed stage edit was not atomic")
	}
	call[any](t, h, "PUT", stagePath, second.Version, edited, 409)
	first.Data.Done = false
	reopened := call[stageResult](t, h, "PUT", stagePath, first.Version, first.Data.StageInput, 200)
	if reopened.Data.DoneAt != "" {
		t.Fatal("reopening did not clear completion date")
	}
	order := call[versionResult](t, h, "PUT", path+"/stages/order", reopened.Version, map[string]any{"ids": []int64{second.Data.ID, first.Data.ID}}, 200)
	stages := call[listResult[domain.Stage]](t, h, "GET", path+"/stages", 0, nil, 200)
	if stages.Data[0].ID != second.Data.ID || stages.Data[1].Position != 1 {
		t.Fatalf("wrong stage order: %+v", stages)
	}
	call[any](t, h, "PUT", path+"/stages/order", order.Version, map[string]any{"ids": []int64{first.Data.ID}}, 422)
	other := call[domain.Project](t, h, "POST", "/api/v1/projects", 0, input, 201)
	call[any](t, h, "GET", fmt.Sprintf("/api/v1/projects/%d/stages/%d", other.ID, first.Data.ID), 0, nil, 404)

	linked := call[listResult[int64]](t, h, "PUT", path+"/stakeholders", order.Version, map[string]any{"ids": []int64{sh.ID}}, 200)
	call[any](t, h, "DELETE", shPath, sh.Version, nil, 409)
	raciItems := []domain.RACIAssignment{{Activity: "scope", Subject: "pic", Value: "R"}, {Activity: "scope", Subject: "stakeholder", StakeholderID: &sh.ID, Value: "A"}}
	raci := call[listResult[domain.RACIAssignment]](t, h, "PUT", path+"/raci", linked.Version, map[string]any{"assignments": raciItems}, 200)
	retained := call[listResult[int64]](t, h, "PUT", path+"/stakeholders", raci.Version, map[string]any{"ids": []int64{sh.ID}}, 200)
	raci = call[listResult[domain.RACIAssignment]](t, h, "GET", path+"/raci", 0, nil, 200)
	if len(raci.Data) != 2 {
		t.Fatal("retained stakeholder lost RACI")
	}
	departed := call[listResult[int64]](t, h, "PUT", path+"/stakeholders", retained.Version, map[string]any{"ids": []int64{}}, 200)
	raci = call[listResult[domain.RACIAssignment]](t, h, "GET", path+"/raci", 0, nil, 200)
	if len(raci.Data) != 1 || raci.Data[0].Subject != "pic" {
		t.Fatal("departed stakeholder RACI was not removed selectively")
	}
	shInput := sh.StakeholderInput
	shInput.Name = "Client updated"
	sh = call[domain.Stakeholder](t, h, "PUT", shPath, sh.Version, shInput, 200)
	call[domain.Stakeholder](t, h, "GET", shPath, 0, nil, 200)
	call[any](t, h, "DELETE", shPath, sh.Version, nil, 204)
	call[any](t, h, "GET", shPath, 0, nil, 404)

	// Two simultaneous writes using one aggregate version: exactly one succeeds.
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); statuses <- integrationRequest(h, "PUT", path, departed.Version, input).Code }()
	}
	wg.Wait()
	close(statuses)
	got := []int{}
	for status := range statuses {
		got = append(got, status)
	}
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 409}) {
		t.Fatalf("concurrent writes returned %v", got)
	}
	p = call[domain.Project](t, h, "GET", path, 0, nil, 200)
	deleted := integrationRequest(h, "DELETE", stagePath, p.Version, nil)
	if deleted.Code != 204 {
		t.Fatalf("delete stage: %s", deleted.Body)
	}
	stages = call[listResult[domain.Stage]](t, h, "GET", path+"/stages", 0, nil, 200)
	if len(stages.Data) != 1 || stages.Data[0].Position != 0 {
		t.Fatal("stage deletion did not compact ordering")
	}
	call[any](t, h, "DELETE", path, stages.Version, nil, 204)
	call[any](t, h, "GET", path, 0, nil, 404)
	var count int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM stages WHERE project_id=$1`, p.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("stage cascade: count=%d err=%v", count, err)
	}
	call[any](t, h, "DELETE", personPath, person.Version, nil, 204)
	call[any](t, h, "DELETE", fmt.Sprintf("/api/v1/projects/%d", other.ID), other.Version, nil, 204)
	empty := call[domain.Page[domain.Project]](t, h, "GET", "/api/v1/projects", 0, nil, 200)
	if empty.Data == nil || len(empty.Data) != 0 {
		t.Fatalf("empty collection must be []: %+v", empty)
	}
	call[map[string]string](t, h, "GET", "/readyz", 0, nil, 200)
	if _, err := store.Pool.Exec(ctx, `INSERT INTO projects(name,start_date,end_date,status) VALUES('Bad','2027-03-01','2027-01-01','Berjalan')`); err == nil {
		t.Fatal("database accepted reversed date range")
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE schema_migrations SET checksum='changed'`); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Check(ctx, store.Pool); err == nil {
		t.Fatal("schema checksum mismatch was accepted")
	}
}
