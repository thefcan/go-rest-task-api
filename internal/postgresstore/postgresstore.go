// Package postgresstore implements the task store backed by PostgreSQL, using
// the pgx driver and a connection pool.
package postgresstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// taskColumns is the canonical column list, in the order scanTask expects.
const taskColumns = `id, text, tags, due, status, created_at, updated_at`

// PostgresStore persists tasks in a PostgreSQL database.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// New connects to Postgres using dsn, verifies the connection and ensures the
// schema exists.
func New(ctx context.Context, dsn string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	s := &PostgresStore{pool: pool}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the underlying connection pool.
func (s *PostgresStore) Close() { s.pool.Close() }

// Ping reports whether the database is reachable; it backs /readyz.
func (s *PostgresStore) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// migrate creates the tasks table and, for databases created by an earlier
// schema, adds any missing columns. Each statement is idempotent and run
// separately (pgx's extended protocol allows one statement per Exec).
func (s *PostgresStore) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS tasks (
			id         SERIAL PRIMARY KEY,
			text       TEXT NOT NULL,
			tags       TEXT[] NOT NULL DEFAULT '{}',
			due        TIMESTAMPTZ NOT NULL,
			status     TEXT NOT NULL DEFAULT 'todo',
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`,
		`ALTER TABLE tasks ADD COLUMN IF NOT EXISTS status     TEXT        NOT NULL DEFAULT 'todo'`,
		`ALTER TABLE tasks ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now()`,
		`ALTER TABLE tasks ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`,
	}
	for _, stmt := range stmts {
		if _, err := s.pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) CreateTask(ctx context.Context, text string, tags []string, due time.Time) (taskstore.Task, error) {
	if tags == nil {
		tags = []string{}
	}
	return scanTask(s.pool.QueryRow(ctx,
		`INSERT INTO tasks (text, tags, due) VALUES ($1, $2, $3) RETURNING `+taskColumns,
		text, tags, due,
	))
}

func (s *PostgresStore) GetTask(ctx context.Context, id int) (taskstore.Task, error) {
	t, err := scanTask(s.pool.QueryRow(ctx,
		`SELECT `+taskColumns+` FROM tasks WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return taskstore.Task{}, taskstore.ErrNotFound
	}
	return t, err
}

// UpdateTask applies a partial update. Unset fields are passed as SQL NULL and
// preserved via COALESCE, so a single statement handles any combination.
func (s *PostgresStore) UpdateTask(ctx context.Context, id int, upd taskstore.TaskUpdate) (taskstore.Task, error) {
	var text, tags, due, status any // nil => COALESCE keeps the existing value
	if upd.Text != nil {
		text = *upd.Text
	}
	if upd.Tags != nil {
		tags = *upd.Tags
	}
	if upd.Due != nil {
		due = *upd.Due
	}
	if upd.Status != nil {
		status = string(*upd.Status)
	}

	t, err := scanTask(s.pool.QueryRow(ctx, `
		UPDATE tasks SET
			text       = COALESCE($2, text),
			tags       = COALESCE($3, tags),
			due        = COALESCE($4, due),
			status     = COALESCE($5, status),
			updated_at = now()
		WHERE id = $1
		RETURNING `+taskColumns, id, text, tags, due, status))
	if errors.Is(err, pgx.ErrNoRows) {
		return taskstore.Task{}, taskstore.ErrNotFound
	}
	return t, err
}

func (s *PostgresStore) DeleteTask(ctx context.Context, id int) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return taskstore.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) DeleteAllTasks(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM tasks`)
	return err
}

// ListTasks returns a paginated, id-ordered page plus the total count of tasks
// matching the optional status filter.
func (s *PostgresStore) ListTasks(ctx context.Context, p taskstore.ListParams) ([]taskstore.Task, int, error) {
	var statusFilter any // nil => no filter
	if p.Status != nil {
		statusFilter = string(*p.Status)
	}

	var total int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM tasks WHERE ($1::text IS NULL OR status = $1)`,
		statusFilter,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit, offset := p.Normalize()
	tasks, err := s.query(ctx, `
		SELECT `+taskColumns+` FROM tasks
		WHERE ($1::text IS NULL OR status = $1)
		ORDER BY id
		LIMIT $2 OFFSET $3`, statusFilter, limit, offset)
	return tasks, total, err
}

func (s *PostgresStore) GetTasksByTag(ctx context.Context, tag string) ([]taskstore.Task, error) {
	return s.query(ctx,
		`SELECT `+taskColumns+` FROM tasks WHERE $1 = ANY(tags) ORDER BY id`, tag)
}

func (s *PostgresStore) GetTasksByDueDate(ctx context.Context, year int, month time.Month, day int) ([]taskstore.Task, error) {
	return s.query(ctx, `
		SELECT `+taskColumns+` FROM tasks
		WHERE EXTRACT(YEAR  FROM due AT TIME ZONE 'UTC') = $1
		  AND EXTRACT(MONTH FROM due AT TIME ZONE 'UTC') = $2
		  AND EXTRACT(DAY   FROM due AT TIME ZONE 'UTC') = $3
		ORDER BY id`, year, int(month), day)
}

// scanTask scans a single row in taskColumns order into a Task.
func scanTask(row pgx.Row) (taskstore.Task, error) {
	var t taskstore.Task
	var status string
	err := row.Scan(&t.Id, &t.Text, &t.Tags, &t.Due, &status, &t.CreatedAt, &t.UpdatedAt)
	t.Status = taskstore.Status(status)
	return t, err
}

// query runs a SELECT of taskColumns and scans the rows into tasks.
func (s *PostgresStore) query(ctx context.Context, sql string, args ...any) ([]taskstore.Task, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := []taskstore.Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}
