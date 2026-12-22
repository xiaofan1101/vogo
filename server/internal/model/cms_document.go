package model

// CmsDocumentTreeInput 按页取门户文档目录的一层：Pid 为 0 时是顶层。
type CmsDocumentTreeInput struct {
	TenantId string
	Host     string
	Pid      int64
	Page     int
	PageSize int
}

// CmsDocumentTreeOutput 是门户文档目录的一层分类（一页），不含文档；Total 最多数到 pgmodel.ListTotalCap。
type CmsDocumentTreeOutput struct {
	Items       []CmsDocumentCategoryItem
	Total       int
	TotalCapped bool
}

// CmsDocumentCategoryItem 是门户文档目录里的一个分类：DocumentCount 只数直接挂在这个分类下的已发布文档，不含子分类；
// HasChildren 表示它下面有启用的文档子分类。
type CmsDocumentCategoryItem struct {
	Id            int64  `json:"id"`
	Pid           int64  `json:"pid"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Sort          int    `json:"sort"`
	DocumentCount int    `json:"document_count"`
	HasChildren   bool   `json:"has_children"`
}

// CmsDocumentDetailOutput 是门户文档详情；CategoryPath 是从顶层到文档所在分类的分类链，链上有停用的分类时为空。
type CmsDocumentDetailOutput struct {
	Item         CmsArticleItem
	CategoryPath []CmsDocumentCategoryItem
}

// CmsDocumentListInput 按页取门户文档目录里一个分类下的文档。
type CmsDocumentListInput struct {
	TenantId   string
	Host       string
	CategoryId int64
	Page       int
	PageSize   int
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
