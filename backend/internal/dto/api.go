package dto

import (
	"rentease/internal/model"
)

type Member struct {
	Name, Role string
	Pending    bool
}
type Log struct{ Actor, Operation, Target, Time string }
type File struct{ ID, Target, Name string }
type Response struct {
	model.Home
	Me      Member
	Members []Member
	Logs    []Log
	Files   []File
	Invite  string
}
type Credentials struct{ Name, Password, Code, Role string }
