package model

type CmsDocumentTreeOutput struct {
	Categories []CmsCategoryItem `json:"categories"`
	Documents  []CmsArticleItem  `json:"documents"`
}

type CmsDocumentPublicInput struct {
	TenantId string
	Host     string
}

type CmsDocumentSearchInput struct {
	TenantId string
	Host     string
	Keyword  string
	Page     int
	PageSize int
}

type CmsDocumentDetailInput struct {
	TenantId string
	Host     string
	Slug     string
}
