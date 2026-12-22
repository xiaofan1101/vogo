package notification

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationinbox "vogo/internal/service/notification/inbox"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertDeptUser 在默认租户的一个部门里建一个账号。
func insertDeptUser(ctx context.Context, tx gdb.TX, deptID int64, status int) (int64, error) {
	id := snowflake.GenID()
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("dept_user_%d", id),
		Password: "unusable-test-hash", DeptId: deptID, Status: status}).Insert()
	return id, err
}

func noticeRecipients(ctx context.Context, tx gdb.TX, noticeID int64) ([]int64, error) {
	values, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: noticeID}).Fields("user_id").Order("user_id").Array()
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		ids = append(ids, value.Int64())
	}
	return ids, err
}

func expectRecipients(ctx context.Context, tx gdb.TX, noticeID int64, want ...int64) error {
	got, err := noticeRecipients(ctx, tx, noticeID)
	if err != nil {
		return err
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("the notice reached %v, want %v", got, want)
	}
	return nil
}

// 选部门时包含全部下级部门，发布时展开成账号；已停用的账号不收。部门以后撤掉了，发布过的公告仍能改错字。
func TestNoticeToDepartmentsReachesTheWholeSubtreePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		inParent, err := insertDeptUser(ctx, tx, parent, consts.StatusEnabled)
		if err != nil {
			return err
		}
		inChild, err := insertDeptUser(ctx, tx, child, consts.StatusEnabled)
		if err != nil {
			return err
		}
		if _, err := insertDeptUser(ctx, tx, child, consts.StatusDisabled); err != nil {
			return err
		}
		title := fmt.Sprintf("部门公告-%d", f.User)
		input := model.NoticeCreateInput{Title: title, Content: "内容", Type: 1, TargetType: "depts", TargetIds: []int64{parent}, Status: consts.StatusEnabled}
		if err := NewNoticeService().Create(ctx, &input); err != nil {
			return err
		}
		id, err := noticeIDByTitle(ctx, tx, title)
		if err != nil {
			return err
		}
		if err := expectRecipients(ctx, tx, id, inParent, inChild); err != nil {
			return err
		}
		list, err := NewNoticeService().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 10, Title: title, TargetType: "depts"})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || list.Items[0].TargetType != "depts" || !slices.Equal(list.Items[0].TargetIds, []int64{parent}) {
			return fmt.Errorf("filtering by departments returned %+v", list.Items)
		}

		// 只选下级部门时不包含上级的人。
		input.TargetIds = []int64{child}
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: input}); err != nil {
			return err
		}
		if err := expectRecipients(ctx, tx, id, inChild); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: inChild}).Data(do.AdminUser{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		input.Content = "改了错字"
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: input}); err != nil {
			return fmt.Errorf("correcting a published notice whose department is now empty: %w", err)
		}
		input.Title = title + "-空部门"
		return bizfixture.ExpectClientError(NewNoticeService().Create(ctx, &input), "notification.recipients_empty")
	})
}

// 选角色时只算启用且在有效期内的角色此刻的成员。
func TestNoticeToRolesOnlyCountsEffectiveAssignmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		publish := func(suffix string, roles ...int64) (int64, error) {
			title := fmt.Sprintf("角色公告-%d-%s", f.User, suffix)
			if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: title, Content: "内容", Type: 1, TargetType: "roles", TargetIds: roles, Status: consts.StatusEnabled}); err != nil {
				return 0, err
			}
			return noticeIDByTitle(ctx, tx, title)
		}
		other, err := insertDeptUser(ctx, tx, 0, consts.StatusEnabled)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: other, RoleId: f.Role}).Insert(); err != nil {
			return err
		}
		// 同时持有两个角色的人只收一份。
		id, err := publish("有效", f.Role, f.OldRole)
		if err != nil {
			return err
		}
		if err := expectRecipients(ctx, tx, id, f.User, other); err != nil {
			return err
		}
		if err := bizfixture.SetRoleValidity(ctx, tx, f.Role, bizfixture.HoursFromNow(-48), bizfixture.HoursFromNow(-24)); err != nil {
			return err
		}
		if id, err = publish("过期", f.Role, f.OldRole); err != nil {
			return err
		}
		if err := expectRecipients(ctx, tx, id, f.User); err != nil {
			return fmt.Errorf("with one expired role: %w", err)
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Id: f.OldRole}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		_, err = publish("都无效", f.Role, f.OldRole)
		return bizfixture.ExpectClientError(err, "notification.recipients_empty")
	})
}

// 用别的租户的部门、角色、用户编号发布，不会发给任何人。
func TestNoticeTargetsNeverReachAnotherTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, _, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := insertDeptUser(ctx, tx, parent, consts.StatusEnabled); err != nil {
			return err
		}
		other := fmt.Sprintf("notice_o_%d", f.User)
		if err := pgtest.CreateTenantTx(ctx, tx, other); err != nil {
			return err
		}
		return inTenantScope(ctx, tx, other, func() error {
			for targetType, id := range map[string]int64{"depts": parent, "roles": f.Role, "users": f.User} {
				users, err := notificationinbox.ResolveNoticeUsers(ctx, tx, other, targetType, []int64{id})
				if err != nil {
					return err
				}
				if len(users) != 0 {
					return fmt.Errorf("%s of another tenant resolved to %v", targetType, users)
				}
			}
			return nil
		})
	})
}

// 指定的接收人里有人离职后，发布过的公告仍能改错字；还没发布的要重新选。
func TestPublishedNoticeCanBeCorrectedAfterARecipientLeavesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("有人离职-%d", f.User)
		input := model.NoticeCreateInput{Title: title, Content: "内容", Type: 1, TargetType: "users", TargetIds: []int64{f.Actor, f.User}, Status: consts.StatusEnabled}
		if err := NewNoticeService().Create(ctx, &input); err != nil {
			return err
		}
		id, err := noticeIDByTitle(ctx, tx, title)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		input.Content = "改了错字"
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: input}); err != nil {
			return err
		}
		if err := expectRecipients(ctx, tx, id, f.Actor); err != nil {
			return err
		}
		input.Title = title + "-新公告"
		return bizfixture.ExpectClientError(NewNoticeService().Create(ctx, &input), "notification.recipient_unavailable")
	})
}

// 指定用户、部门、角色都要选对象，并且有上限。
func TestNoticeTargetsMustBeChosenWithinTheLimit(t *testing.T) {
	tooMany := make([]int64, noticeMaxTargets+1)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	for targetType, messages := range noticeTargetErrors {
		if _, _, err := normalizeNoticeTargets(targetType, nil); bizfixture.ExpectClientError(err, messages.required) != nil {
			t.Errorf("%s without a selection returned %v", targetType, err)
		}
		if _, _, err := normalizeNoticeTargets(targetType, tooMany); bizfixture.ExpectClientError(err, messages.tooMany) != nil {
			t.Errorf("%s beyond the limit returned %v", targetType, err)
		}
		if got, ids, err := normalizeNoticeTargets(targetType, []int64{3, 3, 7}); err != nil || got != targetType || !slices.Equal(ids, []int64{3, 7}) {
			t.Errorf("%s normalized to %s %v (%v)", targetType, got, ids, err)
		}
	}
	if _, _, err := normalizeNoticeTargets("posts", []int64{1}); bizfixture.ExpectClientError(err, "notification.target_type_invalid") != nil {
		t.Errorf("an unknown target type returned %v", err)
	}
}
