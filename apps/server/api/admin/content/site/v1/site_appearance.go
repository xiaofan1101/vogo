package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AppearanceReq struct {
	g.Meta   `path:"/site/appearance" method:"post" tags:"官网设置" summary:"保存官网模板；品牌主色在系统参数的品牌设置中维护"`
	Template string `json:"template" v:"required|in:clean,gradient,midnight#content.site_template_required|content.site_template_invalid"`
}

type AppearanceRes struct{}
