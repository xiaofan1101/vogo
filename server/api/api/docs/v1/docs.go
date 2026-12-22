package v1

// DocumentCategoryItem 是文档目录里的一个分类：DocumentCount 是直接挂在这个分类下（不含子分类）已发布的文档数，
// HasChildren 表示它下面有启用的子分类（门户点开时再按 pid 取下一层）。
type DocumentCategoryItem struct {
	Id            int64  `json:"id,string"`
	Pid           int64  `json:"pid,string"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Sort          int    `json:"sort"`
	DocumentCount int    `json:"documentCount"`
	HasChildren   bool   `json:"hasChildren"`
}

// DocumentSummaryItem 是分类文档列表里的一篇文档：只有列表显示用的标题和摘要，正文和 SEO 字段由文档详情返回。
type DocumentSummaryItem struct {
	Id         int64  `json:"id,string"`
	CategoryId int64  `json:"categoryId,string"`
	Title      string `json:"title"`
	Slug       string `json:"slug"`
	Summary    string `json:"summary"`
}

type DocumentItem struct {
	Id             int64  `json:"id,string"`
	CategoryId     int64  `json:"categoryId,string"`
	CategoryName   string `json:"categoryName"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	Content        string `json:"content,omitempty"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle,omitempty"`
	SeoKeywords    string `json:"seoKeywords,omitempty"`
	SeoDescription string `json:"seoDescription,omitempty"`
	PublishedAt    string `json:"publishedAt"`
}
