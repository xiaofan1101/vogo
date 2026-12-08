package content

import (
	"strings"
	"testing"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
)

type siteObject = map[string]interface{}
type siteList = []interface{}

func validSiteSection(code string) *model.CmsSiteSectionInput {
	in := &model.CmsSiteSectionInput{Code: code, Title: "标题", Status: 1, Extra: siteObject{}}
	switch code {
	case "announcement":
		in.LinkUrl = "/news"
	case "features":
		in.Extra = siteObject{"items": siteList{siteObject{"icon": "layers", "title": "多租户", "points": siteList{"隔离"}}}}
	case "showcase":
		in.Extra = siteObject{"items": siteList{siteObject{
			"title": "配置中心", "description": "多环境发布", "image": "/site-assets/a.png",
			"points": siteList{siteObject{"title": "版本化", "text": "可回滚"}},
			"link":   siteObject{"text": "了解", "url": "/docs"},
		}}}
	case "pricing":
		in.Extra = siteObject{
			"plans": siteList{siteObject{"name": "标准版", "highlighted": true}},
			"rows":  siteList{siteObject{"label": "会员", "values": siteList{"yes"}}},
		}
	case "cases":
		in.Extra = siteObject{"items": siteList{siteObject{"name": "Acme", "logo": "https://a.com/l.png", "summary": "案例"}}}
	case "cta":
		in.Extra = siteObject{"primaryAction": siteObject{"text": "开始", "url": "/member"}}
	case "footer":
		in.Content = "简介"
		in.Extra = siteObject{"columns": siteList{siteObject{"title": "产品", "links": siteList{siteObject{"text": "文档", "url": "/docs"}}}}, "icp": "京ICP备1号"}
	}
	return in
}

