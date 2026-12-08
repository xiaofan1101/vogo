package system

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"time"

	systemaccess "vogo/internal/service/system/access"
)

// 性质测试不连数据库：随机生成角色（字段模式、生效时间、到期时间各不相同，或已生效、长期有效）和操作人上限，
// 对照一个按时刻逐点计算的参照实现，断言时间线检查放行的授予与放宽，在任意时刻都不会让账号的字段宽于操作人；
// 被拒绝的也确实存在超出的时刻。

const (
	timelinePropertySeed   = 20261125
	timelinePropertyRounds = 1000
	// timelineMaxMinutes 角色的生效、到期时间取此刻之后的整分钟数，参照实现在每个整分钟和半分钟取样。
	timelineMaxMinutes = 6
)

// timelineFields 参与随机的字段，覆盖默认可编辑和默认隐藏两类。
var timelineFields = [][2]string{
	{"system:user", "realName"},
	{"system:user", "username"},
	{"system:user", "phone"},
	{"system:user", "email"},
}

var timelineModes = []string{systemaccess.FieldPermissionHidden, systemaccess.FieldPermissionReadonly, systemaccess.FieldPermissionEditable}

// timelineRole 随机角色：modes 只记写了规则的字段，没写的取字段默认模式；from 为 nil 表示此刻已生效，
// until 为 nil 表示长期有效。
type timelineRole struct {
	modes map[string]string
	from  *time.Time
	until *time.Time
}

func (r timelineRole) rules() []string {
	rules := make([]string, 0, len(r.modes))
	for ref, mode := range r.modes {
		rules = append(rules, ref+":"+mode)
	}
	return rules
}

func (r timelineRole) mode(resource, field string) string {
	if mode, ok := r.modes[resource+"."+field]; ok {
		return mode
	}
	return systemaccess.DefaultFieldPermissionMode(resource, field)
}

func randomTimelineRole(rng *rand.Rand, now time.Time) timelineRole {
	role := timelineRole{modes: map[string]string{}}
	for _, item := range timelineFields {
		if rng.Intn(2) == 0 {
			role.modes[item[0]+"."+item[1]] = timelineModes[rng.Intn(len(timelineModes))]
		}
	}
	earliest := 0
	if rng.Intn(4) == 0 {
		earliest = 1 + rng.Intn(timelineMaxMinutes)
		from := now.Add(time.Duration(earliest) * time.Minute)
		role.from = &from
	}
	if rng.Intn(3) > 0 {
		until := now.Add(time.Duration(earliest+rng.Intn(timelineMaxMinutes+1-earliest)) * time.Minute)
		role.until = &until
	}
	return role
}

func randomTimelineRoles(rng *rand.Rand, now time.Time, max int) []timelineRole {
	roles := make([]timelineRole, rng.Intn(max+1))
	for index := range roles {
		roles[index] = randomTimelineRole(rng, now)
	}
	return roles
}

func toTimeline(roles []timelineRole) accountFieldTimeline {
	members := make([]memberRoleFields, len(roles))
	for index, role := range roles {
		members[index] = memberRoleFields{roleId: int64(index + 1), code: fmt.Sprintf("timeline_role_%d", index), fields: role.rules(), startsAt: role.from, validUntil: role.until}
	}
	return accountFieldTimeline{tenantId: "tenant_timeline", roles: members}
}

// timelineSamples 取样时刻：此刻、每个整分钟（角色从生效时刻起生效，到期时刻仍生效）和每个整分钟之后半分钟
// （刚到期的角色已失效）。
func timelineSamples(now time.Time) []time.Time {
	samples := []time.Time{now}
	for minute := 0; minute <= timelineMaxMinutes+1; minute++ {
		at := now.Add(time.Duration(minute) * time.Minute)
		samples = append(samples, at, at.Add(30*time.Second))
	}
	return samples
}

