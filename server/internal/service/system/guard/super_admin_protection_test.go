package guard

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
)

func TestValidateLastPlatformSuperAdminSurvival(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNE(ValidateLastPlatformSuperAdmin(true, false, 0), nil)
		t.AssertNil(ValidateLastPlatformSuperAdmin(true, false, 1))
		t.AssertNil(ValidateLastPlatformSuperAdmin(true, true, 0))
		t.AssertNil(ValidateLastPlatformSuperAdmin(false, false, 0))
	})
}

func TestPlatformSuperAdminPermanentAccountDefinition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Now()
		past := gtime.New(now.Add(-time.Hour))
		future := gtime.New(now.Add(time.Hour))

		t.Assert(IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, nil), true)
		t.Assert(IsPermanentPlatformSuperAdminAccount(consts.StatusDisabled, nil, nil), false)
		t.Assert(IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, past, nil), false)
		t.Assert(IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, future), false)
		t.AssertNE(
			ValidateLastPlatformSuperAdmin(
				true,
				IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, future),
				0,
			),
			nil,
		)
	})
}

// 停用或过期的角色改成稍后才生效、延长有效期、提前生效，到点后都会重新授出它的权限，要按重新授出检查。
func TestRoleValidityGainsAreTreatedAsGrants(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		past := gtime.New(time.Now().Add(-time.Hour))
		future := gtime.New(time.Now().Add(time.Minute))
		later := gtime.New(time.Now().Add(time.Hour))

		t.Assert(RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusEnabled, nil, nil), true)
		t.Assert(RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusEnabled, future, nil), true)
		t.Assert(RoleGainsEffectiveTime(consts.StatusEnabled, nil, past, consts.StatusEnabled, future, nil), true)
		t.Assert(RoleGainsEffectiveTime(consts.StatusDisabled, future, nil, consts.StatusEnabled, future, nil), true)
		// 提前生效、推后或清空失效时间都会多出生效的时间。
		t.Assert(RoleGainsEffectiveTime(consts.StatusEnabled, future, nil, consts.StatusEnabled, nil, nil), true)
		t.Assert(RoleGainsEffectiveTime(consts.StatusEnabled, nil, future, consts.StatusEnabled, nil, later), true)
		t.Assert(RoleGainsEffectiveTime(consts.StatusEnabled, nil, future, consts.StatusEnabled, nil, nil), true)
		// 只缩短或保持不变不是重新授出。
		t.Assert(RoleGainsEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, future, nil), false)
		t.Assert(RoleGainsEffectiveTime(consts.StatusEnabled, nil, later, consts.StatusEnabled, nil, future), false)
		t.Assert(RoleGainsEffectiveTime(consts.StatusEnabled, past, nil, consts.StatusEnabled, nil, nil), false)
		t.Assert(RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusDisabled, nil, nil), false)
		t.Assert(RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusEnabled, nil, past), false)
	})
}

// 停用、新设或提前失效时间、推迟生效会让角色在将来某时刻失效，按停用检查。
func TestRoleValidityLossesAreTreatedAsDisabling(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		past := gtime.New(time.Now().Add(-time.Hour))
		future := gtime.New(time.Now().Add(time.Minute))
		later := gtime.New(time.Now().Add(time.Hour))

		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusDisabled, nil, nil), true)
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, nil, later), true)
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, nil, later, consts.StatusEnabled, nil, future), true)
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, future, nil, consts.StatusEnabled, later, nil), true)
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, future, nil), true)
		// 延长、提前生效或本来就不会再生效的角色不算失效。
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, nil, future, consts.StatusEnabled, nil, later), false)
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, later, nil, consts.StatusEnabled, future, nil), false)
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, nil, past, consts.StatusEnabled, nil, past), false)
		t.Assert(RoleLosesEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusDisabled, nil, later), false)
		// 生效时间改到过去不影响以后的生效时间。
		t.Assert(RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, past, nil), false)
	})
}
