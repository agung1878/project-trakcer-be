package repository

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"project_tracker/internal/domain"
)

const stageSelect = `SELECT s.id,s.project_id,s.position,s.name,s.division,
 coalesce(s.target_date::text,'') AS target_date,s.weight,s.done,
 coalesce(s.completed_on::text,'') AS completed_on,s.notes,s.source,
 ARRAY(SELECT a.person_id FROM stage_assignees a WHERE a.stage_id=s.id ORDER BY a.position) AS assignee_ids
 FROM stages s `

func (s *Store) ListStages(ctx context.Context, projectID string) ([]domain.Stage, int64, error) {
	var result []domain.Stage
	version, err := s.readProject(ctx, projectID, func(tx pgx.Tx) error {
		var err error
		result, err = many[domain.Stage](ctx, tx, stageSelect+`WHERE s.project_id=$1 ORDER BY s.position`, projectID)
		return err
	})
	return result, version, err
}
func (s *Store) GetStage(ctx context.Context, projectID, id string) (domain.Stage, int64, error) {
	var result domain.Stage
	version, err := s.readProject(ctx, projectID, func(tx pgx.Tx) error {
		var err error
		result, err = one[domain.Stage](ctx, tx, stageSelect+`WHERE s.project_id=$1 AND s.id=$2`, projectID, id)
		return err
	})
	return result, version, err
}

// SaveStage appends when id=0; otherwise it fully replaces one stage. Assignment
// replacement, completion normalization, and version increments commit together.
func (s *Store) SaveStage(ctx context.Context, projectID, id string, expected int64, input domain.StageInput) (domain.Stage, int64, error) {
	var result domain.Stage
	version, err := s.projectWrite(ctx, projectID, expected, func(tx pgx.Tx) error {
		var previous *domain.StageInput
		if id != "" {
			old, err := one[domain.Stage](ctx, tx, stageSelect+`WHERE s.project_id=$1 AND s.id=$2`, projectID, id)
			if err != nil {
				return err
			}
			previous = &old.StageInput
		}
		domain.NormalizeCompletion(&input, previous, s.Now().In(s.Location).Format(time.DateOnly))
		if id == "" {
			var count int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM stages WHERE project_id=$1`, projectID).Scan(&count); err != nil {
				return err
			}
			if count >= 1000 {
				return ErrConstraint
			}
			err := tx.QueryRow(ctx, `INSERT INTO stages(project_id,name,division,target_date,weight,done,completed_on,notes,source,position)
			 SELECT $1,$2,$3,NULLIF($4,'')::date,$5,$6,NULLIF($7,'')::date,$8,$9,coalesce(max(position)+1,0) FROM stages WHERE project_id=$1 RETURNING id`, projectID, input.Name, input.Division, input.Target, input.Weight, input.Done, input.DoneAt, input.Notes, input.Source).Scan(&id)
			if err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE stages SET name=$3,division=$4,target_date=NULLIF($5,'')::date,weight=$6,done=$7,completed_on=NULLIF($8,'')::date,notes=$9,source=$10 WHERE id=$2 AND project_id=$1`, projectID, id, input.Name, input.Division, input.Target, input.Weight, input.Done, input.DoneAt, input.Notes, input.Source); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM stage_assignees WHERE stage_id=$1`, id); err != nil {
			return err
		}
		for i, personID := range input.AssigneeIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO stage_assignees(stage_id,person_id,position) VALUES($1,$2,$3)`, id, personID, i); err != nil {
				return err
			}
		}
		var err error
		result, err = one[domain.Stage](ctx, tx, stageSelect+`WHERE s.id=$1`, id)
		return err
	})
	return result, version, err
}
func (s *Store) DeleteStage(ctx context.Context, projectID, id string, expected int64) (int64, error) {
	return s.projectWrite(ctx, projectID, expected, func(tx pgx.Tx) error {
		var position int
		if err := tx.QueryRow(ctx, `DELETE FROM stages WHERE project_id=$1 AND id=$2 RETURNING position`, projectID, id).Scan(&position); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE stages SET position=position-1 WHERE project_id=$1 AND position>$2`, projectID, position)
		return err
	})
}
func (s *Store) ReorderStages(ctx context.Context, projectID string, expected int64, ids []string) (int64, error) {
	return s.projectWrite(ctx, projectID, expected, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM stages WHERE project_id=$1 ORDER BY id`, projectID)
		if err != nil {
			return err
		}
		existing, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		sorted := slices.Clone(ids)
		slices.Sort(sorted)
		if !slices.Equal(existing, sorted) {
			return ErrOrder
		}
		for position, id := range ids {
			if _, err = tx.Exec(ctx, `UPDATE stages SET position=$3 WHERE project_id=$1 AND id=$2`, projectID, id, position); err != nil {
				return err
			}
		}
		return nil
	})
}
