package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// lockTestGroupCode 是并发测试里分组的编码，改分组时要原样提交。
func lockTestGroupCode(id int64) string {
	return fmt.Sprintf("lock_%d", id)
}

// insertGroup 提交一个启用、没有授权菜单的会员分组。
func (f committedMemberTenant) insertGroup(t *testing.T) int64 {
	t.Helper()
	id := snowflake.GenID()
	f.commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: id, TenantId: f.tenant, Name: "并发分组",
			Code: lockTestGroupCode(id), Status: consts.StatusEnabled, CreatedBy: f.actor}).Insert()
		return err
	})
	return id
}

// insertMenu 提交一个启用的会员菜单，pid 为 0 时是顶级菜单。
func (f committedMemberTenant) insertMenu(t *testing.T, pid int64) int64 {
	t.Helper()
	id := snowflake.GenID()
	f.commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberMenu{Id: id, TenantId: f.tenant, Pid: pid, Name: "并发菜单",
			Path: fmt.Sprintf("/lock/%d", id), MenuType: "menu", Status: consts.StatusEnabled, CreatedBy: f.actor}).Insert()
		return err
	})
	return id
}

// 给会员设分组只能设到本租户存在且启用的分组：停用或不存在的分组报 member.group_unavailable，会员的分组不变。
func TestSetGroupRejectsUnavailableGroupsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		disabled, member := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: disabled, TenantId: consts.DefaultTenantId,
			Name: "停用分组", Code: lockTestGroupCode(disabled), Status: consts.StatusDisabled, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		userID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: member, TenantId: consts.DefaultTenantId, UserId: userID,
			Username: lockTestMemberUsername(member), Password: "unused", Status: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}

		for _, group := range []int64{disabled, snowflake.GenID()} {
			if err := NewMemberService().SetGroup(ctx, []int64{member}, group); !hasErrorKey(err, "member.group_unavailable") {
				return fmt.Errorf("moving a member to unavailable group %d got %v, want member.group_unavailable", group, err)
			}
		}
		value, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: member}).Fields("COALESCE(group_id, 0)").Value()
		if err != nil {
			return err
		}
		if value.Int64() != 0 {
			return fmt.Errorf("a rejected group change must leave the member ungrouped, group_id=%d", value.Int64())
		}
		return nil
	})
}

// 给会员设分组的事务锁住分组、还没提交时删除这个分组：删除要等它提交，然后发现分组已被占用，报 member.group_in_use。
// 设分组时不锁分组、或删除时不锁分组，删除都会读到旧数据把分组删掉，会员指向已删除的分组。
func TestGroupDeleteWaitsForInFlightGroupAssignmentPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	group := f.insertGroup(t)
	member := f.insertMember(t, 0)

	deleteErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		return NewMemberService().SetGroup(txCtx, []int64{member}, group)
	}, func() error {
		return NewMemberService().GroupDelete(f.ctx, []int64{group})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasErrorKey(deleteErr, "member.group_in_use") {
		t.Fatalf("deleting a group while a member is being moved into it got %v, want member.group_in_use", deleteErr)
	}
	if committedInt(t, "SELECT count(*) FROM shared.tenant_member_group WHERE id=$1 AND deleted_at IS NULL", group) != 1 {
		t.Fatal("the group a member was just moved into must not be deleted")
	}
}

func TestMenuUpdateRejectsCyclesAndMissingParentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		svc := NewMemberService()
		menu := func(name string) model.MemberMenuCreateInput {
			return model.MemberMenuCreateInput{Name: name, Path: "/menu/" + name, MenuType: "menu", Status: consts.StatusEnabled}
		}
		root, child := menu("root"), menu("child")
		rootID, err := svc.MenuCreate(ctx, &root)
		if err != nil {
			return err
		}
		childID, err := svc.MenuCreate(ctx, &child)
		if err != nil {
			return err
		}
		child.Pid = rootID
		if _, err = svc.MenuUpdate(ctx, &model.MemberMenuUpdateInput{Id: childID, MemberMenuCreateInput: child}); err != nil {
			return err
		}
		root.Pid = childID
		if _, err = svc.MenuUpdate(ctx, &model.MemberMenuUpdateInput{Id: rootID, MemberMenuCreateInput: root}); !hasErrorKey(err, "member.menu_cycle") {
			return fmt.Errorf("moving a menu under its descendant: %v", err)
		}
		child.Pid = snowflake.GenID()
		if _, err = svc.MenuUpdate(ctx, &model.MemberMenuUpdateInput{Id: childID, MemberMenuCreateInput: child}); !hasErrorKey(err, "member.menu_parent_not_found") {
			return fmt.Errorf("moving a menu under a missing parent: %v", err)
		}
		items, err := svc.MenuList(ctx)
		if err != nil {
			return err
		}
		found := 0
		for _, item := range items {
			if (item.Id == rootID && item.Pid == 0) || (item.Id == childID && item.Pid == rootID) {
				found++
			}
		}
		if found != 2 {
			return fmt.Errorf("rejected moves must preserve the original tree")
		}
		return nil
	})
}

