package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"project_tracker/internal/domain"
)

const personSelect = `SELECT id,version,created_at,updated_at,name,job_title,division,skills,notes FROM people `
const stakeholderSelect = `SELECT id,version,created_at,updated_at,name,role,focus,communication_style,channel,frequency,report_format FROM stakeholders `

func (s *Store) ListPeople(ctx context.Context, limit, offset int) ([]domain.Person, error) {
	return many[domain.Person](ctx, s.Pool, personSelect+`ORDER BY id LIMIT $1 OFFSET $2`, limit+1, offset)
}
func (s *Store) GetPerson(ctx context.Context, id int64) (domain.Person, error) {
	return one[domain.Person](ctx, s.Pool, personSelect+`WHERE id=$1`, id)
}
func (s *Store) CreatePerson(ctx context.Context, p domain.PersonInput) (domain.Person, error) {
	return one[domain.Person](ctx, s.Pool, `INSERT INTO people(name,job_title,division,skills,notes) VALUES($1,$2,$3,$4,$5) RETURNING *`, p.Name, p.JobTitle, p.Division, p.Skills, p.Notes)
}
func (s *Store) UpdatePerson(ctx context.Context, id, version int64, p domain.PersonInput) (domain.Person, error) {
	var result domain.Person
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockProfile(ctx, tx, "people", id, version); err != nil {
			return err
		}
		var err error
		result, err = one[domain.Person](ctx, tx, `UPDATE people SET name=$2,job_title=$3,division=$4,skills=$5,notes=$6,version=version+1,updated_at=now() WHERE id=$1 RETURNING *`, id, p.Name, p.JobTitle, p.Division, p.Skills, p.Notes)
		return err
	})
	return result, err
}
func (s *Store) DeletePerson(ctx context.Context, id, version int64) error {
	return s.deleteProfile(ctx, "people", id, version)
}

func (s *Store) ListStakeholders(ctx context.Context, limit, offset int) ([]domain.Stakeholder, error) {
	return many[domain.Stakeholder](ctx, s.Pool, stakeholderSelect+`ORDER BY id LIMIT $1 OFFSET $2`, limit+1, offset)
}
func (s *Store) GetStakeholder(ctx context.Context, id int64) (domain.Stakeholder, error) {
	return one[domain.Stakeholder](ctx, s.Pool, stakeholderSelect+`WHERE id=$1`, id)
}
func (s *Store) CreateStakeholder(ctx context.Context, p domain.StakeholderInput) (domain.Stakeholder, error) {
	return one[domain.Stakeholder](ctx, s.Pool, `INSERT INTO stakeholders(name,role,focus,communication_style,channel,frequency,report_format) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING *`, p.Name, p.Role, p.Focus, p.Style, p.Channel, p.Frequency, p.Format)
}
func (s *Store) UpdateStakeholder(ctx context.Context, id, version int64, p domain.StakeholderInput) (domain.Stakeholder, error) {
	var result domain.Stakeholder
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockProfile(ctx, tx, "stakeholders", id, version); err != nil {
			return err
		}
		var err error
		result, err = one[domain.Stakeholder](ctx, tx, `UPDATE stakeholders SET name=$2,role=$3,focus=$4,communication_style=$5,channel=$6,frequency=$7,report_format=$8,version=version+1,updated_at=now() WHERE id=$1 RETURNING *`, id, p.Name, p.Role, p.Focus, p.Style, p.Channel, p.Frequency, p.Format)
		return err
	})
	return result, err
}
func (s *Store) DeleteStakeholder(ctx context.Context, id, version int64) error {
	return s.deleteProfile(ctx, "stakeholders", id, version)
}

// The table name is chosen exclusively by the typed methods above, never by an
// HTTP parameter. Identifiers are quoted as an additional boundary.
func lockProfile(ctx context.Context, tx pgx.Tx, table string, id, expected int64) error {
	var version int64
	if err := tx.QueryRow(ctx, `SELECT version FROM `+pgx.Identifier{table}.Sanitize()+` WHERE id=$1 FOR UPDATE`, id).Scan(&version); err != nil {
		return mapped(err)
	}
	if version != expected {
		return ErrConflict
	}
	return nil
}
func (s *Store) deleteProfile(ctx context.Context, table string, id, version int64) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockProfile(ctx, tx, table, id, version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()+` WHERE id=$1`, id)
		return err
	})
}
