package v1

type Option struct {
	Path   []PathNode        `json:"path,omitempty"`
	Id     string            `json:"id"`
	Fields map[string]string `json:"fields" dc:"当前用户可见的识别字段，按列名返回"`
}

type PathNode struct {
	Id     string            `json:"id"`
	Fields map[string]string `json:"fields"`
}