// 给分组授权菜单的事务锁住菜单、还没提交时删除这个菜单：删除要等它提交，再把新授权一起撤销，不留下指向已删除菜单的授权。
// 授权时不锁菜单、或删除时不锁菜单，删除看不到还没提交的授权，授权提交后指向已删除的菜单。
func TestMenuDeleteWaitsForInFlightGroupGrantPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	menu := f.insertMenu(t, 0)
	group := f.insertGroup(t)

	deleteErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		_, err := NewMemberService().GroupUpdate(txCtx, &model.MemberGroupUpdateInput{Id: group, MemberGroupCreateInput: model.MemberGroupCreateInput{Name: "并发分组", Code: lockTestGroupCode(group), Status: consts.StatusEnabled, MenuIds: []int64{menu}}})
		return err
	}, func() error {
		return NewMemberService().MenuDelete(f.ctx, []int64{menu})
	})
	if err != nil {
		t.Fatal(err)
	}
	if deleteErr != nil {
		t.Fatalf("delete menu: %v", deleteErr)
	}
	if grants := committedInt(t, "SELECT count(*) FROM shared.tenant_member_group_menu WHERE menu_id=$1 AND deleted_at IS NULL", menu); grants != 0 {
		t.Fatalf("a deleted menu must not keep active group grants, got %d", grants)
	}
}

// 在菜单下新建子菜单的事务锁住上级菜单、还没提交时删除上级菜单：删除要等它提交，然后发现有子菜单，报 member.menu_has_children。
// 新建时不锁上级、或删除时不锁菜单，删除看不到还没提交的子菜单，子菜单提交后挂在已删除的菜单下。
func TestMenuDeleteWaitsForInFlightChildMenuPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	parent := f.insertMenu(t, 0)

	deleteErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		_, err := NewMemberService().MenuCreate(txCtx, &model.MemberMenuCreateInput{Pid: parent, Name: "子菜单", Path: "/lock/child",
			MenuType: "menu", Status: consts.StatusEnabled})
		return err
	}, func() error {
		return NewMemberService().MenuDelete(f.ctx, []int64{parent})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasErrorKey(deleteErr, "member.menu_has_children") {
		t.Fatalf("deleting a menu while a child is being created under it got %v, want member.menu_has_children", deleteErr)
	}
	if committedInt(t, "SELECT count(*) FROM shared.tenant_member_menu WHERE id=$1 AND deleted_at IS NULL", parent) != 1 {
		t.Fatal("a menu that just got a child must not be deleted")
	}
}

// 两次余额调整并发：后到的一方要等先到的一方提交，在它的结果上再加减，余额是两次之和，流水前后余额首尾相接。
// 不锁会员行时后到的一方读到旧余额，提交时覆盖掉先到的一次（丢失更新）。
func TestAdjustBalanceWaitsForInFlightAdjustmentPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	member := f.insertMember(t, 0)
	adjust := func(ctx context.Context, amount int64) error {
		return NewMemberService().AdjustBalance(ctx, &model.MemberBalanceAdjustInput{MemberId: member, Amount: amount,
			BizNo: fmt.Sprintf("lock-%d", snowflake.GenID()), Reason: "并发调整"})
	}

	secondErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		return adjust(txCtx, 100)
	}, func() error {
		return adjust(f.ctx, 50)
	})
	if err != nil {
		t.Fatal(err)
	}
	if secondErr != nil {
		t.Fatalf("second adjustment: %v", secondErr)
	}
	if balance := committedInt(t, "SELECT balance FROM shared.tenant_member WHERE id=$1", member); balance != 150 {
		t.Fatalf("two concurrent adjustments of +100 and +50 left balance %d, want 150", balance)
	}
	if second := committedInt(t, "SELECT before_balance FROM shared.tenant_member_balance_log WHERE member_id=$1 AND amount=50", member); second != 100 {
		t.Fatalf("the later adjustment must start from the committed balance 100, got %d", second)
	}
}

