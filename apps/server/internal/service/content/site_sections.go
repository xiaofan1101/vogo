package content

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"vogo/internal/consts"
	"vogo/internal/inputerror"
	"vogo/internal/model"
)

// SiteSectionCodes 是官网首页板块的固定 code，顺序即门户呈现顺序。
var SiteSectionCodes = []string{"announcement", "hero", "features", "showcase", "pricing", "cases", "cta", "footer"}

// SiteIcons 是官网板块可选图标，门户维护同一集合。
var SiteIcons = []string{
	"layers", "users", "file-text", "sliders", "cpu", "activity", "shield", "bell",
	"git-branch", "globe", "database", "lock", "zap", "cloud", "bar-chart", "message-square",
}

const (
	siteTitleMax       = 80
	siteSubtitleMax    = 200
	siteContentMax     = 1000
	siteTextMax        = 60
	siteActionTextMax  = 20
	siteURLMax         = 512
	siteBadgeMax       = 30
	siteKickerMax      = 20
	siteDescriptionMax = 300
	siteCellMax        = 40
	siteICPMax         = 40
)

type siteExtraNormalizer func(r *siteReader, extra map[string]interface{}) map[string]interface{}

var siteExtraNormalizers = map[string]siteExtraNormalizer{
	"announcement": func(*siteReader, map[string]interface{}) map[string]interface{} { return map[string]interface{}{} },
	"hero":         normalizeHeroExtra,
	"features":     normalizeFeaturesExtra,
	"showcase":     normalizeShowcaseExtra,
	"pricing":      normalizePricingExtra,
	"cases":        normalizeCasesExtra,
	"cta":          normalizeCtaExtra,
	"footer":       normalizeFooterExtra,
}

// NormalizeSiteSection 校验并清洗官网板块，返回新对象；未知 extra 字段被丢弃。
func NormalizeSiteSection(in *model.CmsSiteSectionInput) (*model.CmsSiteSectionInput, error) {
	if in == nil {
		return nil, inputerror.Invalid("官网板块不能为空")
	}
	code := strings.TrimSpace(in.Code)
	normalizeExtra, ok := siteExtraNormalizers[code]
	if !ok {
		return nil, inputerror.Invalid("官网板块类型无效")
	}
	if in.Status != consts.StatusEnabled && in.Status != consts.StatusDisabled {
		return nil, inputerror.Invalid("官网板块状态无效")
	}
	r := &siteReader{}
	out := &model.CmsSiteSectionInput{
		Code:     code,
		Status:   in.Status,
		Title:    r.text(in.Title, siteTitleMax, "标题"),
		Subtitle: r.text(in.Subtitle, siteSubtitleMax, "副标题"),
		Content:  r.text(in.Content, siteContentMax, "正文"),
		Image:    r.image(in.Image, "图片"),
		LinkUrl:  r.link(in.LinkUrl, "链接"),
	}
	out.Extra = normalizeExtra(r, in.Extra)
	if r.err != nil {
		return nil, r.err
	}
	return out, nil
}

// SiteSectionVisible 判断板块是否应在官网展示，后台状态与门户首页共用此规则。
func SiteSectionVisible(code string, status int, title string, extra map[string]interface{}) bool {
	if status != consts.StatusEnabled {
		return false
	}
	switch code {
	case "announcement", "cta":
		return strings.TrimSpace(title) != ""
	case "hero", "footer":
		return true
	case "features", "showcase", "cases":
		return siteListLen(extra["items"]) > 0
	case "pricing":
		return siteListLen(extra["plans"]) > 0 && siteListLen(extra["rows"]) > 0
	}
	return false
}

// filterPortalSiteBlocks 只保留应展示的已知板块，并按 SiteSectionCodes 排序；不修改入参。
func filterPortalSiteBlocks(items []model.CmsBlockItem) []model.CmsBlockItem {
	byCode := make(map[string]model.CmsBlockItem, len(items))
	for _, item := range items {
		if SiteSectionVisible(item.Code, item.Status, item.Title, item.Extra) {
			byCode[item.Code] = item
		}
	}
	result := make([]model.CmsBlockItem, 0, len(byCode))
	for _, code := range SiteSectionCodes {
		if item, ok := byCode[code]; ok {
			result = append(result, item)
		}
	}
	return result
}

func normalizeHeroExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	return siteCompact(map[string]interface{}{
		"badge":           r.text(extra["badge"], siteBadgeMax, "角标"),
		"primaryAction":   r.action(extra["primaryAction"], "主按钮"),
		"secondaryAction": r.action(extra["secondaryAction"], "次按钮"),
		"highlights":      r.texts(extra["highlights"], 3, siteTextMax, "亮点"),
	})
}

func normalizeFeaturesExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	items := []interface{}{}
	for _, item := range r.objects(extra["items"], 12, "功能项") {
		icon := r.text(item["icon"], siteTextMax, "图标")
		if r.err == nil && !slices.Contains(SiteIcons, icon) {
			r.fail("功能项图标无效")
		}
		items = append(items, siteCompact(map[string]interface{}{
			"icon":        icon,
			"title":       r.required(item["title"], siteTitleMax, "功能项标题"),
			"description": r.text(item["description"], 120, "功能项说明"),
			"points":      r.texts(item["points"], 6, siteTextMax, "功能要点"),
		}))
	}
	return map[string]interface{}{"items": items}
}

func normalizeShowcaseExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	items := []interface{}{}
	for _, item := range r.objects(extra["items"], 6, "亮点项") {
		points := []interface{}{}
		for _, point := range r.objects(item["points"], 4, "亮点要点") {
			points = append(points, map[string]interface{}{
				"title": r.required(point["title"], siteTextMax, "亮点要点标题"),
				"text":  r.text(point["text"], 120, "亮点要点说明"),
			})
		}
		items = append(items, siteCompact(map[string]interface{}{
			"kicker":      r.text(item["kicker"], siteKickerMax, "亮点标签"),
			"title":       r.required(item["title"], siteTitleMax, "亮点标题"),
			"description": r.text(item["description"], siteDescriptionMax, "亮点说明"),
			"image":       r.image(item["image"], "亮点图片"),
			"points":      points,
			"link":        r.action(item["link"], "亮点链接"),
		}))
	}
	return map[string]interface{}{"items": items}
}

func normalizePricingExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	plans := []interface{}{}
	for _, plan := range r.objects(extra["plans"], 4, "版本") {
		highlighted, ok := plan["highlighted"].(bool)
		if plan["highlighted"] != nil && !ok {
			r.fail("版本推荐标记格式无效")
		}
		plans = append(plans, map[string]interface{}{
			"name":        r.required(plan["name"], siteActionTextMax, "版本名称"),
			"note":        r.text(plan["note"], siteTextMax, "版本说明"),
			"highlighted": highlighted,
		})
	}
	rows := []interface{}{}
	for _, row := range r.objects(extra["rows"], 20, "对比行") {
		values := r.texts(row["values"], len(plans), siteCellMax, "对比值")
		if r.err == nil && len(values) != len(plans) {
			r.fail("对比行的取值数量必须与版本数量一致")
		}
		rows = append(rows, map[string]interface{}{
			"label":  r.required(row["label"], siteTextMax, "对比项"),
			"values": values,
		})
	}
	return map[string]interface{}{"plans": plans, "rows": rows}
}

func normalizeCasesExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	items := []interface{}{}
	for _, item := range r.objects(extra["items"], 12, "案例") {
		items = append(items, siteCompact(map[string]interface{}{
			"name":    r.required(item["name"], siteTextMax, "案例名称"),
			"logo":    r.image(item["logo"], "案例标志"),
			"summary": r.text(item["summary"], siteSubtitleMax, "案例简介"),
		}))
	}
	return map[string]interface{}{"items": items}
}

func normalizeCtaExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	return siteCompact(map[string]interface{}{
		"primaryAction":   r.action(extra["primaryAction"], "主按钮"),
		"secondaryAction": r.action(extra["secondaryAction"], "次按钮"),
	})
}

func normalizeFooterExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	columns := []interface{}{}
	for _, column := range r.objects(extra["columns"], 4, "页脚栏目") {
		links := []interface{}{}
		for _, link := range r.objects(column["links"], 8, "页脚链接") {
			if action := r.action(link, "页脚链接"); action != nil {
				links = append(links, action)
			}
		}
		columns = append(columns, map[string]interface{}{
			"title": r.required(column["title"], siteActionTextMax, "页脚栏目标题"),
			"links": links,
		})
	}
	return siteCompact(map[string]interface{}{
		"columns": columns,
		"icp":     r.text(extra["icp"], siteICPMax, "备案号"),
	})
}

