package system

import "github.com/gogf/gf/v2/frame/g"

type ReferenceOptionsReq struct {
	IncludePath bool `json:"includePath" dc:"仅按 ID 回显树形父记录时返回可见完整路径"`
	g.Meta      `path:"/options" method:"get" tags:"引用选项" summary:"查询当前用户可见的父记录" transaction:"service"`
	Table       string   `json:"table" v:"required|max-length:63#devtool.table_name_required|recycle.query_invalid" dc:"生成器允许引用的租户业务表"`
	Keyword     string   `json:"keyword" v:"max-length:64#recycle.query_invalid" dc:"在可见识别字段中搜索，最多返回 50 条"`
	Ids         []string `json:"ids" v:"max-length:100|foreach|length:1,19#common.batch_limit||recycle.record_id_invalid" dc:"按 ID 回显，最多 100 个十进制正整数"`
	AfterId     string   `json:"afterId" v:"max-length:19#recycle.record_id_invalid" dc:"加载同一父级的下一批选项，传入上批末项 ID"`
	Pid         string   `json:"pid" v:"max-length:19#recycle.record_id_invalid" dc:"树形父表的直接父节点 ID，0 代表根层"`
}

type ReferenceOption struct {
	Path   []ReferencePathNode `json:"path,omitempty"`
	Id     string              `json:"id"`
	Fields map[string]string   `json:"fields" dc:"当前用户可见的识别字段，按列名返回"`
}

type ReferenceOptionsRes struct {
	Items []ReferenceOption `json:"items"`
}

type ReferencePathNode struct {
	Id     string            `json:"id"`
	Fields map[string]string `json:"fields"`
}
