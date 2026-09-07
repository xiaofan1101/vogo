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
	"vogo/internal/fieldpolicy"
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
	IDKind Kind    `json:"idKind,omitempty"`
	Alias  string  `json:"alias"`
	Audit  bool    `json:"audit"`
	Fields []Field `json:"fields"`
}

var Catalog = func() map[string]Resource {
	var result map[string]Resource
	if err := json.Unmarshal(catalogJSON, &result); err != nil {
		panic(err)
	}
	return result
}()

func Prepare(ctx context.Context, tx gdb.TX, tenantID, resource, raw string, canView func(string) bool) (Filter, error) {
	schema, err := SchemaFor(ctx, tx, tenantID, resource)
	if err != nil {
		return nil, err
	}
	if policy, contextResource, ok := fieldpolicy.Current(ctx); ok {
		owner := fieldpolicy.Catalog.FilterOwners[resource]
		if resource == "cmsArticle" && contextResource == "cms:doc" {
			owner = "cms:doc"
		}
		if resource == "cmsCategory" && contextResource == "cms:doc-category" {
			owner = "cms:doc-category"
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
				actors := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Fields("id").Where("tenant_id", tenantID).
					Where("(COALESCE(real_name,'') || ' (' || username || ')') ILIKE ?", "%"+escapeLike(keyword)+"%")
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
			setApply("postId", func(query *gdb.Model, value any) *gdb.Model {
				return query.Where("(',' || COALESCE(u.post_ids,'') || ',') LIKE ?", "%,"+strconv.FormatInt(value.(int64), 10)+",%")
			})
			setApply("deptScopeId", func(query *gdb.Model, value any) *gdb.Model {
				sub := dao.AdminUserDataScope.Ctx(ctx).TX(tx).As("scope_filter").Fields("scope_filter.user_id").
					InnerJoin("admin_dept scope_dept", "scope_dept.id=scope_filter.dept_id AND scope_dept.tenant_id=scope_filter.tenant_id AND scope_dept.deleted_at IS NULL").
					Where("scope_filter.tenant_id", tenantID).Where("scope_filter.dept_id", value)
				return query.WhereIn("u.id", sub)
			})
			setApply("isPlatformSuperAdmin", func(query *gdb.Model, value any) *gdb.Model {
				sub := dao.AdminUserRole.Ctx(ctx).TX(tx).As("super_binding").Fields("super_binding.user_id").
					InnerJoin("admin_role super_role", "super_role.id=super_binding.role_id AND super_role.tenant_id=super_binding.tenant_id AND super_role.deleted_at IS NULL").
					Where("super_binding.tenant_id", tenantID).Where("super_role.tenant_id", consts.DefaultTenantId).
					Where("super_role.code", consts.RoleCodePlatformSuperAdmin).Where("super_role.is_builtin", true)
				if value.(bool) {
					return query.WhereIn("u.id", sub)
				}
				return query.WhereNotIn("u.id", sub)
			})
		} else {
			setApply("deptScopeId", func(query *gdb.Model, value any) *gdb.Model {
				return query.WhereIn("r.id", dao.AdminRoleDept.Ctx(ctx).TX(tx).As("scope_filter").Fields("scope_filter.role_id").
					InnerJoin("admin_dept scope_dept", "scope_dept.id=scope_filter.dept_id AND scope_dept.tenant_id=scope_filter.tenant_id AND scope_dept.deleted_at IS NULL").
					Where("scope_filter.tenant_id", tenantID).Where("scope_filter.dept_id", value))
			})
			setApply("menuId", func(query *gdb.Model, value any) *gdb.Model {
				return query.WhereIn("r.id", dao.AdminRoleMenu.Ctx(ctx).TX(tx).As("menu_filter").Fields("menu_filter.role_id").
					InnerJoin("admin_menu selected_menu", "selected_menu.id=menu_filter.menu_id AND selected_menu.tenant_id=menu_filter.tenant_id AND selected_menu.deleted_at IS NULL").
					Where("menu_filter.tenant_id", tenantID).Where("menu_filter.menu_id", value))
			})
			setApply("fieldPermission", func(query *gdb.Model, value any) *gdb.Model {
				encoded, _ := json.Marshal([]string{value.(string)})
				return query.Where("r.field_permissions @> ?::jsonb", string(encoded))
			})
		}
	case "cmsArticle":
		setColumn("categoryName", "c.name")
	case "cmsBlock":
		setColumn("extra", "b.extra::text")
	case "memberGroup":
		setApply("menuId", func(query *gdb.Model, value any) *gdb.Model {
			return query.WhereIn("id", dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).As("menu_filter").Fields("menu_filter.group_id").
				InnerJoin("tenant_member_menu selected_menu", "selected_menu.id=menu_filter.menu_id AND selected_menu.tenant_id=menu_filter.tenant_id AND selected_menu.deleted_at IS NULL").
				Where("menu_filter.tenant_id", tenantID).Where("menu_filter.menu_id", value))
		})
	case "memberNotice":
		setColumn("recipientCount", "(SELECT COUNT(*) FROM tenant_member_notice_recipient filter_recipient WHERE filter_recipient.tenant_id=n.tenant_id AND filter_recipient.notice_id=n.id AND filter_recipient.deleted_at IS NULL)")
		setColumn("readCount", "(SELECT COUNT(*) FROM tenant_member_notice_recipient filter_recipient WHERE filter_recipient.tenant_id=n.tenant_id AND filter_recipient.notice_id=n.id AND filter_recipient.deleted_at IS NULL AND filter_recipient.is_read=true)")
	case "memberCheckin":
		setColumn("username", "m.username")
	case "smsLog":
		setColumn("variables", "variables::text")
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
		setColumn("runtimeMaxArguments", "(c.settings #>> '{runtime,maxArguments}')::bigint")
		setColumn("runtimeMaxEnvironmentVariables", "(c.settings #>> '{runtime,maxEnvironmentVariables}')::bigint")
		setColumn("allowedHandlers", "(c.settings #>> '{handlers,enabled}')")
		setColumn("allowedCommands", "(c.settings #>> '{handlers,allowedCommands}')")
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

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(value)
}
