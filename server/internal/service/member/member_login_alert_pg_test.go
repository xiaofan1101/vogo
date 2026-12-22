package member

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

// 会员成功登录后与后台账号相同：第一次和同设备同地点不提醒；换设备、换地点各给会员发一条系统安全提醒；登录日志记下地点。
func TestMemberLoginAlertsOnNewDeviceOrLocationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("alert_member_%d", f.Actor)
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Alert-3!", Status: consts.StatusEnabled}); err != nil {
			return err
		}
		memberID, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Value("id")
		if err != nil {
			return err
		}
		login := func(device, ip string) error {
			at := bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip, DeviceID: device})
			return recordMemberLogin(at, consts.DefaultTenantId, memberID.Int64(), username, true, true, "member.login_succeeded")
		}
		alerts := func() (int, error) {
			return dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{TenantId: consts.DefaultTenantId, SourceKind: memberNoticeSourceSystem, Title: "inbox.login_alert_title"}).
				WhereLike("target_ids::text", fmt.Sprintf("%%%d%%", memberID.Int64())).Count()
		}
		const home, other = "member-home-0123456789", "member-other-0123456789"
		for _, step := range []struct {
			device, ip string
			alerts     int
			pending    bool
		}{
			{home, "114.114.114.114", 0, false},
			{home, "114.114.114.114", 0, false},
			{other, "114.114.114.114", 1, true},
			{home, "202.96.128.86", 2, true},
		} {
			// 未完成二次验证的审计记录不能让新设备或新地点成为已知环境。
			if step.pending {
				at := bizctx.WithValues(ctx, bizctx.Values{ClientIP: step.ip, DeviceID: step.device})
				if err := recordMemberLogin(at, consts.DefaultTenantId, memberID.Int64(), username, true, false, memberMfaPendingKey); err != nil {
					return err
				}
			}
			if err := login(step.device, step.ip); err != nil {
				return err
			}
			count, err := alerts()
			if err != nil {
				return err
			}
			if count != step.alerts {
				return fmt.Errorf("after signing in with %s from %s want %d alerts, got %d", step.device, step.ip, step.alerts, count)
			}
		}
		location, err := tx.GetValue(`SELECT location FROM tenant_member_login_log WHERE tenant_id=$1 AND member_id=$2 ORDER BY created_at DESC, id DESC LIMIT 1`, consts.DefaultTenantId, memberID.Int64())
		if err != nil || location.String() != "中国 广东省 广州市" {
			return fmt.Errorf("the member login log must record the location, got %q %v", location.String(), err)
		}
		in := model.LoginAlertInput{Username: username, Page: 1, PageSize: 1}
		alertRows, err := NewMemberService().LoginAlerts(ctx, in)
		if err != nil {
			return err
		}
		if alertRows.Total != 2 || alertRows.DeviceCount != 1 || alertRows.LocationCount != 1 || alertRows.BothCount != 0 || alertRows.AccountCount != 1 || len(alertRows.Items) != 1 || alertRows.Items[0].AccountId != memberID.Int64() || alertRows.Items[0].AlertReason != "location" || alertRows.Items[0].LoginTime == nil {
			t.Fatalf("alert summary/page: %+v", alertRows)
		}
		in.AlertReason = "device"
		alertRows, err = NewMemberService().LoginAlerts(ctx, in)
		if err != nil || alertRows.Total != 1 || alertRows.Items[0].AlertReason != "device" {
			t.Fatalf("reason filter: %+v %v", alertRows, err)
		}
		return nil
	})
}

