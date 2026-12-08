package guard

import (
	"slices"
	"time"

	"vogo/internal/library/i18n"
	systemaccess "vogo/internal/service/system/access"
)

// 账号的字段权限按某一时刻生效的所有角色中最严格的取值合并。有期限的角色到期后退出合并，待生效的角色到点后加入，
// 所以「账号的字段不宽于操作人」必须对从此刻起的每一个时刻成立。授予、管理和放宽检查都基于这里的时间线计算，
// 不再各自拼凑「此刻」「到期后」等特例。已停用、已过期的角色不在时间线里，放宽检查另按整个角色计入（loosenedFieldOnRevival）。

// memberRoleFields 账号的一个角色及其字段规则。startsAt 是待生效角色的生效时间，此刻已生效的为 nil；
// validUntil 是到期时间，长期有效的为 nil。
type memberRoleFields struct {
	roleId     int64
	code       string
	fields     []string
	startsAt   *time.Time
	validUntil *time.Time
}

// accountFieldTimeline 账号从此刻起的有效字段权限，由账号此刻生效和待生效的角色（含身份源授予）决定。
// 某一时刻生效的角色合并为那一时刻的字段权限；那一时刻没有任何角色时账号没有菜单和字段可用，不算有权限。
type accountFieldTimeline struct {
	tenantId string
	roles    []memberRoleFields
}

// fieldInstant 时间线上需要检查的时刻：now 表示此刻；否则 justAfter 为 false 表示时刻 at 本身（待生效的角色从这一刻
// 起生效），为 true 表示紧接 at 之后（角色在到期时刻仍生效，之后不再生效）。角色集合只在这些时刻变化，
// 逐个检查就覆盖了从此刻起的全部时间。
type fieldInstant struct {
	at        time.Time
	now       bool
	justAfter bool
}

// holds 角色在这一时刻是否生效。
func (i fieldInstant) holds(role memberRoleFields) bool {
	switch {
	case i.now:
		return role.startsAt == nil
	case role.startsAt != nil && role.startsAt.After(i.at):
		return false
	case role.validUntil == nil:
		return true
	case i.justAfter:
		return role.validUntil.After(i.at)
	default:
		return !role.validUntil.Before(i.at)
	}
}

func compareFieldInstants(a, b fieldInstant) int {
	if order := a.at.Compare(b.at); order != 0 {
		return order
	}
	switch {
	case a.justAfter == b.justAfter:
		return 0
	case b.justAfter:
		return -1
	default:
		return 1
	}
}

// fieldTimelineInstants 返回各时间线需要检查的时刻：此刻，加上各角色的生效时间和到期时间，去重后按时间先后排列。
func fieldTimelineInstants(timelines ...accountFieldTimeline) []fieldInstant {
	var later []fieldInstant
	for _, timeline := range timelines {
		for _, role := range timeline.roles {
			if role.startsAt != nil {
				later = append(later, fieldInstant{at: *role.startsAt})
			}
			if role.validUntil != nil {
				later = append(later, fieldInstant{at: *role.validUntil, justAfter: true})
			}
		}
	}
	slices.SortFunc(later, compareFieldInstants)
	later = slices.CompactFunc(later, func(a, b fieldInstant) bool { return compareFieldInstants(a, b) == 0 })
	return append([]fieldInstant{{now: true}}, later...)
}

// fieldsAt 返回这一时刻生效的角色合并后的字段权限；这一时刻没有任何角色时 ok 为 false。
func (t accountFieldTimeline) fieldsAt(instant fieldInstant) (fields systemaccess.FieldPermissionSet, ok bool) {
	held := make([]memberRoleFields, 0, len(t.roles))
	for _, role := range t.roles {
		if instant.holds(role) {
			held = append(held, role)
		}
	}
	if len(held) == 0 {
		return nil, false
	}
	return mergeMemberRoleFields(t.tenantId, held), true
}

// fieldExcess 时间线上第一个超出操作人上限的字段，以及发生的时刻。
type fieldExcess struct {
	field string
	at    fieldInstant
}

