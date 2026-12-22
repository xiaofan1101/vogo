package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// OptionsReq 页面下拉框和标签使用的字典选项，登录即可读取。
type OptionsReq struct {
	g.Meta `path:"/options" method:"get" tags:"字典数据管理" summary:"获取字典选项"`
	// Types 为逗号分隔的字典类型编码，一次最多 20 个。
	Types string `json:"types" v:"required|max-length:1300#dict.type_required|dict.types_count_invalid"`
}

// OptionsRes 按字典类型分组的选项；没有可用选项的类型返回空列表。
type OptionsRes struct {
	Items map[string][]DictOption `json:"items"`
}
