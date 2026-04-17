package task

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

const maxOccurrences = 365

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error) {
	normalized, err := validateCreateInput(input)
	if err != nil {
		return nil, err
	}

	now := s.now()
	model := &taskdomain.Task{
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		ScheduledAt: normalized.ScheduledAt,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	return s.repo.Create(ctx, model)
}

func (s *Service) CreateRecurring(ctx context.Context, input CreateRecurringInput) (string, []taskdomain.Task, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	if input.Status == "" {
		input.Status = taskdomain.StatusNew
	}

	if err := validateCreateRecurringInput(input); err != nil {
		return "", nil, err
	}

	dates, err := generateDates(input)
	if err != nil {
		return "", nil, err
	}

	if len(dates) == 0 {
		return "", nil, fmt.Errorf("%w: recurrence produces no occurrences", ErrInvalidInput)
	}

	groupID, err := newUUID()
	if err != nil {
		return "", nil, err
	}

	settings := input.Settings
	recurrenceType := input.RecurrenceType
	now := s.now()

	tasks := make([]*taskdomain.Task, 0, len(dates))
	for _, d := range dates {
		d := d
		tasks = append(tasks, &taskdomain.Task{
			Title:              input.Title,
			Description:        input.Description,
			Status:             input.Status,
			ScheduledAt:        &d,
			RecurrenceGroupID:  &groupID,
			RecurrenceType:     &recurrenceType,
			RecurrenceSettings: &settings,
			CreatedAt:          now,
			UpdatedAt:          now,
		})
	}

	created, err := s.repo.CreateBatch(ctx, tasks)
	if err != nil {
		return "", nil, err
	}

	result := make([]taskdomain.Task, len(created))
	for i, t := range created {
		result[i] = *t
	}

	return groupID, result, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	normalized, err := validateUpdateInput(input)
	if err != nil {
		return nil, err
	}

	model := &taskdomain.Task{
		ID:          id,
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		ScheduledAt: normalized.ScheduledAt,
		UpdatedAt:   s.now(),
	}

	return s.repo.Update(ctx, model)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) DeleteGroup(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if task.RecurrenceGroupID == nil {
		return fmt.Errorf("%w: task does not belong to a recurrence group", ErrInvalidInput)
	}

	return s.repo.DeleteGroup(ctx, *task.RecurrenceGroupID)
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	return s.repo.List(ctx)
}

// generateDates calculates all scheduled_at dates for a recurring task.
func generateDates(input CreateRecurringInput) ([]time.Time, error) {
	if input.RecurrenceType == taskdomain.RecurrenceSpecificDates {
		if len(input.Settings.Dates) == 0 {
			return nil, fmt.Errorf("%w: specific_dates requires at least one date", ErrInvalidInput)
		}
		if len(input.Settings.Dates) > maxOccurrences {
			return nil, fmt.Errorf("%w: too many specific dates (max %d)", ErrInvalidInput, maxOccurrences)
		}
		return input.Settings.Dates, nil
	}

	// For all other types, determine the end condition.
	limit := maxOccurrences
	if input.Settings.Occurrences != nil {
		limit = *input.Settings.Occurrences
	}

	var endDate time.Time
	if input.Settings.EndDate != nil {
		endDate = *input.Settings.EndDate
	} else {
		// No end_date and no occurrences: guard is limit only.
		endDate = input.ScheduledAt.AddDate(10, 0, 0)
	}

	switch input.RecurrenceType {
	case taskdomain.RecurrenceDaily:
		return generateDaily(input.ScheduledAt, endDate, limit, input.Settings.Interval)
	case taskdomain.RecurrenceMonthly:
		return generateMonthly(input.ScheduledAt, endDate, limit, input.Settings.DayOfMonth)
	case taskdomain.RecurrenceEvenDays:
		return generateByParity(input.ScheduledAt, endDate, limit, true)
	case taskdomain.RecurrenceOddDays:
		return generateByParity(input.ScheduledAt, endDate, limit, false)
	default:
		return nil, fmt.Errorf("%w: unknown recurrence type", ErrInvalidInput)
	}
}

func generateDaily(start, end time.Time, limit int, intervalPtr *int) ([]time.Time, error) {
	interval := 1
	if intervalPtr != nil {
		interval = *intervalPtr
	}
	if interval < 1 {
		return nil, fmt.Errorf("%w: daily interval must be at least 1", ErrInvalidInput)
	}

	var dates []time.Time
	cur := start
	for !cur.After(end) && len(dates) < limit {
		dates = append(dates, cur)
		cur = cur.AddDate(0, 0, interval)
	}
	return dates, nil
}

func generateMonthly(start, end time.Time, limit int, dayPtr *int) ([]time.Time, error) {
	if dayPtr == nil {
		return nil, fmt.Errorf("%w: monthly recurrence requires day_of_month", ErrInvalidInput)
	}
	day := *dayPtr
	if day < 1 || day > 30 {
		return nil, fmt.Errorf("%w: day_of_month must be between 1 and 30", ErrInvalidInput)
	}

	var dates []time.Time
	// Start from the month of the start date.
	y, m, _ := start.Date()
	loc := start.Location()
	h, min, sec := start.Clock()

	for len(dates) < limit {
		// Build candidate date; skip months where the day doesn't exist (e.g. Feb 30).
		candidate := time.Date(y, m, day, h, min, sec, 0, loc)
		// time.Date normalises overflow, so check the day didn't wrap.
		if candidate.Day() == day && !candidate.Before(start) && !candidate.After(end) {
			dates = append(dates, candidate)
		}
		if candidate.After(end) {
			break
		}
		m++
		if m > 12 {
			m = 1
			y++
		}
	}
	return dates, nil
}

func generateByParity(start, end time.Time, limit int, wantEven bool) ([]time.Time, error) {
	var dates []time.Time
	cur := start
	for !cur.After(end) && len(dates) < limit {
		dayIsEven := cur.Day()%2 == 0
		if dayIsEven == wantEven {
			dates = append(dates, cur)
		}
		cur = cur.AddDate(0, 0, 1)
	}
	return dates, nil
}

func validateCreateInput(input CreateInput) (CreateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return CreateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if input.Status == "" {
		input.Status = taskdomain.StatusNew
	}

	if !input.Status.Valid() {
		return CreateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	return input, nil
}

func validateUpdateInput(input UpdateInput) (UpdateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return UpdateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if !input.Status.Valid() {
		return UpdateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	return input, nil
}

func validateCreateRecurringInput(input CreateRecurringInput) error {
	if input.Title == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if !input.Status.Valid() {
		return fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	if !input.RecurrenceType.Valid() {
		return fmt.Errorf("%w: invalid recurrence_type", ErrInvalidInput)
	}

	if input.RecurrenceType != taskdomain.RecurrenceSpecificDates {
		if input.Settings.EndDate == nil && input.Settings.Occurrences == nil {
			return fmt.Errorf("%w: end_date or occurrences is required for recurrence type %s", ErrInvalidInput, input.RecurrenceType)
		}
		if input.Settings.Occurrences != nil && (*input.Settings.Occurrences < 1 || *input.Settings.Occurrences > maxOccurrences) {
			return fmt.Errorf("%w: occurrences must be between 1 and %d", ErrInvalidInput, maxOccurrences)
		}
	}

	return nil
}

func newUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
