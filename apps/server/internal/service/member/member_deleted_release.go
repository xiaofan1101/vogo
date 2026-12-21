package member

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

// memberDeletedReleaseDays 是会员删除后的冷静期天数（2026-12-21 定）。删除满这么多天，每日任务释放会员的账号名、
// 联系电话、登录手机号和第三方账号（写上 released_at），同一个手机号、账号名可以重新注册。冷静期内本人注销的会员
// 用原来的登录方式登录即恢复；释放后本人登录不能再恢复，只能由商家在回收站恢复，而且原值没被别人用上才能恢复。
// 报错和会员中心的注销说明按参数显示天数；改天数时同步改写着「30 天」的定时任务说明（cron.seed.member_deleted_release_remark）、
// 系统配置说明（config.items.member.deletedRetentionYears.remark）、shared.sql 的注释和设计文档。
const memberDeletedReleaseDays = 30

// memberDeletedReleaseBatch 是一个事务里释放的会员数；一个租户的会员分批释放，每批一个短事务。
const memberDeletedReleaseBatch = 500

// ReleaseDeletedMembersCron 是每日任务「释放删除满 30 天的会员」：逐个租户（跳过维护中的，维护结束后下一次照常）分批
// 给删除满 30 天、还没释放的会员和他们在用的登录手机号、第三方账号写上释放时间。记录本身不动，原账号名和手机号照样保留。
// 一个租户失败不影响其他租户，最后汇总报错。
func ReleaseDeletedMembersCron(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	cutoff := memberDeletedReleaseCutoff()
	var errs []error
	for _, scope := range scopes {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		if err := releaseDeletedMembers(bizctx.WithValues(ctx, bizctx.Values{TenantID: scope.Id}), scope.Id, cutoff); err != nil {
			g.Log().Warningf(ctx, "释放删除满冷静期的会员失败 tenant=%s error=%s", scope.Id, safelog.DiagnosticError(err))
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// memberDeletedReleaseCutoff 是这次释放的截止时间：删除时间不晚于它的会员已满冷静期。
func memberDeletedReleaseCutoff() *gtime.Time {
	return gtime.New(time.Now().AddDate(0, 0, -memberDeletedReleaseDays))
}

// releaseDeletedMembers 分批释放一个租户里删除时间不晚于 cutoff、还没释放的会员，直到取不满一批。
func releaseDeletedMembers(ctx context.Context, tenant string, cutoff *gtime.Time) error {
	for {
		released, err := releaseDeletedMembersBatch(ctx, tenant, cutoff)
		if err != nil || released < memberDeletedReleaseBatch {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// releaseDeletedMembersBatch 在一个事务里释放一批会员，返回这批的人数。在会员认证锁内做，和登录、注册、绑定排队；
// 会员行用 SKIP LOCKED 锁住：正在登录恢复或回收站恢复的会员（行已被锁住）这次跳过，明天再看，恢复成功的就不再释放。
// 第三方账号和登录手机号只释放在用的：封禁的第三方账号是拒绝复用的标记，继续占用；已解绑的本来就不占用。
func releaseDeletedMembersBatch(ctx context.Context, tenant string, cutoff *gtime.Time) (int, error) {
	released := 0
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		values, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant}).
			WhereLTE("deleted_at", cutoff).WhereNull("released_at").
			Fields("id").OrderAsc("deleted_at").OrderAsc("id").Limit(memberDeletedReleaseBatch).LockUpdateSkipLocked().Array()
		if err != nil || len(values) == 0 {
			return err
		}
		ids := make([]int64, 0, len(values))
		for _, value := range values {
			ids = append(ids, value.Int64())
		}
		now := gtime.Now()
		// 这批会员行已锁住，应当全部释放；行数不对说明条件和取数不一致，整批回滚。
		result, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant}).WhereIn("id", ids).
			WhereNull("released_at").Data(do.TenantMember{ReleasedAt: now}).Update()
		if err := pgmodel.RequireAffected(result, err, len(ids), "member.record_changed"); err != nil {
			return err
		}
		if _, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Status: "active"}).WhereIn("member_id", ids).
			WhereNull("released_at").Data(do.TenantMemberIdentity{ReleasedAt: now}).Update(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, Status: "active"}).WhereIn("member_id", ids).
			WhereNull("released_at").Data(do.TenantMemberPhoneIdentity{ReleasedAt: now}).Update(); err != nil {
			return err
		}
		released = len(ids)
		return nil
	})
	return released, err
}
