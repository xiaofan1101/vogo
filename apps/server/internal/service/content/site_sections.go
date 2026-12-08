package content

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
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
		return nil, inputerror.Invalid("content.site_section_required")
	}
	code := strings.TrimSpace(in.Code)
	normalizeExtra, ok := siteExtraNormalizers[code]
	if !ok {
		return nil, inputerror.Invalid("content.site_section_type_invalid")
	}
	if in.Status != consts.StatusEnabled && in.Status != consts.StatusDisabled {
		return nil, inputerror.Invalid("content.site_section_status_invalid")
	}
	r := &siteReader{}
	out := &model.CmsSiteSectionInput{
		Code:     code,
		Status:   in.Status,
		Title:    r.text(in.Title, siteTitleMax, siteField("content.site_field_title")),
		Subtitle: r.text(in.Subtitle, siteSubtitleMax, siteField("content.site_field_subtitle")),
		Content:  r.text(in.Content, siteContentMax, siteField("content.site_field_content")),
		Image:    r.image(in.Image, siteField("content.site_field_image")),
		LinkUrl:  r.link(in.LinkUrl, siteField("content.site_field_link")),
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

// filterPortalSiteBlocks 只保留应展示的已知板块，并按 SiteSectionCodes 排序。
func filterPortalSiteBlocks(byCode map[string]model.CmsBlockItem) []model.CmsBlockItem {
	result := make([]model.CmsBlockItem, 0, len(byCode))
	for _, code := range SiteSectionCodes {
		if item, ok := byCode[code]; ok && SiteSectionVisible(item.Code, item.Status, item.Title, item.Extra) {
			result = append(result, item)
		}
	}
	return result
}

func normalizeHeroExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	return siteCompact(map[string]interface{}{
		"badge":           r.text(extra["badge"], siteBadgeMax, siteField("content.site_field_badge")),
		"primaryAction":   r.action(extra["primaryAction"], siteField("content.site_field_primary_action")),
		"secondaryAction": r.action(extra["secondaryAction"], siteField("content.site_field_secondary_action")),
		"highlights":      r.texts(extra["highlights"], 3, siteTextMax, siteField("content.site_field_highlights")),
	})
}

func normalizeFeaturesExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	items := []interface{}{}
	for _, item := range r.objects(extra["items"], 12, siteField("content.site_field_feature_items")) {
		icon := r.text(item["icon"], siteTextMax, siteField("content.site_field_feature_icon"))
		if r.err == nil && !slices.Contains(SiteIcons, icon) {
			r.fail("content.site_feature_icon_invalid")
		}
		items = append(items, siteCompact(map[string]interface{}{
			"icon":        icon,
			"title":       r.required(item["title"], siteTitleMax, siteField("content.site_field_feature_title")),
			"description": r.text(item["description"], 120, siteField("content.site_field_feature_description")),
			"points":      r.texts(item["points"], 6, siteTextMax, siteField("content.site_field_feature_points")),
		}))
	}
	return map[string]interface{}{"items": items}
}

func normalizeShowcaseExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	items := []interface{}{}
	for _, item := range r.objects(extra["items"], 6, siteField("content.site_field_showcase_items")) {
		points := []interface{}{}
		for _, point := range r.objects(item["points"], 4, siteField("content.site_field_showcase_points")) {
			points = append(points, map[string]interface{}{
				"title": r.required(point["title"], siteTextMax, siteField("content.site_field_showcase_point_title")),
				"text":  r.text(point["text"], 120, siteField("content.site_field_showcase_point_text")),
			})
		}
		items = append(items, siteCompact(map[string]interface{}{
			"kicker":      r.text(item["kicker"], siteKickerMax, siteField("content.site_field_showcase_kicker")),
			"title":       r.required(item["title"], siteTitleMax, siteField("content.site_field_showcase_title")),
			"description": r.text(item["description"], siteDescriptionMax, siteField("content.site_field_showcase_description")),
			"image":       r.image(item["image"], siteField("content.site_field_showcase_image")),
			"points":      points,
			"link":        r.action(item["link"], siteField("content.site_field_showcase_link")),
		}))
	}
	return map[string]interface{}{"items": items}
}

func normalizePricingExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	plans := []interface{}{}
	for _, plan := range r.objects(extra["plans"], 4, siteField("content.site_field_plans")) {
		highlighted, ok := plan["highlighted"].(bool)
		if plan["highlighted"] != nil && !ok {
			r.fail("content.site_plan_highlight_invalid")
		}
		plans = append(plans, map[string]interface{}{
			"name":        r.required(plan["name"], siteActionTextMax, siteField("content.site_field_plan_name")),
			"note":        r.text(plan["note"], siteTextMax, siteField("content.site_field_plan_note")),
			"highlighted": highlighted,
		})
	}
	rows := []interface{}{}
	for _, row := range r.objects(extra["rows"], 20, siteField("content.site_field_rows")) {
		values := r.texts(row["values"], len(plans), siteCellMax, siteField("content.site_field_row_values"))
		if r.err == nil && len(values) != len(plans) {
			r.fail("content.site_row_values_mismatch")
		}
		rows = append(rows, map[string]interface{}{
			"label":  r.required(row["label"], siteTextMax, siteField("content.site_field_row_label")),
			"values": values,
		})
	}
	return map[string]interface{}{"plans": plans, "rows": rows}
}

func normalizeCasesExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	items := []interface{}{}
	for _, item := range r.objects(extra["items"], 12, siteField("content.site_field_cases")) {
		items = append(items, siteCompact(map[string]interface{}{
			"name":    r.required(item["name"], siteTextMax, siteField("content.site_field_case_name")),
			"logo":    r.image(item["logo"], siteField("content.site_field_case_logo")),
			"summary": r.text(item["summary"], siteSubtitleMax, siteField("content.site_field_case_summary")),
		}))
	}
	return map[string]interface{}{"items": items}
}

func normalizeCtaExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	return siteCompact(map[string]interface{}{
		"primaryAction":   r.action(extra["primaryAction"], siteField("content.site_field_primary_action")),
		"secondaryAction": r.action(extra["secondaryAction"], siteField("content.site_field_secondary_action")),
	})
}

func normalizeFooterExtra(r *siteReader, extra map[string]interface{}) map[string]interface{} {
	columns := []interface{}{}
	for _, column := range r.objects(extra["columns"], 4, siteField("content.site_field_footer_columns")) {
		links := []interface{}{}
		for _, link := range r.objects(column["links"], 8, siteField("content.site_field_footer_links")) {
			if action := r.action(link, siteField("content.site_field_footer_links")); action != nil {
				links = append(links, action)
			}
		}
		columns = append(columns, map[string]interface{}{
			"title": r.required(column["title"], siteActionTextMax, siteField("content.site_field_footer_column_title")),
			"links": links,
		})
	}
	return siteCompact(map[string]interface{}{
		"columns": columns,
	})
}

// siteReader 逐字段读取并校验 extra，记录第一个错误。
type siteReader struct {
	err error
}

// siteField 是官网板块字段名的编码，作为校验提示里的 {field} 参数，按请求语言翻译。
func siteField(key string) i18n.Message {
	return i18n.M(key)
}

func (r *siteReader) fail(key string, params ...i18n.Params) {
	if r.err == nil {
		r.err = inputerror.Invalid(key, params...)
	}
}

// failField 记录与某个字段有关的报错；params 是 {field} 以外的参数。
func (r *siteReader) failField(key string, field i18n.Message, params ...i18n.Params) {
	r.fail(key, append([]i18n.Params{{"field": field}}, params...)...)
}

func (r *siteReader) text(value interface{}, max int, field i18n.Message) string {
	if value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		r.failField("content.site_field_format_invalid", field)
		return ""
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > max {
		r.failField("content.site_field_too_long", field, i18n.Params{"max": max})
	}
	return text
}

func (r *siteReader) required(value interface{}, max int, field i18n.Message) string {
	text := r.text(value, max, field)
	if text == "" {
		r.failField("content.site_field_required", field)
	}
	return text
}

func (r *siteReader) texts(value interface{}, maxItems, maxLen int, field i18n.Message) []interface{} {
	result := []interface{}{}
	for _, item := range r.list(value, maxItems, field) {
		if text := r.text(item, maxLen, field); text != "" {
			result = append(result, text)
		}
	}
	return result
}

func (r *siteReader) list(value interface{}, maxItems int, field i18n.Message) []interface{} {
	if value == nil {
		return nil
	}
	items, ok := value.([]interface{})
	if !ok {
		r.failField("content.site_field_format_invalid", field)
		return nil
	}
	if len(items) > maxItems {
		r.failField("content.site_field_too_many", field, i18n.Params{"max": maxItems})
		return nil
	}
	return items
}

func (r *siteReader) objects(value interface{}, maxItems int, field i18n.Message) []map[string]interface{} {
	result := []map[string]interface{}{}
	for _, item := range r.list(value, maxItems, field) {
		object, ok := item.(map[string]interface{})
		if !ok {
			r.failField("content.site_field_format_invalid", field)
			return result
		}
		result = append(result, object)
	}
	return result
}

// action 读取 {text,url}；两者都为空时视为未设置。
func (r *siteReader) action(value interface{}, field i18n.Message) map[string]interface{} {
	if value == nil {
		return nil
	}
	object, ok := value.(map[string]interface{})
	if !ok {
		r.failField("content.site_field_format_invalid", field)
		return nil
	}
	text := r.text(object["text"], siteActionTextMax, i18n.M("content.site_action_text", i18n.Params{"field": field}))
	link := r.link(object["url"], i18n.M("content.site_action_url", i18n.Params{"field": field}))
	if text == "" && link == "" {
		return nil
	}
	if text == "" || link == "" {
		r.failField("content.site_action_incomplete", field)
	}
	return map[string]interface{}{"text": text, "url": link}
}

func (r *siteReader) link(value interface{}, field i18n.Message) string {
	link := r.text(value, siteURLMax, field)
	if link != "" && !isSiteRelativePath(link) && !isSiteAbsoluteURL(link, "http", "https") {
		r.failField("content.site_link_invalid", field)
	}
	return link
}

func (r *siteReader) image(value interface{}, field i18n.Message) string {
	image := r.text(value, siteURLMax, field)
	if image != "" && !isSiteRelativePath(image) && !isSiteAbsoluteURL(image, "https") {
		r.failField("content.site_image_invalid", field)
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