// 备案号在系统参数的页脚信息中维护，官网页脚板块不再保存。
func TestFooterSectionDoesNotKeepICP(t *testing.T) {
	section, err := NormalizeSiteSection(validSiteSection("footer"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := section.Extra["icp"]; ok {
		t.Fatalf("the footer section must not keep an ICP number, got %+v", section.Extra)
	}
}

func TestNormalizeSiteSectionAcceptsEveryCode(t *testing.T) {
	for _, code := range SiteSectionCodes {
		if _, err := NormalizeSiteSection(validSiteSection(code)); err != nil {
			t.Fatalf("%s rejected: %v", code, err)
		}
	}
}

func TestNormalizeSiteSectionRejectsUnsafeLinks(t *testing.T) {
	for _, link := range []string{"javascript:alert(1)", "//evil.com", "data:text/html,x", "ftp://a"} {
		in := validSiteSection("announcement")
		in.LinkUrl = link
		if _, err := NormalizeSiteSection(in); err == nil {
			t.Fatalf("link %q accepted", link)
		}
		cta := validSiteSection("cta")
		cta.Extra = siteObject{"primaryAction": siteObject{"text": "开始", "url": link}}
		if _, err := NormalizeSiteSection(cta); err == nil {
			t.Fatalf("action url %q accepted", link)
		}
	}
	for _, link := range []string{"/member", "https://a.com", "http://a.com/x"} {
		in := validSiteSection("announcement")
		in.LinkUrl = link
		if _, err := NormalizeSiteSection(in); err != nil {
			t.Fatalf("link %q rejected: %v", link, err)
		}
	}
	hero := validSiteSection("hero")
	hero.Image = "http://a.com/x.png"
	if _, err := NormalizeSiteSection(hero); err == nil {
		t.Fatal("insecure image accepted")
	}
	hero.Image = "/site-assets/a.png"
	if _, err := NormalizeSiteSection(hero); err != nil {
		t.Fatalf("site image rejected: %v", err)
	}
}

func TestNormalizeSiteSectionDropsUnknownKeys(t *testing.T) {
	in := validSiteSection("hero")
	in.Extra = siteObject{"badge": " 新版本 ", "script": "x"}
	out, err := NormalizeSiteSection(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out.Extra["script"]; ok {
		t.Fatalf("unknown key kept: %#v", out.Extra)
	}
	if out.Extra["badge"] != "新版本" {
		t.Fatalf("badge = %#v", out.Extra["badge"])
	}
	if _, ok := in.Extra["script"]; !ok || in.Extra["badge"] != " 新版本 " {
		t.Fatalf("input mutated: %#v", in.Extra)
	}
}

func TestNormalizeSiteSectionEnforcesLimits(t *testing.T) {
	tooMany := siteList{}
	for range 13 {
		tooMany = append(tooMany, siteObject{"icon": "layers", "title": "项"})
	}
	features := validSiteSection("features")
	features.Extra = siteObject{"items": tooMany}

	mismatch := validSiteSection("pricing")
	mismatch.Extra = siteObject{
		"plans": siteList{siteObject{"name": "A"}, siteObject{"name": "B"}},
		"rows":  siteList{siteObject{"label": "会员", "values": siteList{"yes"}}},
	}

	icon := validSiteSection("features")
	icon.Extra = siteObject{"items": siteList{siteObject{"icon": "rocket", "title": "项"}}}

	unknown := validSiteSection("hero")
	unknown.Code = "banner"

	status := validSiteSection("hero")
	status.Status = 3

	longTitle := validSiteSection("hero")
	longTitle.Title = strings.Repeat("长", 81)

	for name, in := range map[string]*model.CmsSiteSectionInput{
		"too many features": features, "pricing mismatch": mismatch, "unknown icon": icon,
		"unknown code": unknown, "invalid status": status, "long title": longTitle,
	} {
		if _, err := NormalizeSiteSection(in); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestSiteSectionVisible(t *testing.T) {
	cases := []struct {
		name    string
		code    string
		status  int
		title   string
		extra   map[string]interface{}
		visible bool
	}{
		{"disabled", "hero", 2, "首页", nil, false},
		{"empty features", "features", 1, "能力", siteObject{"items": siteList{}}, false},
		{"hero without title", "hero", 1, "", nil, true},
		{"cta without title", "cta", 1, "", nil, false},
		{"features with item", "features", 1, "", validSiteSection("features").Extra, true},
		{"pricing without rows", "pricing", 1, "", siteObject{"plans": siteList{siteObject{"name": "A"}}}, false},
		{"unknown code", "banner", 1, "x", nil, false},
	}
	for _, item := range cases {
		if got := SiteSectionVisible(item.code, item.status, item.title, item.extra); got != item.visible {
			t.Fatalf("%s: visible = %v, want %v", item.name, got, item.visible)
		}
	}
}

// 板块字段报错的字段名也是编码：按语言翻译后代入提示，按钮的「文字」「地址」子字段套一层编码。
func TestNormalizeSiteSectionErrorsTranslateFieldNames(t *testing.T) {
	incomplete := validSiteSection("cta")
	incomplete.Extra = siteObject{"primaryAction": siteObject{"text": "开始"}}
	longText := validSiteSection("cta")
	longText.Extra = siteObject{"primaryAction": siteObject{"text": strings.Repeat("长", 21), "url": "/member"}}
	tooMany := validSiteSection("hero")
	tooMany.Extra = siteObject{"highlights": siteList{"a", "b", "c", "d"}}

	for name, item := range map[string]struct {
		in     *model.CmsSiteSectionInput
		zh, en string
	}{
		"incomplete action": {incomplete, "主按钮需要同时填写文字和地址", "Enter both the text and the URL for the primary button."},
		"long action text":  {longText, "主按钮文字不能超过 20 个字符", "The primary button text cannot exceed 20 characters."},
		"too many items":    {tooMany, "亮点不能超过 3 个", "You can add at most 3 highlights."},
	} {
		_, err := NormalizeSiteSection(item.in)
		message, ok := inputerror.Message(err)
		if !ok {
			t.Fatalf("%s: want a keyed error, got %v", name, err)
		}
		if got := i18n.Text(i18n.ZhCN, message.Key, message.Params); got != item.zh || err.Error() != item.zh {
			t.Fatalf("%s: zh = %q (err %q), want %q", name, got, err.Error(), item.zh)
		}
		if got := i18n.Text(i18n.EnUS, message.Key, message.Params); got != item.en {
			t.Fatalf("%s: en = %q, want %q", name, got, item.en)
		}
	}
}
