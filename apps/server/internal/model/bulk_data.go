package model

type CSVImportResult struct {
	Imported int
	Failed   int
	Errors   []string
}

type UserCSVExportInput struct {
	Username        string
	RealName        string
	DeptId          int64
	Status          int
	EffectiveStatus string
}

type MemberCSVExportInput struct {
	Keyword string
	Status  int
	LevelId int64
}
