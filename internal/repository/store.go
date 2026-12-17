package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound    = errors.New("resource not found")
	ErrConflict    = errors.New("resource changed; reload it and retry with the current version")
	ErrReference   = errors.New("a referenced resource is missing or still in use")
	ErrConstraint  = errors.New("the operation violates a data constraint")
	ErrParentCycle = errors.New("parent project must not be itself or one of its descendants")
	ErrOrder       = errors.New("ids must contain every stage in this project exactly once")
)

type Store struct {
	Pool     *pgxpool.Pool
	Location *time.Location
	Now      func() time.Time
}

func New(pool *pgxpool.Pool, loc *time.Location) *Store { return &Store{pool, loc, time.Now} }

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func mapped(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503", "23001":
			return ErrReference
		case "23505", "23514", "23502", "22001", "22007", "22008", "22021":
			return ErrConstraint
		case "40001", "40P01", "55P03":
			return ErrConflict
		case "57014":
			return context.DeadlineExceeded
		}
	}
	return err
}
func one[T any](ctx context.Context, q queryer, sql string, args ...any) (T, error) {
	var zero T
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return zero, mapped(err)
	}
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[T])
	return v, mapped(err)
}
func many[T any](ctx context.Context, q queryer, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, mapped(err)
	}
	v, err := pgx.CollectRows(rows, pgx.RowToStructByName[T])
	if v == nil {
		v = []T{}
	}
	return v, mapped(err)
}
func (s *Store) transaction(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if err = fn(tx); err != nil {
		return mapped(err)
	}
	return mapped(tx.Commit(ctx))
}

// lockProject serializes all aggregate writes. Every child mutation shares the
// project ETag, so a stale stage edit cannot silently overwrite a reorder.
func lockProject(ctx context.Context, tx pgx.Tx, id string, expected int64) error {
	var version int64
	if err := tx.QueryRow(ctx, `SELECT version FROM projects WHERE id=$1 FOR UPDATE`, id).Scan(&version); err != nil {
		return mapped(err)
	}
	if version != expected {
		return ErrConflict
	}
	return nil
}
func bumpProject(ctx context.Context, tx pgx.Tx, id string) (int64, error) {
	var version int64
	err := tx.QueryRow(ctx, `UPDATE projects SET version=version+1,updated_at=now() WHERE id=$1 RETURNING version`, id).Scan(&version)
	return version, mapped(err)
}
func (s *Store) projectWrite(ctx context.Context, id string, expected int64, fn func(pgx.Tx) error) (int64, error) {
	var version int64
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if err := lockProject(ctx, tx, id, expected); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		var err error
		version, err = bumpProject(ctx, tx, id)
		return err
	})
	return version, err
}

// readProject makes a child collection and its version a consistent snapshot.
func (s *Store) readProject(ctx context.Context, id string, fn func(pgx.Tx) error) (int64, error) {
	var version int64
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT version FROM projects WHERE id=$1 FOR SHARE`, id).Scan(&version); err != nil {
			return err
		}
		return fn(tx)
	})
	return version, err
}
func subjectKey(subject string, id *string) string {
	if subject == "pic" {
		return "pic"
	}
	return fmt.Sprintf("stakeholder:%s", *id)
}

func nullableID(id string) any {
	if id == "" {
		return nil
	}
	return id
}