// referenceModes 参照实现：时刻 at 生效的角色（生效时间不晚于 at，到期时间不早于 at）逐字段取最严格的模式。
// 那一时刻没有角色时账号没有权限，ok 为 false。
func referenceModes(roles []timelineRole, at time.Time) (modes map[string]string, ok bool) {
	var live []timelineRole
	for _, role := range roles {
		if (role.from == nil || !role.from.After(at)) && (role.until == nil || !role.until.Before(at)) {
			live = append(live, role)
		}
	}
	if len(live) == 0 {
		return nil, false
	}
	modes = map[string]string{}
	for _, item := range timelineFields {
		mode := systemaccess.FieldPermissionEditable
		for _, role := range live {
			if candidate := role.mode(item[0], item[1]); fieldModeRank[candidate] < fieldModeRank[mode] {
				mode = candidate
			}
		}
		modes[item[0]+"."+item[1]] = mode
	}
	return modes, true
}

// referenceExceeds 参照实现：某个取样时刻账号有字段宽于上限，并且这个字段比改动前（previous 为 nil 时不比较）更宽。
func referenceExceeds(previous, next []timelineRole, ceiling timelineRole, now time.Time, compareWithPrevious bool) (string, bool) {
	for _, at := range timelineSamples(now) {
		nextModes, ok := referenceModes(next, at)
		if !ok {
			continue
		}
		previousModes, hadRoles := referenceModes(previous, at)
		for _, item := range timelineFields {
			ref := item[0] + "." + item[1]
			mode := nextModes[ref]
			if fieldModeRank[mode] <= fieldModeRank[ceiling.mode(item[0], item[1])] {
				continue
			}
			if compareWithPrevious && hadRoles && fieldModeRank[mode] <= fieldModeRank[previousModes[ref]] {
				continue
			}
			return fmt.Sprintf("%s at %s", ref, at.Sub(now)), true
		}
	}
	return "", false
}

func randomTimelineCeiling(rng *rand.Rand, now time.Time) (timelineRole, fieldCeiling) {
	ceiling := randomTimelineRole(rng, now)
	ceiling.from, ceiling.until = nil, nil
	return ceiling, fieldCeiling{modes: mergeMemberRoleFields("tenant_timeline", toTimeline([]timelineRole{ceiling}).roles)}
}

// 授予一组角色后，被判定可授予的账号在任意时刻（含每个角色到期之后）合并的字段都不宽于操作人；被拒绝的确实存在超出的时刻。
func TestGrantedRolesStayWithinTheCeilingAtEveryInstant(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(timelinePropertySeed))
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	accepted := 0
	for round := 0; round < timelinePropertyRounds; round++ {
		ceilingRole, ceiling := randomTimelineCeiling(rng, now)
		roles := append(randomTimelineRoles(rng, now, 2), randomTimelineRoles(rng, now, 3)...)
		roles = append(roles, randomTimelineRole(rng, now))
		excess := ceiling.widerFieldOverTime(toTimeline(roles))
		where, exceeds := referenceExceeds(nil, roles, ceilingRole, now, false)
		if excess.field == "" && exceeds {
			t.Fatalf("round %d: grant accepted but %s is wider than the operator", round, where)
		}
		if excess.field != "" && !exceeds {
			t.Fatalf("round %d: grant rejected on %s although no instant exceeds the operator", round, excess.field)
		}
		if excess.field == "" {
			accepted++
		}
	}
	if accepted == 0 || accepted == timelinePropertyRounds {
		t.Fatalf("random cases must cover both accepted and rejected grants, accepted %d of %d", accepted, timelinePropertyRounds)
	}
}

// 改动账号的角色（撤销、停用、改有效期）后，被放行的改动在任意时刻放宽的字段都不宽于操作人；被拒绝的确实存在这样的时刻。
func TestLoosenedRolesStayWithinTheCeilingAtEveryInstant(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(timelinePropertySeed + 1))
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	accepted := 0
	for round := 0; round < timelinePropertyRounds; round++ {
		ceilingRole, ceiling := randomTimelineCeiling(rng, now)
		previous := randomTimelineRoles(rng, now, 4)
		next := make([]timelineRole, 0, len(previous)+1)
		for _, role := range previous {
			switch rng.Intn(4) {
			case 0: // 撤销或停用
			case 1: // 改有效期
				changed := randomTimelineRole(rng, now)
				next = append(next, timelineRole{modes: role.modes, from: changed.from, until: changed.until})
			default:
				next = append(next, role)
			}
		}
		if rng.Intn(3) == 0 {
			next = append(next, randomTimelineRole(rng, now))
		}
		excess := ceiling.loosenedFieldOverTime(toTimeline(previous), toTimeline(next))
		where, exceeds := referenceExceeds(previous, next, ceilingRole, now, true)
		if excess.field == "" && exceeds {
			t.Fatalf("round %d: change accepted but %s is loosened beyond the operator", round, where)
		}
		if excess.field != "" && !exceeds {
			t.Fatalf("round %d: change rejected on %s although no instant is loosened beyond the operator", round, excess.field)
		}
		if excess.field == "" {
			accepted++
		}
	}
	if accepted == 0 || accepted == timelinePropertyRounds {
		t.Fatalf("random cases must cover both accepted and rejected changes, accepted %d of %d", accepted, timelinePropertyRounds)
	}
}