// siteReader 逐字段读取并校验 extra，记录第一个错误。
type siteReader struct {
	err error
}

func (r *siteReader) fail(message string) {
	if r.err == nil {
		r.err = inputerror.Invalid(message)
	}
}

func (r *siteReader) text(value interface{}, max int, field string) string {
	if value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		r.fail(field + "格式无效")
		return ""
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > max {
		r.fail(fmt.Sprintf("%s不能超过 %d 个字符", field, max))
	}
	return text
}

func (r *siteReader) required(value interface{}, max int, field string) string {
	text := r.text(value, max, field)
	if text == "" {
		r.fail(field + "不能为空")
	}
	return text
}

func (r *siteReader) texts(value interface{}, maxItems, maxLen int, field string) []interface{} {
	result := []interface{}{}
	for _, item := range r.list(value, maxItems, field) {
		if text := r.text(item, maxLen, field); text != "" {
			result = append(result, text)
		}
	}
	return result
}

func (r *siteReader) list(value interface{}, maxItems int, field string) []interface{} {
	if value == nil {
		return nil
	}
	items, ok := value.([]interface{})
	if !ok {
		r.fail(field + "格式无效")
		return nil
	}
	if len(items) > maxItems {
		r.fail(fmt.Sprintf("%s不能超过 %d 个", field, maxItems))
		return nil
	}
	return items
}

func (r *siteReader) objects(value interface{}, maxItems int, field string) []map[string]interface{} {
	result := []map[string]interface{}{}
	for _, item := range r.list(value, maxItems, field) {
		object, ok := item.(map[string]interface{})
		if !ok {
			r.fail(field + "格式无效")
			return result
		}
		result = append(result, object)
	}
	return result
}

// action 读取 {text,url}；两者都为空时视为未设置。
func (r *siteReader) action(value interface{}, field string) map[string]interface{} {
	if value == nil {
		return nil
	}
	object, ok := value.(map[string]interface{})
	if !ok {
		r.fail(field + "格式无效")
		return nil
	}
	text := r.text(object["text"], siteActionTextMax, field+"文字")
	link := r.link(object["url"], field+"地址")
	if text == "" && link == "" {
		return nil
	}
	if text == "" || link == "" {
		r.fail(field + "需要同时填写文字和地址")
	}
	return map[string]interface{}{"text": text, "url": link}
}

func (r *siteReader) link(value interface{}, field string) string {
	link := r.text(value, siteURLMax, field)
	if link != "" && !isSiteRelativePath(link) && !isSiteAbsoluteURL(link, "http", "https") {
		r.fail(field + "只能是 http(s) 地址或以 / 开头的站内路径")
	}
	return link
}

func (r *siteReader) image(value interface{}, field string) string {
	image := r.text(value, siteURLMax, field)
	if image != "" && !isSiteRelativePath(image) && !isSiteAbsoluteURL(image, "https") {
		r.fail(field + "只能是 https 地址或以 / 开头的站内路径")
	}
	return image
}

func isSiteRelativePath(value string) bool {
	return strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && !strings.ContainsAny(value, "\\") && !siteHasSpaceOrControl(value)
}

func isSiteAbsoluteURL(value string, schemes ...string) bool {
	if siteHasSpaceOrControl(value) {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && slices.Contains(schemes, parsed.Scheme) && parsed.Host != "" && parsed.User == nil
}

func siteHasSpaceOrControl(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0
}

// siteCompact 去掉空字符串、nil 与空列表，保持存储内容精简。
func siteCompact(values map[string]interface{}) map[string]interface{} {
	result := map[string]interface{}{}
	for key, value := range values {
		switch typed := value.(type) {
		case nil:
			continue
		case string:
			if typed == "" {
				continue
			}
		case map[string]interface{}:
			if typed == nil {
				continue
			}
		case []interface{}:
			if len(typed) == 0 {
				continue
			}
		}
		result[key] = value
	}
	return result
}

func siteListLen(value interface{}) int {
	items, _ := value.([]interface{})
	return len(items)
}
