package model

type CSVImportResult struct {
	Imported int
	Failed   int
	Errors   []string
}

type UserCSVExportInput struct {
	ExpectedTotal       *int
	Filters             string
	Phone               string
	Email               string
	RoleId              int64
	LockedState         string
	CreatedFrom         string
	CreatedTo           string
	ActorUserId         int64
	ActorSessionVersion int64
	Username            string
	RealName            string
	DeptId              int64
	Status              int
}

type MemberCSVExportInput struct {
	ExpectedTotal       *int
	Filters             string
	ActorUserId         int64
	ActorSessionVersion int64
	Keyword             string
	Status              int
	LevelId             int64
	GroupId             int64
}
