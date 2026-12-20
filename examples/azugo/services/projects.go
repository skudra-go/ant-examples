package services

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/playground/models"
)

type ProjectService struct {
	db *models.DB
}

func NewProjectService(db *models.DB) *ProjectService {
	return &ProjectService{db: db}
}

// NewProject is what a client may set on a new project.
type NewProject struct {
	Name string `json:"name"`
}

// CreateProject inserts a project owned by ownerID. An owner that doesn't exist
// is ErrNotFound, from the foreign key.
func (s *ProjectService) CreateProject(
	ctx context.Context,
	ownerID uuid.UUID,
	in NewProject,
) (*models.Project, error) {
	project := &models.Project{
		OwnerID: ownerID,
		Name:    in.Name,
	}

	err := s.db.Projects.Insert(ctx, project)
	if ant.IsForeignKeyViolation(err) {
		return nil, fmt.Errorf("owner %s: %w", ownerID, ErrNotFound)
	}

	if err != nil {
		return nil, err
	}

	return project, nil
}

// GetProject returns a project with its open tasks.
func (s *ProjectService) GetProject(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	project, err := s.db.Projects.
		Include(&models.Projects.OpenTasks).
		Find(ctx, id)

	return project, notFound(err, "project")
}

// LogDone records work already done. The task is appended to the project's
// DoneTasks, and the relation's Eq scope saves it with status done.
//
// To append, it loads every done task of the project, which grows with the
// project. An Insert of a Task with Status done writes the same row in one
// statement; the scope earns its keep when a handler edits the loaded list.
func (s *ProjectService) LogDone(
	ctx context.Context,
	projectID uuid.UUID,
	title string,
) (*models.Task, error) {
	session := ant.Session(s.db)

	project, err := session.Projects.
		Include(&models.Projects.DoneTasks).
		Find(ctx, projectID)
	if err != nil {
		return nil, notFound(err, "project")
	}

	project.DoneTasks = append(project.DoneTasks, models.Task{Title: title})

	if err := session.SaveChanges(ctx); err != nil {
		return nil, err
	}

	task := project.DoneTasks[len(project.DoneTasks)-1]

	return &task, nil
}

// AddEveryone puts every user on the project, in one INSERT ... SELECT, and
// skips the users already on it. It returns how many it added.
//
// InsertFrom writes only the columns the projection maps, and no Go runs per row.
// So the key is made by PostgreSQL, and the timestamps are mapped too: leave out a
// key that Base generates in Go, and ant refuses the insert and says so. Role
// comes from its column default.
func (s *ProjectService) AddEveryone(ctx context.Context, projectID uuid.UUID) (int64, error) {
	now := ant.SQL[time.Time]("now()")

	everyone := ant.Project[models.Membership](
		s.db.Users.Query(),
		ant.IntoExpr(&models.Memberships.ID, ant.SQL[uuid.UUID]("gen_random_uuid()")),
		ant.Into(&models.Memberships.UserID, &models.Users.ID),
		ant.IntoExpr(&models.Memberships.ProjectID, ant.SQL[uuid.UUID]("?::uuid", projectID)),
		ant.IntoExpr(&models.Memberships.CreatedAt, now),
		ant.IntoExpr(&models.Memberships.UpdatedAt, now),
	)

	pair := ant.OnConflict(&models.Memberships.ProjectID).And(ant.F(&models.Memberships.UserID))

	n, err := s.db.Memberships.InsertFrom(ctx, everyone, ant.WithConflict(pair.DoNothing()))
	if ant.IsForeignKeyViolation(err) {
		return 0, fmt.Errorf("project %s: %w", projectID, ErrNotFound)
	}

	return n, err
}

// ClearDone deletes the project's done tasks in one statement, and returns how
// many it deleted. Run on a session, it makes that session's next Find of a
// task it tracked read the row again, so a deleted task is ErrNotFound rather
// than the copy in memory.
func (s *ProjectService) ClearDone(ctx context.Context, projectID uuid.UUID) (int64, error) {
	return s.db.Tasks.
		Where(
			ant.Eq(&models.Tasks.ProjectID, projectID),
			ant.Eq(&models.Tasks.Status, models.TaskDone),
		).
		Delete(ctx)
}