// noticeOperatorPermissions 是新增、编辑、发布会员通知要的按钮权限。
var noticeOperatorPermissions = []string{"member:notice:add", "member:notice:edit", "member:notice:publish"}

// insertNoticeMembersTx 在默认租户建 count 个启用的会员，返回会员编号。
func insertNoticeMembersTx(ctx context.Context, tx gdb.TX, actor int64, count int) ([]int64, error) {
	ids := make([]int64, 0, count)
	for range count {
		id := snowflake.GenID()
		userID, err := generateMemberUserID()
		if err != nil {
			return nil, err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: id, TenantId: consts.DefaultTenantId, UserId: userID,
			Username: fmt.Sprintf("notice_member_%d", id), Password: "unused", Status: consts.StatusEnabled, CreatedBy: actor}).Insert(); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// noticeRecipientsTx 读出通知的全部收件记录（含已删除的），按会员编号分组。
func noticeRecipientsTx(ctx context.Context, tx gdb.TX, noticeID int64) (map[int64][]entity.TenantMemberNoticeRecipient, error) {
	var rows []entity.TenantMemberNoticeRecipient
	if err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Unscoped().
		Where(do.TenantMemberNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: noticeID}).Scan(&rows); err != nil {
		return nil, err
	}
	byMember := make(map[int64][]entity.TenantMemberNoticeRecipient, len(rows))
	for _, row := range rows {
		byMember[row.MemberId] = append(byMember[row.MemberId], row)
	}
	return byMember, nil
}

// publishNoticeToTx 新增并发布一条只发给 members 的会员通知。
func publishNoticeToTx(ctx context.Context, title string, members ...int64) (int64, error) {
	return NewMemberService().NoticeCreate(ctx, &model.MemberNoticeCreateInput{Title: title, Content: "通知正文", TargetType: "members", TargetIds: members, Status: memberNoticePublished})
}

func TestMemberNoticeKeywordPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		for _, notice := range []do.TenantMemberNotice{
			{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Title: `商家公告%_\`, CreatedBy: f.Actor},
			{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Title: "inbox.login_alert_title", SourceKind: memberNoticeSourceSystem, TextParams: gjson.New(map[string]any{"reason": "private-filter-value"}), CreatedBy: f.Actor},
		} {
			if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Data(notice).Insert(); err != nil {
				return err
			}
		}
		hidden := fieldpolicy.With(ctx, fieldpolicy.Policy{"member:notice.title": "hidden"}, "member:notice")
		for _, tc := range []struct {
			ctx     context.Context
			keyword string
			want    int
		}{
			{ctx, `商家公告%_\`, 1},
			{ctx, "private-filter-value", 0},
			{ctx, "新设备", 0},
			{bizctx.WithValues(ctx, bizctx.Values{Language: "en-US"}), "new device", 0},
			{ctx, "inbox.login_alert_title", 0},
			{hidden, "商家公告", 0},
		} {
			list, err := NewMemberService().NoticeList(tc.ctx, &model.MemberNoticeListInput{Page: 1, PageSize: 10, Keyword: tc.keyword, Status: 0})
			if err != nil {
				return err
			}
			if list.Total != tc.want || len(list.Items) != tc.want {
				t.Errorf("keyword %q matched %d notices, want %d", tc.keyword, list.Total, tc.want)
			}
		}
		return nil
	})
}

// 已发布的会员通知改接收人再发布时，收件记录按差异同步：留下的会员保留原来那条记录和已读状态、已读时间；
// 移出的会员那条记录软删除并记下操作人（已读记录也留着）；新加的会员得到一条未读记录。通知列表的收件数、已读数
// 只算未删除的记录。整批删掉重建的话，会员已读过的通知又变回未读；统计算上已删除的记录，移出的会员仍被计入。
func TestMemberNoticeRepublishKeepsReadHistoryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, noticeOperatorPermissions); err != nil {
			return err
		}
		members, err := insertNoticeMembersTx(ctx, tx, f.Actor, 3)
		if err != nil {
			return err
		}
		kept, removed, added := members[0], members[1], members[2]
		title := fmt.Sprintf("收件同步_%d", f.User)
		noticeID, err := publishNoticeToTx(ctx, title, kept, removed)
		if err != nil {
			return err
		}
		readAt := gtime.NewFromStr("2026-01-02 03:04:05")
		if _, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: noticeID}).
			Data(do.TenantMemberNoticeRecipient{IsRead: true, ReadAt: readAt}).Update(); err != nil {
			return err
		}
		before, err := noticeRecipientsTx(ctx, tx, noticeID)
		if err != nil {
			return err
		}

		if _, err := NewMemberService().NoticeUpdate(ctx, &model.MemberNoticeUpdateInput{Id: noticeID, MemberNoticeCreateInput: model.MemberNoticeCreateInput{Title: title, Content: "通知正文", TargetType: "members", TargetIds: []int64{kept, added}, Status: memberNoticePublished}}); err != nil {
			return err
		}
		after, err := noticeRecipientsTx(ctx, tx, noticeID)
		if err != nil {
			return err
		}
		if rows := after[kept]; len(rows) != 1 || rows[0].Id != before[kept][0].Id || rows[0].DeletedAt != nil || !rows[0].IsRead || !rows[0].ReadAt.Equal(readAt) {
			t.Errorf("a member who stays a recipient must keep the same read record (read at %s), got %+v", readAt, rows)
		}
		if rows := after[removed]; len(rows) != 1 || rows[0].DeletedAt == nil || rows[0].DeletedBy != f.Actor || !rows[0].IsRead {
			t.Errorf("a removed recipient's read record must be soft-deleted by the operator %d, got %+v", f.Actor, rows)
		}
		if rows := after[added]; len(rows) != 1 || rows[0].DeletedAt != nil || rows[0].IsRead {
			t.Errorf("a new recipient must get one unread record, got %+v", rows)
		}

		list, err := NewMemberService().NoticeList(ctx, &model.MemberNoticeListInput{Page: 1, PageSize: 10, Keyword: title, Status: -1})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || list.Items[0].Id != noticeID {
			return fmt.Errorf("the notice must be listed once by its title, got %+v", list.Items)
		}
		if item := list.Items[0]; item.RecipientCount != 2 || item.ReadCount != 1 {
			t.Errorf("the list must count only current recipients: recipients=%d read=%d, want 2 and 1", item.RecipientCount, item.ReadCount)
		}
		return nil
	})
}

// 删除会员通知记下操作人：通知本身和它的收件记录都软删除，删除人是当前操作人，收件记录和通知属于同一删除批次
// （回收站按批次一起恢复）。没记删除人的话，回收站看不出是谁删的。
func TestMemberNoticeDeleteRecordsTheActorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, noticeOperatorPermissions); err != nil {
			return err
		}
		members, err := insertNoticeMembersTx(ctx, tx, f.Actor, 2)
		if err != nil {
			return err
		}
		noticeID, err := publishNoticeToTx(ctx, fmt.Sprintf("删除通知_%d", f.User), members...)
		if err != nil {
			return err
		}

		if err := NewMemberService().NoticeDelete(ctx, []int64{noticeID}); err != nil {
			return err
		}
		var notice entity.TenantMemberNotice
		if err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMemberNotice{TenantId: consts.DefaultTenantId, Id: noticeID}).Scan(&notice); err != nil {
			return err
		}
		if notice.DeletedAt == nil || notice.DeletedBy != f.Actor || notice.DeleteBatchId == 0 {
			t.Errorf("the notice must be soft-deleted by the operator %d in a delete batch, got deleted_at=%v deleted_by=%d batch=%d",
				f.Actor, notice.DeletedAt, notice.DeletedBy, notice.DeleteBatchId)
		}
		recipients, err := noticeRecipientsTx(ctx, tx, noticeID)
		if err != nil {
			return err
		}
		for _, member := range members {
			if rows := recipients[member]; len(rows) != 1 || rows[0].DeletedAt == nil || rows[0].DeletedBy != f.Actor || rows[0].DeleteBatchId != notice.DeleteBatchId {
				t.Errorf("member %d's recipient record must be deleted by the operator %d in batch %d, got %+v", member, f.Actor, notice.DeleteBatchId, rows)
			}
		}
		return nil
	})
}

func TestBatchMemberNoticeWithdrawPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, noticeOperatorPermissions); err != nil {
			return err
		}
		members, err := insertNoticeMembersTx(ctx, tx, f.Actor, 1)
		if err != nil {
			return err
		}
		var ids []int64
		for i := 0; i < 2; i++ {
			id, err := publishNoticeToTx(ctx, fmt.Sprintf("撤回会员通知_%d_%d", f.User, i), members...)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err := NewMemberService().NoticeStatus(ctx, ids, 2); err != nil {
			return err
		}
		if err := NewMemberService().NoticeStatus(ctx, ids, 1); err == nil {
			return fmt.Errorf("cannot bulk publish member notices")
		}
		count, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).WhereIn("id", ids).Where("status", 2).Count()
		if err != nil || count != 2 {
			return fmt.Errorf("expected two withdrawn notices, got %d, %v", count, err)
		}
		return nil
	})
}
