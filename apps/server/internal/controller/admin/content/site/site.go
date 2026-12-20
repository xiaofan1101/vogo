package site

import (
	sitev1 "vogo/api/admin/content/site/v1"
	"vogo/internal/model"
)

func mapCmsSiteOutput(output *model.CmsSiteOutput) *sitev1.GetRes {
	sections := make([]sitev1.Section, 0, len(output.Sections))
	for _, item := range output.Sections {
		sections = append(sections, sitev1.Section{
			Code: item.Code, Title: item.Title, Subtitle: item.Subtitle, Content: item.Content, Image: item.Image,
			LinkUrl: item.LinkUrl, Extra: item.Extra, Status: item.Status, Configured: item.Configured, Visible: item.Visible,
		})
	}
	return &sitev1.GetRes{
		Template: output.Template, Sections: sections,
		Seo: sitev1.Seo{SeoTitle: output.Seo.SeoTitle, SeoKeywords: output.Seo.SeoKeywords, SeoDescription: output.Seo.SeoDescription},
	}
}
