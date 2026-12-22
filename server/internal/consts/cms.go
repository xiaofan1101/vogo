package consts

// CmsArticleType 和 CmsDocumentType 是 cms_article 表里文章和文档的类型。两者同表，文章接口只处理文章，文档接口只处理文档，
// 各自的权限码、字段权限和回收站才能各管一类。
const (
	CmsArticleType  = "article"
	CmsDocumentType = "doc"
)
