package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// scopedMembersTx 建两个会员：mine 由操作人创建（“本人”范围内），other 由另一个账号创建（范围外），
// 并给两人各写一条积分流水、资金流水、签到和登录日志。
func scopedMembersTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (mine, other int64, err error) {
	for index, creator := range []int64{f.Actor, f.User} {
		id := snowflake.GenID()
		userID, genErr := generateMemberUserID()
		if genErr != nil {
			return 0, 0, genErr
		}
		if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: id, TenantId: "default", UserId: userID, Username: fmt.Sprintf("scope_%d", id),
			Password: "unused", Status: 1, CreatedBy: creator}).Insert(); err != nil {
			return 0, 0, err
		}
		for _, statement := range []string{
			"INSERT INTO tenant_member_points_log (id,tenant_id,member_id,change_type,points,balance) VALUES($1,'default',$2,'checkin',1,1)",
			"INSERT INTO tenant_member_balance_log (id,tenant_id,member_id,change_type,amount,before_balance,after_balance,biz_no) VALUES($1::bigint,'default',$2,'recharge',1,0,1,'scope-'||$1::text)",
			"INSERT INTO tenant_member_checkin (id,tenant_id,member_id,checkin_date,reward_points) VALUES($1,'default',$2,CURRENT_DATE,1)",
			"INSERT INTO tenant_member_login_log (id,tenant_id,member_id,username,ip,success,alert_reason) VALUES($1,'default',$2,'scope','203.0.113.1',true,'location')",
		} {
			if _, err = tx.ExecContext(ctx, statement, snowflake.GenID(), id); err != nil {
				return 0, 0, err
			}
		}
		if index == 0 {
			mine = id
		} else {
			other = id
		}
	}
	return mine, other, nil
}

func memberIDsOf[T any](items []T, memberID func(T) int64) map[int64]bool {
	seen := map[int64]bool{}
	for _, item := range items {
		seen[memberID(item)] = true
	}
	return seen
}

// 修复前积分流水、资金流水、签到记录、登录日志四个列表只按租户过滤：“本人”“本部门”范围的账号能读到全租户会员的记录，
// 而会员列表、编辑、积分和余额调整都已按数据范围检查。
func TestMemberChildListsFollowTheMemberDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{
			"member:points-log:list", "member:balance:list", "member:checkin:list", "member:login-log:list", "security:member-alert:list",
		}); err != nil {
			return err
		}
		mine, other, err := scopedMembersTx(ctx, tx, f)
		if err != nil {
			return err
		}
		check := func(name string, seen map[int64]bool) error {
			if !seen[mine] || seen[other] {
				return fmt.Errorf("%s must only list members in the operator's data scope: mine=%v other=%v", name, seen[mine], seen[other])
			}
			return nil
		}
		points, err := NewMemberService().PointsLogList(ctx, &model.MemberPointsLogListInput{Page: 1, PageSize: 100})
		if err != nil {
			return err
		}
		if err = check("points log", memberIDsOf(points.Items, func(item model.MemberPointsLogItem) int64 { return item.MemberId })); err != nil {
			return err
		}
		balance, err := NewMemberService().BalanceLogList(ctx, &model.MemberBalanceLogListInput{Page: 1, PageSize: 100})
		if err != nil {
			return err
		}
		if err = check("balance log", memberIDsOf(balance.Items, func(item model.MemberBalanceLogItem) int64 { return item.MemberId })); err != nil {
			return err
		}
		checkins, err := NewMemberService().CheckinList(ctx, &model.MemberCheckinListInput{Page: 1, PageSize: 100})
		if err != nil {
			return err
		}
		if err = check("checkin list", memberIDsOf(checkins.Items, func(item model.MemberCheckinItem) int64 { return item.MemberId })); err != nil {
			return err
		}
		logins, err := NewMemberService().LoginLogList(ctx, &model.MemberLoginLogListInput{Page: 1, PageSize: 100})
		if err != nil {
			return err
		}
		alerts, err := NewMemberService().LoginAlerts(ctx, model.LoginAlertInput{Page: 1, PageSize: 10, Username: "scope"})
		if err != nil {
			return err
		}
		if alerts.AccountCount != 1 || alerts.Total != 1 || alerts.LocationCount != 1 || len(alerts.Items) != 1 || alerts.Items[0].AccountId != mine {
			return fmt.Errorf("restricted member alert list and counts must include only the operator's members: %+v", alerts)
		}
		return check("login log", memberIDsOf(logins.Items, func(item model.MemberLoginLogItem) int64 { return item.MemberId }))
	})
}

// 修复前公告可以指定范围外的会员，“全部会员”“按分组”也不要求全部数据范围；公告接收人列表同样不按范围过滤。
func TestMemberNoticeTargetsFollowTheMemberDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"member:notice:add", "member:notice:list"}); err != nil {
			return err
		}
		mine, other, err := scopedMembersTx(ctx, tx, f)
		if err != nil {
			return err
		}
		if _, err = NewMemberService().NoticeCreate(ctx, &model.MemberNoticeCreateInput{Title: "t", Content: "c", TargetType: "members", TargetIds: []int64{mine, other}, Status: 2}); err == nil {
			return fmt.Errorf("a notice must not target members outside the operator's data scope")
		}
		if _, err = NewMemberService().NoticeCreate(ctx, &model.MemberNoticeCreateInput{Title: "t", Content: "c", TargetType: "all", Status: 2}); err == nil {
			return fmt.Errorf("a notice to all members must require the all data scope")
		}
		noticeID := snowflake.GenID()
		if _, err = tx.ExecContext(ctx, "INSERT INTO tenant_member_notice (id,tenant_id,title,content,target_type,target_ids,status) VALUES($1,'default','t','c','all','[]'::jsonb,1)", noticeID); err != nil {
			return err
		}
		for _, member := range []int64{mine, other} {
			if _, err = tx.ExecContext(ctx, "INSERT INTO tenant_member_notice_recipient (id,tenant_id,notice_id,member_id) VALUES($1,'default',$2,$3)", snowflake.GenID(), noticeID, member); err != nil {
				return err
			}
		}
		recipients, err := NewMemberService().NoticeRecipientList(ctx, &model.MemberNoticeRecipientInput{Page: 1, PageSize: 100, NoticeId: noticeID})
		if err != nil {
			return err
		}
		seen := memberIDsOf(recipients.Items, func(item model.MemberNoticeRecipientItem) int64 { return item.MemberId })
		if !seen[mine] || seen[other] {
			return fmt.Errorf("notice recipients must only list members in the operator's data scope: mine=%v other=%v", seen[mine], seen[other])
		}
		return nil
	})
}