// 系统安全消息只在会员本人的收件箱中展示。即使能管理、发布普通通知，也不能查看或修改它。
func TestMemberSecurityAlertsArePrivatePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		_, owner, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		_, peer, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		for _, device := range []string{"fixture-device-one-0001", "fixture-device-two-0002"} {
			at := bizctx.WithValues(ctx, bizctx.Values{ClientIP: "192.0.2.87", DeviceID: device})
			if err := recordMemberLogin(at, consts.DefaultTenantId, owner.MemberId, owner.Username, true, true, "member.login_succeeded"); err != nil {
				return err
			}
		}
		idValue, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{TenantId: consts.DefaultTenantId, SourceKind: memberNoticeSourceSystem}).WhereLike("target_ids::text", fmt.Sprintf("%%%d%%", owner.MemberId)).Value("id")
		if err != nil {
			return err
		}
		id := idValue.Int64()
		if id == 0 {
			t.Fatal("missing member security notification")
		}
		svc := NewMemberService()
		// 即使标题和系统提醒使用的翻译键完全相同，商家发送的公告也按原始标题保留。
		const title = "inbox.login_alert_title"
		announcement, err := publishNoticeToTx(ctx, title, owner.MemberId, peer.MemberId)
		if err != nil {
			return err
		}
		list, err := svc.NoticeList(ctx, &model.MemberNoticeListInput{Page: 1, PageSize: 10, Status: 1, TargetType: "members", Keyword: title})
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != announcement || list.Items[0].Title != title || list.Items[0].RecipientCount != 2 {
			t.Error("merchant announcement list and counts must exclude system alerts and preserve literal titles")
		}
		inbox, err := svc.PortalNotices(ctx, peer, 1, 10)
		if err != nil {
			return err
		}
		if inbox.Total != 1 || len(inbox.Items) != 1 || inbox.Items[0].Id != announcement || inbox.Items[0].Title != title {
			t.Fatal("another member must read only the ordinary announcement")
		}
		if err := svc.PortalNoticeRead(ctx, peer, []int64{id}); err != nil {
			return err
		}
		inbox, err = svc.PortalNotices(ctx, owner, 1, 10)
		if err != nil {
			return err
		}
		if inbox.Total != 2 || len(inbox.Items) != 2 {
			t.Fatal("owner should receive both messages")
		}
		found := false
		for _, n := range inbox.Items {
			if n.Id == id && !n.IsRead && n.Title != title && strings.Contains(n.Content, "192.0.2.87") {
				found = true
			}
		}
		if !found {
			t.Error("only the recipient can see the rendered alert and mark it as read")
		}
		if err := svc.PortalNoticeRead(ctx, owner, []int64{id}); err != nil {
			return err
		}
		public, err := svc.NoticeRecipientList(ctx, &model.MemberNoticeRecipientInput{Page: 1, PageSize: 10, NoticeId: announcement})
		if err != nil {
			return err
		}
		if public.Total != 2 || len(public.Items) != 2 || public.Items[0].IsRead || public.Items[1].IsRead {
			t.Fatal("reading a private alert must not change announcement statistics")
		}
		recipients, err := svc.NoticeRecipientList(ctx, &model.MemberNoticeRecipientInput{Page: 1, PageSize: 10, NoticeId: id})
		if err != nil {
			return err
		}
		if recipients.Total != 0 || len(recipients.Items) != 0 {
			t.Error("private recipients appeared in announcement management")
		}
		if _, err := svc.NoticeUpdate(ctx, &model.MemberNoticeUpdateInput{Id: id, MemberNoticeCreateInput: model.MemberNoticeCreateInput{Title: "changed", Content: "replacement", TargetType: "members", TargetIds: []int64{owner.MemberId}, Status: 1}}); err == nil {
			t.Error("edited a system alert")
		}
		if err := svc.NoticeStatus(ctx, []int64{id}, 2); err == nil {
			t.Error("withdrew a system alert")
		}
		if err := svc.NoticeDelete(ctx, []int64{id}); err == nil {
			t.Error("deleted a system alert")
		}
		count, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: id, MemberId: owner.MemberId, IsRead: true}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			t.Error("personal delivery was lost")
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"member:notice:list", "member:login-log:list", "security:admin-alert:list"}); err != nil {
			return err
		}
		if _, err = svc.LoginAlerts(ctx, model.LoginAlertInput{Page: 1, PageSize: 10}); err == nil {
			t.Error("admin alerts grant must not grant member alerts")
		}
		return nil
	})
}
