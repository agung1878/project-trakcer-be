package repository

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"project_tracker/internal/auth"
	"project_tracker/internal/domain"
	"strings"
)

var ErrCredentials = errors.New("invalid username or password")
var ErrSession = errors.New("session expired")
var ErrForbidden = errors.New("permission denied")
var ErrRate = errors.New("too many login attempts; try again later")

func (s *Store) Bootstrap(ctx context.Context, password string) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(2027,3)`); e != nil {
			return e
		}
		var exists bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM people WHERE lower(username)='superadmin')`).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return nil
		}
		if password == "" {
			return errors.New("BOOTSTRAP_SUPERADMIN_PASSWORD is required for initial setup")
		}
		hash, e := auth.Hash(password)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO people(name,username,password_hash,jabatan_id,must_change_password) SELECT 'Superadmin','superadmin',$1,id,true FROM jabatan WHERE is_superadmin`, hash)
		return e
	})
}
func (s *Store) Login(ctx context.Context, username, password, ip string) (domain.Session, string, error) {
	var view domain.Session
	key := auth.Digest(ip + "|" + strings.ToLower(strings.TrimSpace(username)))
	var attempts int
	e := s.Pool.QueryRow(ctx, `INSERT INTO login_attempts(key,attempts) VALUES($1,1) ON CONFLICT(key) DO UPDATE SET attempts=CASE WHEN login_attempts.window_start<now()-interval '15 minutes' THEN 1 ELSE login_attempts.attempts+1 END,window_start=CASE WHEN login_attempts.window_start<now()-interval '15 minutes' THEN now() ELSE login_attempts.window_start END RETURNING attempts`, key).Scan(&attempts)
	if e != nil {
		return view, "", e
	}
	if attempts > 10 {
		return view, "", ErrRate
	}
	var id, hash string
	e = s.Pool.QueryRow(ctx, `SELECT p.id,p.password_hash FROM people p JOIN jabatan j ON j.id=p.jabatan_id WHERE lower(p.username)=lower($1) AND p.is_active AND j.is_active AND p.password_hash IS NOT NULL`, strings.TrimSpace(username)).Scan(&id, &hash)
	if e != nil {
		if !errors.Is(e, pgx.ErrNoRows) {
			return view, "", e
		}
		_, _ = auth.Hash("dummy-password-for-timing")
		return view, "", ErrCredentials
	}
	if !auth.Verify(password, hash) {
		return view, "", ErrCredentials
	}
	token, e := auth.Token()
	if e != nil {
		return view, "", e
	}
	csrf, e := auth.Token()
	if e != nil {
		return view, "", e
	}
	_, e = s.Pool.Exec(ctx, `INSERT INTO sessions(token_hash,csrf,person_id,expires_at) VALUES($1,$2,$3,now()+interval '8 hours')`, auth.Digest(token), csrf, id)
	if e != nil {
		return view, "", e
	}
	if _, e = s.Pool.Exec(ctx, `DELETE FROM login_attempts WHERE key=$1`, key); e != nil {
		return view, "", e
	}
	view, e = s.Session(ctx, token)
	return view, token, e
}
func (s *Store) Session(ctx context.Context, token string) (domain.Session, error) {
	var view domain.Session
	var id string
	e := s.Pool.QueryRow(ctx, `SELECT p.id,s.csrf,j.is_superadmin FROM sessions s JOIN people p ON p.id=s.person_id JOIN jabatan j ON j.id=p.jabatan_id WHERE s.token_hash=$1 AND s.expires_at>now() AND p.is_active AND j.is_active`, auth.Digest(token)).Scan(&id, &view.CSRF, &view.Superadmin)
	if errors.Is(e, pgx.ErrNoRows) {
		return view, ErrSession
	}
	if e != nil {
		return view, e
	}
	view.Person, e = s.GetPerson(ctx, id)
	if e != nil {
		return view, e
	}
	rows, e := s.Pool.Query(ctx, `SELECT code FROM permissions p JOIN jabatan_permissions jp ON jp.permission_id=p.id WHERE jp.jabatan_id=$1 ORDER BY code`, view.Person.JabatanID)
	if e != nil {
		return view, e
	}
	view.Permissions, e = pgx.CollectRows(rows, pgx.RowTo[string])
	if view.Permissions == nil {
		view.Permissions = []string{}
	}
	return view, e
}
func (s *Store) Logout(ctx context.Context, token string) error {
	_, e := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, auth.Digest(token))
	return e
}
func (s *Store) ChangePassword(ctx context.Context, id, old, next string) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		var hash string
		if e := tx.QueryRow(ctx, `SELECT password_hash FROM people WHERE id=$1 FOR UPDATE`, id).Scan(&hash); e != nil {
			return e
		}
		if !auth.Verify(old, hash) {
			return ErrCredentials
		}
		if old == next {
			return ErrConstraint
		}
		hash, e := auth.Hash(next)
		if e != nil {
			return ErrConstraint
		}
		_, e = tx.Exec(ctx, `UPDATE people SET password_hash=$2,must_change_password=false,version=version+1,updated_at=now() WHERE id=$1`, id, hash)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `DELETE FROM sessions WHERE person_id=$1`, id)
		return e
	})
}
func guardAccount(ctx context.Context, tx pgx.Tx, id string, jabatanID *string, active bool) error {
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(2027,3)`); e != nil {
		return e
	}
	var currentSuper, nextSuper bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM people p JOIN jabatan j ON p.jabatan_id=j.id WHERE p.id=$1 AND j.is_superadmin AND p.is_active AND p.password_hash IS NOT NULL)`, id).Scan(&currentSuper); e != nil {
		return e
	}
	if jabatanID != nil && active {
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM jabatan WHERE id=$1 AND is_superadmin AND is_active)`, jabatanID).Scan(&nextSuper); e != nil {
			return e
		}
	}
	if currentSuper && !nextSuper {
		var count int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM people p JOIN jabatan j ON j.id=p.jabatan_id WHERE p.id<>$1 AND j.is_superadmin AND p.is_active AND p.password_hash IS NOT NULL`, id).Scan(&count); e != nil {
			return e
		}
		if count == 0 {
			return ErrForbidden
		}
	}
	return nil
}
func (s *Store) SaveAccount(ctx context.Context, id string, version int64, in domain.AccountInput) (domain.Person, error) {
	var result domain.Person
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if e := guardAccount(ctx, tx, id, in.JabatanID, in.Active && strings.TrimSpace(in.Username) != ""); e != nil {
			return e
		}
		if e := lockProfile(ctx, tx, "people", id, version); e != nil {
			return e
		}
		hash := ""
		if in.Password != "" {
			var e error
			hash, e = auth.Hash(in.Password)
			if e != nil {
				return ErrConstraint
			}
		}
		_, e := tx.Exec(ctx, `UPDATE people SET username=NULLIF(lower($2),''),email=NULLIF(lower($3),''),jabatan_id=$4,is_active=$5,password_hash=CASE WHEN $6='' THEN password_hash ELSE $6 END,must_change_password=CASE WHEN $6='' THEN must_change_password ELSE true END,version=version+1,updated_at=now() WHERE id=$1`, id, strings.TrimSpace(in.Username), strings.TrimSpace(in.Email), in.JabatanID, in.Active, hash)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `DELETE FROM sessions WHERE person_id=$1`, id); e != nil {
			return e
		}
		result, e = one[domain.Person](ctx, tx, personSelect+`WHERE id=$1`, id)
		return e
	})
	return result, err
}
