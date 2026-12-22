package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PreviewReq struct {
	g.Meta    `path:"/templates/preview" method:"post" tags:"通知中心" summary:"预览文本变量替换，不发送通知"`
	Title     string            `json:"title" v:"required|max-length:128#notification.title_required|notification.title_too_long"`
	Content   string            `json:"content" v:"required|max-length:20000#notification.content_required|notification.content_max"`
	Variables map[string]string `json:"variables" v:"max-length:30#notification.template_variables_too_many"`
}

type PreviewRes struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}
