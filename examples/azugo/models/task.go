package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/validate"
)

// TaskStatus is where a task stands.
type TaskStatus string

const (
	TaskOpen TaskStatus = "open"
	TaskDone TaskStatus = "done"
)

// Task belongs to a project.
//
// Status has a database default, so an insert that leaves it empty gets "open"
// from the database, and its rule doesn't run there. An update writes what the
// struct holds, so an empty Status fails the rule on update.
//
// DueAt can be NULL, so a cursor over it must say where the NULLs go (see
// services.Tasks.Agenda). Version makes a save of a stale copy fail with
// ant.ErrConcurrency instead of overwriting a newer change.
type Task struct {
	Base

	ProjectID uuid.UUID  `json:"projectId"`
	Title     string     `json:"title"`
	Status    TaskStatus `json:"status" ant:"default='open'"`
	DueAt     *time.Time `json:"dueAt"`
	Version   int64      `json:"version" ant:"version"`

	Project *Project `json:"-"`
}

var Tasks = ant.Fields[Task]()

func (Task) Configure(b *ant.ModelBuilder[Task]) {
	b.Validate(&Tasks.Title, validate.Required[string]())
	b.Validate(&Tasks.Status, validate.OneOf(TaskOpen, TaskDone))
	b.Index(&Tasks.ProjectID).And(&Tasks.DueAt)
}
