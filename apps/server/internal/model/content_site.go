package model

// CmsSiteSectionInput 是官网首页单个板块的写入内容，结构化字段放在 Extra。
type CmsSiteSectionInput struct {
	Code     string
	Title    string
	Subtitle string
	Content  string
	Image    string
	LinkUrl  string
	Extra    map[string]interface{}
	Status   int
}
