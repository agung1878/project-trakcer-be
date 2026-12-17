package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"project_tracker/internal/domain"
)

func (s *Store) Members(ctx context.Context, id string) ([]domain.Member, int64, error) {
	var result []domain.Member
	version, err := s.readProject(ctx, id, func(tx pgx.Tx) error {
		var err error
		result, err = many[domain.Member](ctx, tx, `SELECT person_id,role,label FROM project_members WHERE project_id=$1 ORDER BY position`, id)
		return err
	})
	return result, version, err
}
func (s *Store) ReplaceMembers(ctx context.Context, id string, expected int64, items []domain.Member) (int64, error) {
	return s.projectWrite(ctx, id, expected, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM project_members WHERE project_id=$1`, id); err != nil {
			return err
		}
		for position, m := range items {
			if _, err := tx.Exec(ctx, `INSERT INTO project_members(project_id,person_id,role,label,position) VALUES($1,$2,$3,$4,$5)`, id, m.PersonID, m.Role, m.Label, position); err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *Store) ProjectStakeholders(ctx context.Context, id string) ([]string, int64, error) {
	result := []string{}
	version, err := s.readProject(ctx, id, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT stakeholder_id FROM project_stakeholders WHERE project_id=$1 ORDER BY position`, id)
		if err != nil {
			return err
		}
		result, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if result == nil {
			result = []string{}
		}
		return err
	})
	return result, version, err
}
func (s *Store) ReplaceProjectStakeholders(ctx context.Context, id string, expected int64, ids []string) (int64, error) {
	if ids == nil {
		ids = []string{}
	}
	return s.projectWrite(ctx, id, expected, func(tx pgx.Tx) error {
		// Remove only departed stakeholders, preserving RACI for retained members.
		if _, err := tx.Exec(ctx, `DELETE FROM project_stakeholders WHERE project_id=$1 AND NOT(stakeholder_id=ANY($2::uuid[]))`, id, ids); err != nil {
			return err
		}
		// Temporarily move existing positions out of the replacement range.
		if _, err := tx.Exec(ctx, `UPDATE project_stakeholders SET position=position+1000000 WHERE project_id=$1`, id); err != nil {
			return err
		}
		for position, stakeholderID := range ids {
			if _, err := tx.Exec(ctx, `INSERT INTO project_stakeholders(project_id,stakeholder_id,position) VALUES($1,$2,$3)
			 ON CONFLICT (project_id,stakeholder_id) DO UPDATE SET position=EXCLUDED.position`, id, stakeholderID, position); err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *Store) Activities(ctx context.Context) ([]domain.Activity, error) {
	return many[domain.Activity](ctx, s.Pool, `SELECT key,label FROM raci_activities ORDER BY position`)
}
func (s *Store) RACI(ctx context.Context, id string) ([]domain.RACIAssignment, int64, error) {
	var result []domain.RACIAssignment
	version, err := s.readProject(ctx, id, func(tx pgx.Tx) error {
		var err error
		result, err = many[domain.RACIAssignment](ctx, tx, `SELECT activity_key,
		 CASE WHEN stakeholder_id IS NULL THEN 'pic' ELSE 'stakeholder' END AS subject,stakeholder_id,value
		 FROM raci_assignments WHERE project_id=$1 ORDER BY activity_key,subject_key`, id)
		return err
	})
	return result, version, err
}
func (s *Store) ReplaceRACI(ctx context.Context, id string, expected int64, items []domain.RACIAssignment) (int64, error) {
	return s.projectWrite(ctx, id, expected, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM raci_assignments WHERE project_id=$1`, id); err != nil {
			return err
		}
		for _, r := range items {
			if _, err := tx.Exec(ctx, `INSERT INTO raci_assignments(project_id,activity_key,subject_key,stakeholder_id,value) VALUES($1,$2,$3,$4,$5)`, id, r.Activity, subjectKey(r.Subject, r.StakeholderID), r.StakeholderID, r.Value); err != nil {
				return err
			}
		}
		return nil
	})
}
