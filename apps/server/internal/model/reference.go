package model

type ReferenceOptionsInput struct {
	IncludePath bool
	Table       string
	Keyword     string
	Ids         []string
	AfterId     string
	Pid         string
}

type ReferenceOption struct {
	Path   []ReferencePathNode
	Id     string
	Fields map[string]string
}

type ReferencePathNode struct {
	Id     string
	Fields map[string]string
}
