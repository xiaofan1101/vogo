package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SectionReq struct {
	g.Meta   `path:"/site/section" method:"post" tags:"官网设置" summary:"保存官网板块"`
	Code     string                 `json:"code" v:"required|max-length:120#content.site_section_code_required|content.site_section_code_too_long"`
	Title    string                 `json:"title" v:"max-length:160#content.section_title_too_long"`
	Subtitle string                 `json:"subtitle" v:"max-length:255#content.section_subtitle_too_long"`
	Content  string                 `json:"content" v:"max-length:1000#content.section_content_too_long"`
	Image    string                 `json:"image" v:"max-length:512#content.section_image_too_long"`
	LinkUrl  string                 `json:"linkUrl" v:"max-length:512#content.section_link_too_long"`
	Extra    map[string]interface{} `json:"extra" v:"max-length:20#content.section_extra_too_many"`
	Status   int                    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type SectionRes struct{}
