package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"project_tracker/internal/domain"
)

const projectSelect = `SELECT p.id,p.version,p.created_at,p.updated_at,p.code,p.name,p.client,
 p.start_date::text,p.end_date::text,p.status,p.notes,
 CASE WHEN count(s.id)=0 THEN CASE WHEN p.status='Selesai' THEN 100 ELSE 0 END
 ELSE round(100.0 * coalesce(sum(s.weight) FILTER (WHERE s.done),0) / sum(s.weight))::int END AS progress,
 count(s.id)::int AS total_stages,count(s.id) FILTER (WHERE s.done)::int AS completed_stages
 FROM projects p LEFT JOIN stages s ON s.project_id=p.id `

func (s *Store) ListProjects(ctx context.Context, f domain.ProjectFilter) ([]domain.Project, error) {
	return many[domain.Project](ctx, s.Pool, projectSelect+`
 WHERE ($1='' OR p.status=$1)
 AND ($2='' OR strpos(lower(p.name || ' ' || p.code || ' ' || p.client || ' ' || p.notes),lower($2))>0)
 AND ($3::bigint=0 OR EXISTS(SELECT 1 FROM project_members m WHERE m.project_id=p.id AND m.role='pic' AND m.person_id=$3))
 GROUP BY p.id ORDER BY p.start_date,p.id LIMIT $4 OFFSET $5`, f.Status, f.Query, f.PICID, f.Limit+1, f.Offset)
}
func (s *Store) GetProject(ctx context.Context, id int64) (domain.Project, error) {
	return one[domain.Project](ctx, s.Pool, projectSelect+` WHERE p.id=$1 GROUP BY p.id`, id)
}
func (s *Store) CreateProject(ctx context.Context, p domain.ProjectInput) (domain.Project, error) {
	var result domain.Project
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO projects(code,name,client,start_date,end_date,status,notes)
		 VALUES($1,$2,$3,$4::date,$5::date,$6,$7) RETURNING id`, p.Code, p.Name, p.Client, p.StartDate, p.EndDate, p.Status, p.Notes).Scan(&id)
		if err != nil {
			return err
		}
		result, err = one[domain.Project](ctx, tx, projectSelect+` WHERE p.id=$1 GROUP BY p.id`, id)
		return err
	})
	return result, err
}
func (s *Store) UpdateProject(ctx context.Context, id, version int64, p domain.ProjectInput) (domain.Project, error) {
	var result domain.Project
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockProject(ctx, tx, id, version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE projects SET code=$2,name=$3,client=$4,start_date=$5::date,end_date=$6::date,
		 status=$7,notes=$8,version=version+1,updated_at=now() WHERE id=$1`, id, p.Code, p.Name, p.Client, p.StartDate, p.EndDate, p.Status, p.Notes)
		if err != nil {
			return err
		}
		result, err = one[domain.Project](ctx, tx, projectSelect+` WHERE p.id=$1 GROUP BY p.id`, id)
		return err
	})
	return result, err
}
func (s *Store) DeleteProject(ctx context.Context, id, version int64) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockProject(ctx, tx, id, version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM projects WHERE id=$1`, id)
		return err
	})
}
