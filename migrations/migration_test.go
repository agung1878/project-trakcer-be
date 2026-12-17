package migrations

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUUIDMigrationPreservesExistingRelationships(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("dedicated _test database required")
	}
	admin, e := pgx.Connect(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close(ctx)
	schema := pgx.Identifier{fmt.Sprintf("upgrade_%d", time.Now().UnixNano())}.Sanitize()
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg.ConnConfig.RuntimeParams["search_path"] = strings.Trim(schema, `"`)
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	if _, e = pool.Exec(ctx, `CREATE TABLE schema_migrations(name text PRIMARY KEY,checksum text NOT NULL,applied_at timestamptz DEFAULT now())`); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"001_tracker.sql", "002_project_hierarchy.sql"} {
		body, e := files.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, string(body)); e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, `INSERT INTO schema_migrations(name,checksum) VALUES($1,$2)`, name, fmt.Sprintf("%x", sha256.Sum256(body))); e != nil {
			t.Fatal(e)
		}
	}
	_, e = pool.Exec(ctx, `INSERT INTO projects(name,code,start_date,end_date,status) VALUES('Parent','OLD','2027-01-01','2027-12-31','Berjalan');
 INSERT INTO projects(name,parent_project_id,start_date,end_date,status) VALUES('Child',1,'2027-01-01','2027-12-31','Belum mulai');
 INSERT INTO people(name,job_title) VALUES('Fiktif','Developer'),('Lain','developer');
 INSERT INTO stakeholders(name,role) VALUES('Client','Klien');
 INSERT INTO stages(project_id,name,division,weight,position) VALUES(2,'Build','Programmer',3,0);
 INSERT INTO project_members(project_id,person_id,role,position) VALUES(2,1,'prog',0);
 INSERT INTO stage_assignees(stage_id,person_id,position) VALUES(1,1,0);
 INSERT INTO project_stakeholders(project_id,stakeholder_id,position) VALUES(2,1,0);
 INSERT INTO raci_assignments(project_id,activity_key,subject_key,stakeholder_id,value) VALUES(2,'scope','stakeholder:1',1,'A');`)
	if e != nil {
		t.Fatal(e)
	}
	if e = Apply(ctx, pool); e != nil {
		t.Fatal(e)
	}
	if e = Apply(ctx, pool); e != nil {
		t.Fatal(e)
	}
	var count int
	e = pool.QueryRow(ctx, `SELECT count(*) FROM projects c JOIN projects p ON c.parent_project_id=p.id JOIN stages s ON s.project_id=c.id JOIN project_members m ON m.project_id=c.id JOIN stage_assignees a ON a.stage_id=s.id AND a.person_id=m.person_id JOIN people person ON person.id=m.person_id JOIN jabatan j ON j.id=person.jabatan_id JOIN project_stakeholders ps ON ps.project_id=c.id JOIN raci_assignments r ON r.project_id=c.id AND r.stakeholder_id=ps.stakeholder_id WHERE p.name='Parent' AND p.code='OLD' AND lower(j.nama)='developer' AND r.subject_key='stakeholder:'||r.stakeholder_id::text`).Scan(&count)
	if e != nil || count != 1 {
		t.Fatalf("relationships lost: count=%d err=%v", count, e)
	}
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM legacy_id_map`).Scan(&count); e != nil || count != 6 {
		t.Fatalf("mapping missing: %d %v", count, e)
	}
}
