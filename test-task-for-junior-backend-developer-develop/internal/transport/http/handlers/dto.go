package handlers

import (
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

// ── Recurrence ────────────────────────────────────────────────────────────────

type recurrenceSettingsDTO struct {
	// daily: gap between occurrences in days (default 1)
	Interval *int `json:"interval,omitempty"`
	// monthly: calendar day 1–30
	DayOfMonth *int `json:"day_of_month,omitempty"`
	// specific_dates: explicit list of RFC3339 timestamps
	Dates []time.Time `json:"dates,omitempty"`
	// generation horizon — one is required except for specific_dates
	EndDate     *time.Time `json:"end_date,omitempty"`
	Occurrences *int       `json:"occurrences,omitempty"`
}

type recurrenceDTO struct {
	Type     taskdomain.RecurrenceType `json:"type"`
	Settings recurrenceSettingsDTO     `json:"settings"`
}

// ── Request DTOs ──────────────────────────────────────────────────────────────

type taskCreateDTO struct {
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	Status      taskdomain.Status         `json:"status"`
	ScheduledAt *time.Time                `json:"scheduled_at,omitempty"`
	Recurrence  *recurrenceDTO            `json:"recurrence,omitempty"`
}

type taskUpdateDTO struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      taskdomain.Status `json:"status"`
	ScheduledAt *time.Time        `json:"scheduled_at,omitempty"`
}

// ── Response DTOs ─────────────────────────────────────────────────────────────

type taskDTO struct {
	ID                 int64                          `json:"id"`
	Title              string                         `json:"title"`
	Description        string                         `json:"description"`
	Status             taskdomain.Status              `json:"status"`
	ScheduledAt        *time.Time                     `json:"scheduled_at,omitempty"`
	RecurrenceGroupID  *string                        `json:"recurrence_group_id,omitempty"`
	RecurrenceType     *taskdomain.RecurrenceType     `json:"recurrence_type,omitempty"`
	RecurrenceSettings *recurrenceSettingsDTO         `json:"recurrence_settings,omitempty"`
	CreatedAt          time.Time                      `json:"created_at"`
	UpdatedAt          time.Time                      `json:"updated_at"`
}

type recurringCreateResponseDTO struct {
	RecurrenceGroupID string    `json:"recurrence_group_id"`
	Count             int       `json:"count"`
	Tasks             []taskDTO `json:"tasks"`
}

func newTaskDTO(task *taskdomain.Task) taskDTO {
	dto := taskDTO{
		ID:                task.ID,
		Title:             task.Title,
		Description:       task.Description,
		Status:            task.Status,
		ScheduledAt:       task.ScheduledAt,
		RecurrenceGroupID: task.RecurrenceGroupID,
		RecurrenceType:    task.RecurrenceType,
		CreatedAt:         task.CreatedAt,
		UpdatedAt:         task.UpdatedAt,
	}

	if task.RecurrenceSettings != nil {
		s := task.RecurrenceSettings
		dto.RecurrenceSettings = &recurrenceSettingsDTO{
			Interval:    s.Interval,
			DayOfMonth:  s.DayOfMonth,
			Dates:       s.Dates,
			EndDate:     s.EndDate,
			Occurrences: s.Occurrences,
		}
	}

	return dto
}
