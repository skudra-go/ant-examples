package models

import (
	"github.com/google/uuid"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/validate"
)

// Project is owned by a user and holds tasks.
type Project struct {
	Base

	OwnerID uuid.UUID `json:"ownerId"`
	Name    string    `json:"name"`

	Owner *User  `json:"owner,omitempty"`
	Tasks []Task `json:"tasks,omitempty"`

	// OpenTasks and DoneTasks are Tasks scoped by status. A task appended to
	// one is saved with that status, since the scope is an Eq: appending to
	// DoneTasks logs work already done. A loaded task whose status changes no
	// longer belongs, and the next load leaves it out.
	OpenTasks []Task `json:"openTasks,omitempty"`
	DoneTasks []Task `json:"doneTasks,omitempty"`

	Memberships []Membership `json:"-"`
}

var Projects = ant.Fields[Project]()

func (Project) Configure(b *ant.ModelBuilder[Project]) {
	b.Validate(&Projects.Name, validate.Required[string]())

	b.HasMany(&Projects.OpenTasks).
		ForeignKey(&Tasks.ProjectID).
		Where(ant.Eq(&Tasks.Status, TaskOpen))

	b.HasMany(&Projects.DoneTasks).
		ForeignKey(&Tasks.ProjectID).
		Where(ant.Eq(&Tasks.Status, TaskDone))
}
