package model

type CSVImportResult struct {
	Imported int
	Failed   int
	Errors   []string
}

type UserCSVExportInput struct {
	ActorUserId         int64
	ActorSessionVersion int64
	Username            string
	RealName            string
	DeptId              int64
	Status              int
	EffectiveStatus     string
}

type MemberCSVExportInput struct {
	ActorUserId         int64
	ActorSessionVersion int64
	Keyword             string
	Status              int
	LevelId             int64
	GroupId             int64
}