// revivedTimelineRoles 已停用、已过期的角色以后可能在任意时刻被重新启用或延长：参照实现在每个取样时刻把它们当作那时起长期有效。
func revivedTimelineRoles(dormant []timelineRole, mask int) []timelineRole {
	revived := make([]timelineRole, 0, len(dormant))
	for index, role := range dormant {
		if mask&(1<<index) != 0 {
			revived = append(revived, timelineRole{modes: role.modes})
		}
	}
	return revived
}

// referenceExceedsWithRevival 参照实现：任选一组休眠角色（含一个都不选）重新生效，改动前后都加上它们，逐个取样时刻比较放宽的字段。
func referenceExceedsWithRevival(previous, next, dormant []timelineRole, ceiling timelineRole, now time.Time) (string, bool) {
	for mask := 0; mask < 1<<len(dormant); mask++ {
		revived := revivedTimelineRoles(dormant, mask)
		withRevived := func(roles []timelineRole) []timelineRole { return append(slices.Clone(roles), revived...) }
		if where, exceeds := referenceExceeds(withRevived(previous), withRevived(next), ceiling, now, true); exceeds {
			return fmt.Sprintf("%s with revived roles %b", where, mask), true
		}
	}
	return "", false
}

// 改动后账号剩下的已停用、已过期角色按整个角色计入：放宽检查放行的改动，无论哪些休眠角色在哪个时刻重新生效，放宽的字段都不宽于
// 操作人；被拒绝的确实存在这样的情形。
func TestLoosenedRolesStayWithinTheCeilingWhenDormantRolesRevive(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(timelinePropertySeed + 2))
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	accepted, revivalOnly := 0, 0
	for round := 0; round < timelinePropertyRounds; round++ {
		ceilingRole, ceiling := randomTimelineCeiling(rng, now)
		previous := randomTimelineRoles(rng, now, 3)
		next := make([]timelineRole, 0, len(previous))
		for _, role := range previous {
			if rng.Intn(2) == 0 {
				next = append(next, role)
			}
		}
		// 休眠角色只看字段，不带有效期：掩码 -1 取全部角色。
		dormant := revivedTimelineRoles(randomTimelineRoles(rng, now, 3), -1)
		overTime := ceiling.loosenedFieldOverTime(toTimeline(previous), toTimeline(next))
		revival := ceiling.loosenedFieldOnRevival(toTimeline(previous), toTimeline(next), toTimeline(dormant).roles)
		where, exceeds := referenceExceedsWithRevival(previous, next, dormant, ceilingRole, now)
		rejected := overTime.field != "" || revival.field != ""
		if !rejected && exceeds {
			t.Fatalf("round %d: change accepted but %s is loosened beyond the operator", round, where)
		}
		if rejected && !exceeds {
			t.Fatalf("round %d: change rejected on %s%s although no revival loosens beyond the operator", round, overTime.field, revival.field)
		}
		if !rejected {
			accepted++
		}
		if overTime.field == "" && revival.field != "" {
			revivalOnly++
		}
	}
	if accepted == 0 || accepted == timelinePropertyRounds || revivalOnly == 0 {
		t.Fatalf("random cases must cover accepted changes, rejected changes and changes rejected only on revival, accepted %d, revival only %d of %d",
			accepted, revivalOnly, timelinePropertyRounds)
	}
}
