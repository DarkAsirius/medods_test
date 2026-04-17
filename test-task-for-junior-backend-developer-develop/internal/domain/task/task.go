package task

import "time"

type Status string

const (
	StatusNew        Status = "new"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
)

func (s Status) Valid() bool {
	switch s {
	case StatusNew, StatusInProgress, StatusDone:
		return true
	default:
		return false
	}
}

type RecurrenceType string

const (
	RecurrenceDaily         RecurrenceType = "daily"
	RecurrenceMonthly       RecurrenceType = "monthly"
	RecurrenceSpecificDates RecurrenceType = "specific_dates"
	RecurrenceEvenDays      RecurrenceType = "even_days"
	RecurrenceOddDays       RecurrenceType = "odd_days"
)

func (rt RecurrenceType) Valid() bool {
	switch rt {
	case RecurrenceDaily, RecurrenceMonthly, RecurrenceSpecificDates, RecurrenceEvenDays, RecurrenceOddDays:
		return true
	default:
		return false
	}
}

// RecurrenceSettings holds type-specific recurrence parameters stored as JSONB.
type RecurrenceSettings struct {
	// Daily: number of days between occurrences (default 1)
	Interval *int `json:"interval,omitempty"`
	// Monthly: day of month 1–30
	DayOfMonth *int `json:"day_of_month,omitempty"`
	// SpecificDates: explicit list of dates
	Dates []time.Time `json:"dates,omitempty"`
	// EndDate and Occurrences define the generation horizon (one is required
	// for daily/monthly/even_days/odd_days; specific_dates ignores both)
	EndDate     *time.Time `json:"end_date,omitempty"`
	Occurrences *int       `json:"occurrences,omitempty"`
}

type Task struct {
	ID                int64              `json:"id"`
	Title             string             `json:"title"`
	Description       string             `json:"description"`
	Status            Status             `json:"status"`
	ScheduledAt       *time.Time         `json:"scheduled_at,omitempty"`
	RecurrenceGroupID *string            `json:"recurrence_group_id,omitempty"`
	RecurrenceType    *RecurrenceType    `json:"recurrence_type,omitempty"`
	RecurrenceSettings *RecurrenceSettings `json:"recurrence_settings,omitempty"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
}
