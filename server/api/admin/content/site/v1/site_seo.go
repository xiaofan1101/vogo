package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SeoReq struct {
	g.Meta         `path:"/site/seo" method:"post" tags:"官网设置" summary:"保存首页 SEO"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200#content.seo_title_too_long"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255#content.seo_keywords_too_long"`
	SeoDescription string `json:"seoDescription" v:"max-length:500#content.seo_description_too_long"`
}

type SeoRes struct{}
