package app

import (
	"github.com/skudra-go/ant-examples/playground/models"
	"github.com/skudra-go/ant-examples/playground/services"
)

type Services struct {
	Users    *services.UserService
	Projects *services.ProjectService
	Tasks    *services.TaskService
}

func newServices(db *models.DB) *Services {
	return &Services{
		Users:    services.NewUserService(db),
		Projects: services.NewProjectService(db),
		Tasks:    services.NewTaskService(db),
	}
}
