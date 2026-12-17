package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"project_tracker/internal/domain"
)

const projectSelect = `SELECT p.id,p.version,p.created_at,p.updated_at,p.parent_project_id,p.name,p.client,
 p.start_date::text,p.end_date::text,p.status,p.notes,
 CASE WHEN count(s.id)=0 THEN CASE WHEN p.status='Selesai' THEN 100 ELSE 0 END
 ELSE round(100.0 * coalesce(sum(s.weight) FILTER (WHERE s.done),0) / sum(s.weight))::int END AS progress,
 count(s.id)::int AS total_stages,count(s.id) FILTER (WHERE s.done)::int AS completed_stages
 FROM projects p LEFT JOIN stages s ON s.project_id=p.id `

func (s *Store) ListProjects(ctx context.Context, f domain.ProjectFilter) ([]domain.Project, error) {
	return many[domain.Project](ctx, s.Pool, projectSelect+`
 WHERE ($1='' OR p.status=$1)
 AND ($2='' OR strpos(lower(p.name || ' ' || p.client || ' ' || p.notes),lower($2))>0)
 AND ($3::uuid IS NULL OR EXISTS(SELECT 1 FROM project_members m WHERE m.project_id=p.id AND m.role='pic' AND m.person_id=$3))
 GROUP BY p.id ORDER BY p.start_date,p.id LIMIT $4 OFFSET $5`, f.Status, f.Query, nullableID(f.PICID), f.Limit+1, f.Offset)
}
func (s *Store) GetProject(ctx context.Context, id string) (domain.Project, error) {
	return one[domain.Project](ctx, s.Pool, projectSelect+` WHERE p.id=$1 GROUP BY p.id`, id)
}
func (s *Store) CreateProject(ctx context.Context, p domain.ProjectInput) (domain.Project, error) {
	var result domain.Project
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockHierarchy(ctx, tx); err != nil {
			return err
		}
		if err := validateParent(ctx, tx, "", p.ParentProjectID); err != nil {
			return err
		}
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO projects(parent_project_id,name,client,start_date,end_date,status,notes)
		 VALUES($1,$2,$3,$4::date,$5::date,$6,$7) RETURNING id`, p.ParentProjectID, p.Name, p.Client, p.StartDate, p.EndDate, p.Status, p.Notes).Scan(&id)
		if err != nil {
			return err
		}
		result, err = one[domain.Project](ctx, tx, projectSelect+` WHERE p.id=$1 GROUP BY p.id`, id)
		return err
	})
	return result, err
}
func (s *Store) UpdateProject(ctx context.Context, id string, version int64, p domain.ProjectInput) (domain.Project, error) {
	var result domain.Project
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockHierarchy(ctx, tx); err != nil {
			return err
		}
		if err := lockProject(ctx, tx, id, version); err != nil {
			return err
		}
		if err := validateParent(ctx, tx, id, p.ParentProjectID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE projects SET parent_project_id=$2,name=$3,client=$4,start_date=$5::date,end_date=$6::date,
		 status=$7,notes=$8,version=version+1,updated_at=now() WHERE id=$1`, id, p.ParentProjectID, p.Name, p.Client, p.StartDate, p.EndDate, p.Status, p.Notes)
		if err != nil {
			return err
		}
		result, err = one[domain.Project](ctx, tx, projectSelect+` WHERE p.id=$1 GROUP BY p.id`, id)
		return err
	})
	return result, err
}
func (s *Store) DeleteProject(ctx context.Context, id string, version int64) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockHierarchy(ctx, tx); err != nil {
			return err
		}
		if err := lockProject(ctx, tx, id, version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM projects WHERE id=$1`, id)
		return err
	})
}

// Serialize hierarchy mutations before taking project row locks. Without this,
// two concurrent moves (A under B and B under A) can both pass a cycle check.
func lockHierarchy(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(2027, 2)`)
	return err
}

func validateParent(ctx context.Context, tx pgx.Tx, id string, parentID *string) error {
	if parentID == nil {
		return nil
	}
	if *parentID == id {
		return ErrParentCycle
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1)`, *parentID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrReference
	}
	if id == "" {
		return nil
	}
	var cycle bool
	err := tx.QueryRow(ctx, `WITH RECURSIVE ancestors AS (
		SELECT id,parent_project_id FROM projects WHERE id=$1
		UNION
		SELECT p.id,p.parent_project_id FROM projects p JOIN ancestors a ON p.id=a.parent_project_id
	) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id=$2)`, *parentID, id).Scan(&cycle)
	if err != nil {
		return err
	}
	if cycle {
		return ErrParentCycle
	}
	return nil
}
