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

// migrate creates the tasks table if it does not already exist.
func (s *PostgresStore) migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS tasks (
			id   SERIAL PRIMARY KEY,
			text TEXT NOT NULL,
			tags TEXT[] NOT NULL DEFAULT '{}',
			due  TIMESTAMPTZ NOT NULL
		)`)
	return err
}

func (s *PostgresStore) CreateTask(ctx context.Context, text string, tags []string, due time.Time) (int, error) {
	if tags == nil {
		tags = []string{}
	}
	var id int
	err := s.pool.QueryRow(ctx,
		`INSERT INTO tasks (text, tags, due) VALUES ($1, $2, $3) RETURNING id`,
		text, tags, due,
	).Scan(&id)
	return id, err
}

func (s *PostgresStore) GetTask(ctx context.Context, id int) (taskstore.Task, error) {
	var t taskstore.Task
	err := s.pool.QueryRow(ctx,
		`SELECT id, text, tags, due FROM tasks WHERE id = $1`, id,
	).Scan(&t.Id, &t.Text, &t.Tags, &t.Due)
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

func (s *PostgresStore) GetAllTasks(ctx context.Context) ([]taskstore.Task, error) {
	return s.query(ctx, `SELECT id, text, tags, due FROM tasks ORDER BY id`)
}

func (s *PostgresStore) GetTasksByTag(ctx context.Context, tag string) ([]taskstore.Task, error) {
	return s.query(ctx,
		`SELECT id, text, tags, due FROM tasks WHERE $1 = ANY(tags) ORDER BY id`, tag)
}

func (s *PostgresStore) GetTasksByDueDate(ctx context.Context, year int, month time.Month, day int) ([]taskstore.Task, error) {
	return s.query(ctx, `
		SELECT id, text, tags, due FROM tasks
		WHERE EXTRACT(YEAR  FROM due AT TIME ZONE 'UTC') = $1
		  AND EXTRACT(MONTH FROM due AT TIME ZONE 'UTC') = $2
		  AND EXTRACT(DAY   FROM due AT TIME ZONE 'UTC') = $3
		ORDER BY id`, year, int(month), day)
}

// query runs a SELECT and scans the rows into tasks.
func (s *PostgresStore) query(ctx context.Context, sql string, args ...any) ([]taskstore.Task, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := []taskstore.Task{}
	for rows.Next() {
		var t taskstore.Task
		if err := rows.Scan(&t.Id, &t.Text, &t.Tags, &t.Due); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}
