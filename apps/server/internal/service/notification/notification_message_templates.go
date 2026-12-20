package notification

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

// 通知标题和正文的长度上限（按字符计），保存模板、预览和渲染结果共用。
const (
	notificationTitleMaxRunes   = 128
	notificationContentMaxRunes = 20000
	notificationValueMaxRunes   = 2000
)

var notificationVariablePattern = regexp.MustCompile(`\$\{([A-Za-z][A-Za-z0-9_]{0,63})\}`)
var notificationTemplateCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,79}$`)

func notificationTemplateVariables(title, content string) ([]string, error) {
	text := title + "\n" + content
	seen := map[string]bool{}
	for _, match := range notificationVariablePattern.FindAllStringSubmatch(text, -1) {
		seen[match[1]] = true
	}
	if len(seen) > 30 || strings.Contains(notificationVariablePattern.ReplaceAllString(text, ""), "${") {
		return nil, inputerror.Invalid("notification.template_variables_invalid")
	}
	result := make([]string, 0, len(seen))
	for name := range seen {
		result = append(result, name)
	}
	sort.Strings(result)
	return result, nil
}

func renderNotificationTemplate(title, content string, values map[string]string) (string, string, error) {
	// 预览直接接收调用方的标题和正文，与保存模板同样的原文上限先挡住超长输入。
	if utf8.RuneCountInString(title) > notificationTitleMaxRunes || utf8.RuneCountInString(content) > notificationContentMaxRunes {
		return "", "", inputerror.Invalid("notification.content_too_long")
	}
	variables, err := notificationTemplateVariables(title, content)
	if err != nil {
		return "", "", err
	}
	if len(values) != len(variables) {
		return "", "", inputerror.Invalid("notification.template_values_incomplete")
	}
	for _, name := range variables {
		value, ok := values[name]
		if !ok || strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > notificationValueMaxRunes {
			return "", "", inputerror.Invalid("notification.template_value_invalid", i18n.Params{"name": name})
		}
	}
	// 先按“字面量长度 + 每个变量出现次数 × 值长度”估算渲染结果，超过上限直接拒绝，不分配超大字符串。
	if renderedNotificationRunes(title, values) > notificationTitleMaxRunes || renderedNotificationRunes(content, values) > notificationContentMaxRunes {
		return "", "", inputerror.Invalid("notification.rendered_too_long")
	}
	// One pass only: values are plain text and cannot introduce executable templates.
	render := func(s string) string {
		return notificationVariablePattern.ReplaceAllStringFunc(s, func(match string) string { return values[match[2:len(match)-1]] })
	}
	return render(title), render(content), nil
}

// renderedNotificationRunes 返回一次替换后的字符数，不实际拼接字符串。
func renderedNotificationRunes(text string, values map[string]string) int {
	total := utf8.RuneCountInString(text)
	for _, match := range notificationVariablePattern.FindAllStringSubmatchIndex(text, -1) {
		total -= utf8.RuneCountInString(text[match[0]:match[1]])
		total += utf8.RuneCountInString(values[text[match[2]:match[3]]])
	}
	return total
}

func requireMessageTemplateRead(ctx context.Context) error {
	ok, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"notification:template:list", "notification:send"})
	if err != nil {
		return err
	}
	if !ok {
		return requireNotificationPermission(ctx, "notification:template:list")
	}
	return nil
}

func (s *NotificationCenterService) MessageTemplates(ctx context.Context, keyword string, status, page, pageSize int) ([]model.NotificationMessageTemplate, int, error) {
	if err := requireMessageTemplateRead(ctx); err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	items := []model.NotificationMessageTemplate{}
	total := 0
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		q := dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Where(do.NotificationMessageTemplate{TenantId: bizctx.TenantIDOrDefault(ctx)})
		if keyword != "" {
			q = q.Where("(name ILIKE ? OR code ILIKE ? OR title ILIKE ?)", pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
		}
		if status > 0 {
			q = q.Where("status", status)
		}
		var err error
		total, err = q.Clone().Count()
		if err != nil {
			return err
		}
		var rows []entity.NotificationMessageTemplate
		if err = q.Fields("id,code,name,title,content,channels,status,remark,updated_at").Order(listfilter.Order(ctx, "templates", "", "updated_at DESC, id DESC")).Page(page, pageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			variables, err := notificationTemplateVariables(row.Title, row.Content)
			if err != nil {
				return err
			}
			items = append(items, model.NotificationMessageTemplate{Id: row.Id, Code: row.Code, Name: row.Name, Title: row.Title, Content: row.Content, Channels: gconv.Strings(row.Channels.Array()), Status: row.Status, Remark: row.Remark, UpdatedAt: viewtime.Format(row.UpdatedAt), Variables: variables})
		}
		return nil
	})
	return items, total, err
}

func (s *NotificationCenterService) CreateMessageTemplate(ctx context.Context, in model.NotificationMessageTemplateCreateInput) error {
	if err := requireNotificationPermission(ctx, "notification:template:manage"); err != nil {
		return err
	}
	if !notificationTemplateCodePattern.MatchString(in.Code) || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Content) == "" || utf8.RuneCountInString(in.Name) > 100 || utf8.RuneCountInString(in.Title) > notificationTitleMaxRunes || utf8.RuneCountInString(in.Content) > notificationContentMaxRunes || utf8.RuneCountInString(in.Remark) > 500 || (in.Status != 1 && in.Status != 2) {
		return inputerror.Invalid("notification.template_input_invalid")
	}
	channels, err := normalizeNotificationChannels(in.Channels)
	if err != nil {
		return err
	}
	if _, err = notificationTemplateVariables(in.Title, in.Content); err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := lockNotificationTenantTx(ctx, tx, tenant); err != nil {
			return err
		}

		count, err := dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Where(do.NotificationMessageTemplate{TenantId: tenant, Code: in.Code}).WhereNot("id", int64(0)).Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return inputerror.Invalid("notification.template_code_exists")
		}
		data := do.NotificationMessageTemplate{TenantId: tenant, Code: in.Code, Name: in.Name, Title: in.Title, Content: in.Content, Channels: gjson.New(channels), Status: in.Status, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

		data.Id = snowflake.GenID()
		data.CreatedBy = bizctx.UserID(ctx)
		_, err = dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Data(data).Insert()

		return err
	})
}

func (s *NotificationCenterService) UpdateMessageTemplate(ctx context.Context, in model.NotificationMessageTemplateUpdateInput) error {
	if in.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	if err := requireNotificationPermission(ctx, "notification:template:manage"); err != nil {
		return err
	}
	if !notificationTemplateCodePattern.MatchString(in.Code) || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Content) == "" || utf8.RuneCountInString(in.Name) > 100 || utf8.RuneCountInString(in.Title) > notificationTitleMaxRunes || utf8.RuneCountInString(in.Content) > notificationContentMaxRunes || utf8.RuneCountInString(in.Remark) > 500 || (in.Status != 1 && in.Status != 2) {
		return inputerror.Invalid("notification.template_input_invalid")
	}
	channels, err := normalizeNotificationChannels(in.Channels)
	if err != nil {
		return err
	}
	if _, err = notificationTemplateVariables(in.Title, in.Content); err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := lockNotificationTenantTx(ctx, tx, tenant); err != nil {
			return err
		}

		count, err := dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Where(do.NotificationMessageTemplate{TenantId: tenant, Id: in.Id}).Count()
		if err != nil {
			return err
		}
		if count == 0 {
			return inputerror.Invalid("notification.template_not_found")
		}

		count, err = dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Where(do.NotificationMessageTemplate{TenantId: tenant, Code: in.Code}).WhereNot("id", in.Id).Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return inputerror.Invalid("notification.template_code_exists")
		}
		data := do.NotificationMessageTemplate{TenantId: tenant, Code: in.Code, Name: in.Name, Title: in.Title, Content: in.Content, Channels: gjson.New(channels), Status: in.Status, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

		_, err = dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Where(do.NotificationMessageTemplate{TenantId: tenant, Id: in.Id}).Data(data).Update()

		return err
	})
}

func (s *NotificationCenterService) PreviewTemplate(ctx context.Context, title, content string, values map[string]string) (string, string, error) {
	if err := requireMessageTemplateRead(ctx); err != nil {
		return "", "", err
	}
	return renderNotificationTemplate(title, content, values)
}

func (s *NotificationCenterService) TemplateStatus(ctx context.Context, ids []int64, status int) error {
	if err := requireNotificationPermission(ctx, "notification:template:manage"); err != nil {
		return err
	}
	if status != 1 && status != 2 {
		return inputerror.Invalid("common.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := lockNotificationTenantTx(ctx, tx, tenant); err != nil {
			return err
		}
		result, err := dao.NotificationMessageTemplate.Ctx(ctx).TX(tx).Where(do.NotificationMessageTemplate{TenantId: tenant}).WhereIn("id", ids).Data(do.NotificationMessageTemplate{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
		return pgmodel.RequireAffected(result, err, len(ids), "notification.template_not_found")
	})
}
