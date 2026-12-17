package repository

import (
	"context"
	"github.com/jackc/pgx/v5"
	"project_tracker/internal/domain"
)

const jabatanSelect = `SELECT id,version,created_at,updated_at,nama AS name,catatan AS notes,is_active AS active,is_superadmin AS superadmin,ARRAY(SELECT permission_id FROM jabatan_permissions WHERE jabatan_id=j.id ORDER BY permission_id) AS permissionids FROM jabatan j `
const permissionSelect = `SELECT id,version,created_at,updated_at,code,nama AS name,is_system AS system FROM permissions `

func (s *Store) Jabatan(ctx context.Context) ([]domain.Jabatan, error) {
	return many[domain.Jabatan](ctx, s.Pool, jabatanSelect+`ORDER BY nama`)
}
func (s *Store) Permissions(ctx context.Context) ([]domain.Permission, error) {
	return many[domain.Permission](ctx, s.Pool, permissionSelect+`ORDER BY code`)
}
func (s *Store) SaveJabatan(ctx context.Context, id string, version int64, in domain.JabatanInput) (domain.Jabatan, error) {
	var result domain.Jabatan
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if id == "" {
			if e := tx.QueryRow(ctx, `INSERT INTO jabatan(nama,catatan,is_active) VALUES($1,$2,$3) RETURNING id`, in.Name, in.Notes, in.Active).Scan(&id); e != nil {
				return e
			}
		} else {
			if e := lockProfile(ctx, tx, "jabatan", id, version); e != nil {
				return e
			}
			var protected bool
			if e := tx.QueryRow(ctx, `SELECT is_superadmin FROM jabatan WHERE id=$1`, id).Scan(&protected); e != nil {
				return e
			}
			if protected {
				return ErrForbidden
			}
			if _, e := tx.Exec(ctx, `UPDATE jabatan SET nama=$2,catatan=$3,is_active=$4,version=version+1,updated_at=now() WHERE id=$1`, id, in.Name, in.Notes, in.Active); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(ctx, `DELETE FROM jabatan_permissions WHERE jabatan_id=$1`, id); e != nil {
			return e
		}
		for _, permission := range in.PermissionIDs {
			if _, e := tx.Exec(ctx, `INSERT INTO jabatan_permissions(jabatan_id,permission_id) VALUES($1,$2)`, id, permission); e != nil {
				return e
			}
		}
		var e error
		result, e = one[domain.Jabatan](ctx, tx, jabatanSelect+`WHERE id=$1`, id)
		return e
	})
	return result, err
}
func (s *Store) SavePermission(ctx context.Context, id string, version int64, in domain.PermissionInput) (domain.Permission, error) {
	if id == "" {
		return one[domain.Permission](ctx, s.Pool, `INSERT INTO permissions(code,nama) VALUES($1,$2) RETURNING id,version,created_at,updated_at,code,nama AS name,is_system AS system`, in.Code, in.Name)
	}
	var result domain.Permission
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if e := lockProfile(ctx, tx, "permissions", id, version); e != nil {
			return e
		}
		var system bool
		var code string
		if e := tx.QueryRow(ctx, `SELECT is_system,code FROM permissions WHERE id=$1`, id).Scan(&system, &code); e != nil {
			return e
		}
		if system && code != in.Code {
			return ErrForbidden
		}
		var e error
		result, e = one[domain.Permission](ctx, tx, `UPDATE permissions SET code=$2,nama=$3,version=version+1,updated_at=now() WHERE id=$1 RETURNING id,version,created_at,updated_at,code,nama AS name,is_system AS system`, id, in.Code, in.Name)
		return e
	})
	return result, err
}
func (s *Store) DeleteMaster(ctx context.Context, kind, id string, version int64) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		if e := lockProfile(ctx, tx, kind, id, version); e != nil {
			return e
		}
		col := "is_system"
		if kind == "jabatan" {
			col = "is_superadmin"
		}
		var protected bool
		if e := tx.QueryRow(ctx, `SELECT `+col+` FROM `+pgx.Identifier{kind}.Sanitize()+` WHERE id=$1`, id).Scan(&protected); e != nil {
			return e
		}
		if protected {
			return ErrForbidden
		}
		_, e := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{kind}.Sanitize()+` WHERE id=$1`, id)
		return e
	})
}
