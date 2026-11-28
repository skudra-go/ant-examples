package models

import "github.com/skudra-go/ant"

type DB struct {
	ant.Context
	Users       ant.Table[User]
	Projects    ant.Table[Project]
	Tasks       ant.Table[Task]
	Memberships ant.Table[Membership]
}
