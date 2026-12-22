package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PreviewReq struct {
	g.Meta     `path:"/preview" method:"post" tags:"通知中心-短信" summary:"预览短信模板"`
	TemplateId int64             `json:"templateId" v:"required#sms.template_required"`
	Variables  map[string]string `json:"variables" v:"max-length:20#sms.variables_too_many"`
}

// PreviewRes 是预览结果：Variables 是正文里要填写的变量，按首次出现的顺序；没有填的在 Content 里显示成 [变量名]。
type PreviewRes struct {
	Content   string   `json:"content"`
	Variables []string `json:"variables"`
}