// fieldExcessMessages 按超出发生的时刻选择提示编码：此刻、有期限的角色到期后、待生效的角色生效后。字段编码作为参数 {field} 代入。
type fieldExcessMessages struct {
	now, afterExpiry, afterStart string
}

// asError 没有超出时返回 nil。
func (e fieldExcess) asError(messages fieldExcessMessages) error {
	switch {
	case e.field == "":
		return nil
	case e.at.now:
		return systemaccess.FieldPermissionInputError(messages.now, i18n.Params{"field": e.field})
	case e.at.justAfter:
		return systemaccess.FieldPermissionInputError(messages.afterExpiry, i18n.Params{"field": e.field})
	default:
		return systemaccess.FieldPermissionInputError(messages.afterStart, i18n.Params{"field": e.field})
	}
}

// scanFieldTimeline 按时间先后检查各时刻，返回第一个超出的字段。
func scanFieldTimeline(instants []fieldInstant, check func(fieldInstant) string) fieldExcess {
	for _, instant := range instants {
		if field := check(instant); field != "" {
			return fieldExcess{field: field, at: instant}
		}
	}
	return fieldExcess{}
}

// widerFieldOverTime 账号在任一时刻宽于上限的第一个字段：授予角色后、或管理一个账号前，每个时刻都不能宽于操作人。
func (c fieldCeiling) widerFieldOverTime(timeline accountFieldTimeline) fieldExcess {
	if c.unrestricted {
		return fieldExcess{}
	}
	return scanFieldTimeline(fieldTimelineInstants(timeline), func(instant fieldInstant) string {
		fields, ok := timeline.fieldsAt(instant)
		if !ok {
			return ""
		}
		return c.widerField(fields)
	})
}

// loosenedFieldOverTime 在 previous、next 两条时间线的每个时刻比较，next 比 previous 放宽、且宽于上限的第一个字段；
// 本来就比上限宽、保持原样的字段不算放宽。next 在某时刻没有角色时不再有任何权限，不算放宽；previous 在某时刻没有角色
// 而 next 有时，next 在这一时刻的字段全是新授出的，逐个与上限比较。
func (c fieldCeiling) loosenedFieldOverTime(previous, next accountFieldTimeline) fieldExcess {
	if c.unrestricted {
		return fieldExcess{}
	}
	return scanFieldTimeline(fieldTimelineInstants(previous, next), func(instant fieldInstant) string {
		nextFields, ok := next.fieldsAt(instant)
		if !ok {
			return ""
		}
		previousFields, ok := previous.fieldsAt(instant)
		if !ok {
			return c.widerField(nextFields)
		}
		return c.loosenedField(previousFields, nextFields)
	})
}

// loosenedFieldOnRevival dormant 是改动后账号剩下的已停用、已过期角色：别人以后可能重新启用或延长它们，按整个角色计入，
// 不看有效期。字段按最严格的角色合并，next 在某时刻还有生效的角色时，重新生效的角色只会让结果更严，放宽由
// loosenedFieldOverTime 判断；next 在这一时刻没有角色、previous 有时，重新生效的一个休眠角色单独决定账号的字段，
// 比 previous 放宽、且宽于上限的第一个字段算作这次改动放宽（同时重新生效多个只会更严）。previous 在这一时刻也没有角色时，
// 重新生效的角色改动前后授出的一样，不算放宽。
func (c fieldCeiling) loosenedFieldOnRevival(previous, next accountFieldTimeline, dormant []memberRoleFields) fieldExcess {
	if c.unrestricted || len(dormant) == 0 {
		return fieldExcess{}
	}
	return scanFieldTimeline(fieldTimelineInstants(previous, next), func(instant fieldInstant) string {
		if _, ok := next.fieldsAt(instant); ok {
			return ""
		}
		previousFields, ok := previous.fieldsAt(instant)
		if !ok {
			return ""
		}
		for _, role := range dormant {
			if field := c.loosenedField(previousFields, mergeMemberRoleFields(next.tenantId, []memberRoleFields{role})); field != "" {
				return field
			}
		}
		return ""
	})
}
