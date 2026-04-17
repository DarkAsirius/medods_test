package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	settingsJSON, err := marshalSettings(task.RecurrenceSettings)
	if err != nil {
		return nil, err
	}

	const query = `
		INSERT INTO tasks (title, description, status, scheduled_at, recurrence_type, recurrence_settings, recurrence_group_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, title, description, status, scheduled_at, recurrence_type, recurrence_settings, recurrence_group_id, created_at, updated_at
	`

	row := r.pool.QueryRow(ctx, query,
		task.Title, task.Description, task.Status,
		task.ScheduledAt, recurrenceTypeStr(task.RecurrenceType),
		settingsJSON, task.RecurrenceGroupID,
		task.CreatedAt, task.UpdatedAt,
	)

	return scanTask(row)
}

func (r *Repository) CreateBatch(ctx context.Context, tasks []*taskdomain.Task) ([]*taskdomain.Task, error) {
	if len(tasks) == 0 {
		return nil, nil
	}

	// Build a multi-row INSERT with RETURNING.
	const colsPerRow = 9
	args := make([]any, 0, len(tasks)*colsPerRow)
	placeholders := make([]string, 0, len(tasks))

	for i, t := range tasks {
		settingsJSON, err := marshalSettings(t.RecurrenceSettings)
		if err != nil {
			return nil, err
		}

		base := i * colsPerRow
		placeholders = append(placeholders, fmt.Sprintf(
			"($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9,
		))
		args = append(args,
			t.Title, t.Description, t.Status,
			t.ScheduledAt, recurrenceTypeStr(t.RecurrenceType),
			settingsJSON, t.RecurrenceGroupID,
			t.CreatedAt, t.UpdatedAt,
		)
	}

	query := `
		INSERT INTO tasks (title, description, status, scheduled_at, recurrence_type, recurrence_settings, recurrence_group_id, created_at, updated_at)
		VALUES ` + strings.Join(placeholders, ",") + `
		RETURNING id, title, description, status, scheduled_at, recurrence_type, recurrence_settings, recurrence_group_id, created_at, updated_at
	`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var created []*taskdomain.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		created = append(created, t)
	}

	return created, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, scheduled_at, recurrence_type, recurrence_settings, recurrence_group_id, created_at, updated_at
		FROM tasks
		WHERE id = $1
	`

	row := r.pool.QueryRow(ctx, query, id)
	found, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	return found, nil
}

func (r *Repository) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
		UPDATE tasks
		SET title       = $1,
		    description = $2,
		    status      = $3,
		    scheduled_at = $4,
		    updated_at  = $5
		WHERE id = $6
		RETURNING id, title, description, status, scheduled_at, recurrence_type, recurrence_settings, recurrence_group_id, created_at, updated_at
	`

	row := r.pool.QueryRow(ctx, query,
		task.Title, task.Description, task.Status,
		task.ScheduledAt, task.UpdatedAt, task.ID,
	)
	updated, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	return updated, nil
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM tasks WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}

	return nil
}

func (r *Repository) DeleteGroup(ctx context.Context, groupID string) error {
	const query = `DELETE FROM tasks WHERE recurrence_group_id = $1`

	result, err := r.pool.Exec(ctx, query, groupID)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}

	return nil
}

func (r *Repository) List(ctx context.Context) ([]taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, scheduled_at, recurrence_type, recurrence_settings, recurrence_group_id, created_at, updated_at
		FROM tasks
		ORDER BY id DESC
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]taskdomain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}

	return tasks, rows.Err()
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (*taskdomain.Task, error) {
	var (
		task            taskdomain.Task
		status          string
		scheduledAt     *time.Time
		recurrenceType  *string
		settingsRaw     []byte
		groupID         *string
	)

	if err := scanner.Scan(
		&task.ID,
		&task.Title,
		&task.Description,
		&status,
		&scheduledAt,
		&recurrenceType,
		&settingsRaw,
		&groupID,
		&task.CreatedAt,
		&task.UpdatedAt,
	); err != nil {
		return nil, err
	}

	task.Status = taskdomain.Status(status)
	task.ScheduledAt = scheduledAt
	task.RecurrenceGroupID = groupID

	if recurrenceType != nil {
		rt := taskdomain.RecurrenceType(*recurrenceType)
		task.RecurrenceType = &rt
	}

	if settingsRaw != nil {
		var s taskdomain.RecurrenceSettings
		if err := json.Unmarshal(settingsRaw, &s); err != nil {
			return nil, err
		}
		task.RecurrenceSettings = &s
	}

	return &task, nil
}

func marshalSettings(s *taskdomain.RecurrenceSettings) ([]byte, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

func recurrenceTypeStr(rt *taskdomain.RecurrenceType) *string {
	if rt == nil {
		return nil
	}
	s := string(*rt)
	return &s
}
