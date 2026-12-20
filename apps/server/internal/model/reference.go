package model

type ReferenceOptionsInput struct {
	Table   string
	Keyword string
	Ids     []string
	Pid     string
}

type ReferenceOption struct {
	Id     string
	Fields map[string]string
}
