package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/playground/models"
)

type TaskService struct {
	db *models.DB
}

func NewTaskService(db *models.DB) *TaskService {
	return &TaskService{db: db}
}

// NewTask is what a client may set on a new task.
type NewTask struct {
	Title string     `json:"title"`
	DueAt *time.Time `json:"dueAt"`
}

// CreateTask inserts a task into a project. Status is left empty, so the column
// default makes it open, and its rule doesn't run on the empty value.
func (s *TaskService) CreateTask(
	ctx context.Context,
	projectID uuid.UUID,
	in NewTask,
) (*models.Task, error) {
	task := &models.Task{
		ProjectID: projectID,
		Title:     in.Title,
		DueAt:     in.DueAt,
	}

	err := s.db.Tasks.Insert(ctx, task)
	if ant.IsForeignKeyViolation(err) {
		return nil, fmt.Errorf("project %s: %w", projectID, ErrNotFound)
	}

	if err != nil {
		return nil, err
	}

	return task, nil
}

// Agenda pages a project's tasks by due date, soonest first, and the tasks with
// no due date after them. Pass "" for the first page, then the page's Next.
//
// DueAt can be NULL, so the order says where the NULLs go. Without NullsLast,
// After returns ant.ErrCursor, since each database puts NULLs in its own place.
// A tampered cursor is ant.ErrCursor too.
func (s *TaskService) Agenda(
	ctx context.Context,
	projectID uuid.UUID,
	cursor string,
	size int,
) (*ant.CursorPage[models.Task], error) {
	return s.db.Tasks.
		Where(ant.Eq(&models.Tasks.ProjectID, projectID)).
		Order(ant.Col(&models.Tasks.DueAt).Asc().NullsLast()).
		After(ctx, cursor, size)
}

// TaskChange is what a client may change on a task, with the version it last
// read. A nil field is left as it is.
type TaskChange struct {
	Title   *string            `json:"title"`
	Status  *models.TaskStatus `json:"status"`
	Version int64              `json:"version"`
}

// UpdateTask applies a change made to the version the client read. If the task
// has moved on since, the save matches no row, and nothing is overwritten: that
// is ErrConflict, and the client reads the task again.
func (s *TaskService) UpdateTask(
	ctx context.Context,
	id uuid.UUID,
	change TaskChange,
) (*models.Task, error) {
	session := ant.Session(s.db)

	task, err := session.Tasks.Find(ctx, id)
	if err != nil {
		return nil, notFound(err, "task")
	}

	task.Version = change.Version

	if change.Title != nil {
		task.Title = *change.Title
	}

	if change.Status != nil {
		task.Status = *change.Status
	}

	err = session.SaveChanges(ctx)
	if errors.Is(err, ant.ErrConcurrency) {
		return nil, fmt.Errorf(
			"task %s changed since version %d: %w",
			id,
			change.Version,
			ErrConflict,
		)
	}

	if err != nil {
		return nil, err
	}

	return task, nil
}
