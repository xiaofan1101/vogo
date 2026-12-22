package listfilter

import (
	"context"
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
)

// Catalog is shared with the frontend so every displayed additional field has a
// corresponding validated backend predicate. Column expressions stay in Go.
//
//go:embed catalog.json
var catalogJSON []byte

type Field struct {
	Key         string   `json:"key"`
	Kind        Kind     `json:"kind"`
	Choices     []string `json:"choices,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}
type Resource struct {
	Sortable []string `json:"sortable,omitempty"`
	IDKind   Kind     `json:"idKind,omitempty"`
	Alias    string   `json:"alias"`
	Audit    bool     `json:"audit"`
	Fields   []Field  `json:"fields"`
}

var Catalog = func() map[string]Resource {
	var result map[string]Resource
	if err := json.Unmarshal(catalogJSON, &result); err != nil {
		panic(err)
	}
	return result
}()

func Prepare(ctx context.Context, tx gdb.TX, tenantID, resource, raw string, canView func(string) bool) (Filter, error) {
	return PrepareWith(ctx, tx, tenantID, resource, raw, canView, nil)
}

// PrepareWith 与 Prepare 相同；customize 在编译前改写个别字段的条件，用于要按操作人数据范围过滤的关联字段
// （如部门负责人姓名：范围外的负责人不显示姓名，也不能按姓名筛出来），这类条件依赖 service 层，不能写在本包里。
func PrepareWith(ctx context.Context, tx gdb.TX, tenantID, resource, raw string, canView func(string) bool, customize func(Schema)) (Filter, error) {
	schema, err := SchemaFor(ctx, tx, tenantID, resource)
	if err != nil {
		return nil, err
	}
	if customize != nil {
		customize(schema)
	}
	if policy, contextResource, ok := fieldpolicy.Current(ctx); ok {
		owner := fieldpolicy.Catalog.FilterOwners[resource]
		if resource == "cmsArticle" && contextResource == "cms:doc" {
			owner = "cms:doc"
		}
		previous := canView
		canView = func(field string) bool { return policy.CanView(owner, field) && (previous == nil || previous(field)) }
		for key, rule := range schema {
			rule.Permissions = append(rule.Permissions, key)
			schema[key] = rule
		}
	}
	return Compile(raw, schema, canView)
}

func columnName(key string) string {
	var result strings.Builder
	for i, c := range key {
		if unicode.IsUpper(c) && i > 0 {
			result.WriteByte('_')
		}
		result.WriteRune(unicode.ToLower(c))
	}
	return result.String()
}

func SchemaFor(ctx context.Context, tx gdb.TX, tenantID, resource string) (Schema, error) {
	config, ok := Catalog[resource]
	if !ok {
		return nil, invalid()
	}
	prefix := config.Alias
	if prefix != "" {
		prefix += "."
	}
	idKind := config.IDKind
	if idKind == "" {
		idKind = ID
	}
	fields := append([]Field{{Key: "id", Kind: idKind}, {Key: "createdAt", Kind: Timestamp}}, config.Fields...)
	if config.Audit {
		fields = append(fields, Field{Key: "createdBy", Kind: ID}, Field{Key: "updatedBy", Kind: ID}, Field{Key: "updatedAt", Kind: Timestamp})
	}
	// 部分列表在请求事务之外准备筛选条件，没有调用方事务时子查询使用上下文里的连接。
	bind := func(model *gdb.Model) *gdb.Model {
		if tx != nil {
			return model.TX(tx)
		}
		return model
	}
	schema := Schema{}
	for _, field := range fields {
		schema[field.Key] = Rule{Column: prefix + columnName(field.Key), Kind: field.Kind, Choices: field.Choices, Permissions: field.Permissions}
	}
	{
		for _, key := range []string{"createdBy", "updatedBy"} {
			if _, exists := schema[key]; !exists {
				continue
			}
			column := prefix + columnName(key)
			schema[key+"Name"] = Rule{Kind: Text, Apply: func(query *gdb.Model, value any) *gdb.Model {
				keyword := value.(string)
				if keyword == "系统" || strings.EqualFold(keyword, "system") {
					return query.Where("(" + column + " = 0 OR " + column + " IS NULL)")
				}
				actors := bind(dao.AdminUser.Ctx(ctx)).Unscoped().Fields("id").Where("tenant_id", tenantID).
					Where("(COALESCE(real_name,'') || ' (' || username || ')') ILIKE ?", pgmodel.LikeContains(keyword))
				return query.WhereIn(column, actors)
			}}
		}
	}
	setColumn := func(key, column string) { rule := schema[key]; rule.Column = column; schema[key] = rule }
	setApply := func(key string, apply func(*gdb.Model, any) *gdb.Model) {
		rule := schema[key]
		rule.Apply = apply
		schema[key] = rule
	}
	// setTranslated 用于存编码的文字列（系统写的原因、提示）：按查看人语言下看到的文字搜索，
	// 用户填写的原文照常匹配；paramsColumn 是同一行的参数列（没有时为空），candidates 是这一列可能存的编码（nil 表示全部）。
	inboxTextKeys := i18n.InboxTextKeys
	setTranslated := func(key, paramsColumn string, candidates func() []string) {
		column := schema[key].Column
		setApply(key, func(query *gdb.Model, value any) *gdb.Model {
			var keys []string
			if candidates != nil {
				keys = candidates()
			} else {
				keys = i18n.Keys(nil)
			}
			condition, args := i18n.SearchCondition(ctx, column, paramsColumn, keys, value.(string))
			if condition == "" {
				return query
			}
			return query.Where(condition, args...)
		})
	}
	switch resource {
	case "user", "role":
		now := time.Now()
		setApply("validityState", func(query *gdb.Model, value any) *gdb.Model {
			from, until := prefix+"valid_from", prefix+"valid_until"
			switch value.(string) {
			case "permanent":
				return query.WhereNull(from).WhereNull(until)
			case "pending":
				return query.WhereGT(from, now)
			case "expired":
				return query.WhereLTE(until, now)
			default:
				return query.Where("("+from+" IS NULL OR "+from+" <= ?)", now).Where("("+until+" IS NULL OR "+until+" > ?)", now)
			}
		})
		if resource == "user" {
			setColumn("deptName", "d.name")
			// 内置部门的名称存内置数据编码，按查看人语言下的文字搜索。
			setTranslated("deptName", "", func() []string { return i18n.SeedKeys("dept") })
			setApply("postId", func(query *gdb.Model, value any) *gdb.Model {
				return query.Where("(',' || COALESCE(u.post_ids,'') || ',') LIKE ?", "%,"+strconv.FormatInt(value.(int64), 10)+",%")
			})
			setApply("deptScopeId", func(query *gdb.Model, value any) *gdb.Model {
				sub := bind(dao.AdminUserDataScope.Ctx(ctx)).As("scope_filter").Fields("scope_filter.user_id").
					InnerJoin("admin_dept scope_dept", "scope_dept.id=scope_filter.dept_id AND scope_dept.tenant_id=scope_filter.tenant_id AND scope_dept.deleted_at IS NULL").
					Where("scope_filter.tenant_id", tenantID).Where("scope_filter.dept_id", value)
				return query.WhereIn("u.id", sub)
			})
			// 恢复备份时被自动改名、还没处理的账号（见 service/system/user 的 restore_rename.go）。
			setApply("restoreRenamed", func(query *gdb.Model, value any) *gdb.Model {
				if value.(bool) {
					return query.WhereNotNull("u.restore_renamed_from")
				}
				return query.WhereNull("u.restore_renamed_from")
			})
			setApply("isPlatformSuperAdmin", func(query *gdb.Model, value any) *gdb.Model {
				sub := bind(dao.AdminUserRole.Ctx(ctx)).As("super_binding").Fields("super_binding.user_id").
					InnerJoin("admin_role super_role", "super_role.id=super_binding.role_id AND super_role.tenant_id=super_binding.tenant_id AND super_role.deleted_at IS NULL").
					Where("super_binding.tenant_id", tenantID).Where("super_role.tenant_id", consts.DefaultTenantId).
					Where("super_role.code", consts.RoleCodePlatformSuperAdmin).Where("super_role.is_builtin", true)
				if value.(bool) {
					return query.WhereIn("u.id", sub)
				}
				return query.WhereNotIn("u.id", sub)
			})
		} else {
			// 内置角色（含新租户的管理员角色）的备注存内置数据编码，按查看人语言下的文字搜索。
			setTranslated("remark", "", func() []string { return i18n.SeedKeys("role") })
			setApply("deptScopeId", func(query *gdb.Model, value any) *gdb.Model {
				return query.WhereIn("r.id", bind(dao.AdminRoleDept.Ctx(ctx)).As("scope_filter").Fields("scope_filter.role_id").
					InnerJoin("admin_dept scope_dept", "scope_dept.id=scope_filter.dept_id AND scope_dept.tenant_id=scope_filter.tenant_id AND scope_dept.deleted_at IS NULL").
					Where("scope_filter.tenant_id", tenantID).Where("scope_filter.dept_id", value))
			})
			setApply("menuId", func(query *gdb.Model, value any) *gdb.Model {
				return query.WhereIn("r.id", bind(dao.AdminRoleMenu.Ctx(ctx)).As("menu_filter").Fields("menu_filter.role_id").
					InnerJoin("admin_menu selected_menu", "selected_menu.id=menu_filter.menu_id AND selected_menu.tenant_id=menu_filter.tenant_id AND selected_menu.deleted_at IS NULL").
					Where("menu_filter.tenant_id", tenantID).Where("menu_filter.menu_id", value))
			})
			setApply("fieldPermission", func(query *gdb.Model, value any) *gdb.Model {
				encoded, _ := json.Marshal([]string{value.(string)})
				return query.Where("r.field_permissions @> ?::jsonb", string(encoded))
			})
		}
	case "memberGroup":
		setApply("menuId", func(query *gdb.Model, value any) *gdb.Model {
			return query.WhereIn("id", bind(dao.TenantMemberGroupMenu.Ctx(ctx)).As("menu_filter").Fields("menu_filter.group_id").
				InnerJoin("tenant_member_menu selected_menu", "selected_menu.id=menu_filter.menu_id AND selected_menu.tenant_id=menu_filter.tenant_id AND selected_menu.deleted_at IS NULL").
				Where("menu_filter.tenant_id", tenantID).Where("menu_filter.menu_id", value))
		})
	case "memberNotice":
		// 系统发出的会员消息（安全提醒）标题和正文存编码，按查看人语言下的文字搜索。
		setTranslated("title", "n.text_params", inboxTextKeys)
		setTranslated("content", "n.text_params", inboxTextKeys)
		setColumn("recipientCount", "(SELECT COUNT(*) FROM tenant_member_notice_recipient filter_recipient WHERE filter_recipient.tenant_id=n.tenant_id AND filter_recipient.notice_id=n.id AND filter_recipient.deleted_at IS NULL)")
		setColumn("readCount", "(SELECT COUNT(*) FROM tenant_member_notice_recipient filter_recipient WHERE filter_recipient.tenant_id=n.tenant_id AND filter_recipient.notice_id=n.id AND filter_recipient.deleted_at IS NULL AND filter_recipient.is_read=true)")
	case "memberCheckin":
		setColumn("username", "m.username")
	case "smsLog":
		setColumn("variables", "variables::text")
		// 失败原因存编码和参数（短信服务商返回的原文放在参数里）。
		setTranslated("error", "text_params", nil)
	case "dept":
		setTranslated("name", "", func() []string { return i18n.SeedKeys("dept") })
	case "cron":
		setTranslated("remark", "", func() []string { return i18n.SeedKeys("cron") })
	case "dictType":
		// 内置字典的备注存翻译编码，按查看人语言下的文字搜索。
		setTranslated("remark", "", func() []string { return i18n.SeedKeys("dict") })
	case "tenantBackup":
		// 失败原因和自动归档的备注存编码；人工备份的备注是用户填写的内容，按原文匹配。
		setTranslated("error", "", nil)
		setTranslated("remark", "", nil)
	case "taskConfiguration":
		setColumn("environmentCode", "e.code")
		setColumn("environmentName", "e.name")
		setColumn("diagnosticIntervalSeconds", "(c.settings #>> '{diagnosticIntervalSeconds}')::bigint")
		setColumn("diagnosticRetentionDays", "(c.settings #>> '{diagnosticRetentionDays}')::bigint")
		setColumn("handlerMaxOutputBytes", "(c.settings #>> '{handlers,maxOutputBytes}')::bigint")
		setColumn("handlerKillGraceSeconds", "(c.settings #>> '{handlers,killGraceSeconds}')::bigint")
		setColumn("httpTimeoutSeconds", "(c.settings #>> '{http,timeoutSeconds}')::bigint")
		setColumn("httpMaxResponseBytes", "(c.settings #>> '{http,maxResponseBytes}')::bigint")
		setColumn("runtimeMaxExecutionSeconds", "(c.settings #>> '{runtime,maxExecutionSeconds}')::bigint")
		setColumn("runtimeMaxPayloadBytes", "(c.settings #>> '{runtime,maxPayloadBytes}')::bigint")
		setColumn("allowedHandlers", "(c.settings #>> '{handlers,enabled}')")
		setColumn("allowedCidrs", "(c.settings #>> '{http,allowedCidrs}')")
	}
	if resource == "notice" || resource == "memberNotice" {
		setApply("targetId", func(query *gdb.Model, value any) *gdb.Model {
			encoded, _ := json.Marshal([]int64{value.(int64)})
			return query.Where(prefix+"target_ids @> ?::jsonb", string(encoded))
		})
	}
	return schema, nil
}
