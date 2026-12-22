package member

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// childListRow 是流水列表一行里本测试关心的字段。
type childListRow struct {
	Id       int64
	MemberId int64
	Username string
}

// childListPage 取某个流水列表的第 page 页，返回这一页的行和总数。
type childListPage func(ctx context.Context, page, pageSize int) ([]childListRow, int, error)

// 积分流水、资金流水、签到列表先在子表上取一页编号、再按编号连会员表取用户名（深页不再逐行回表读会员）。
// 锁住改写前的口径：会员已删除的记录不列出，会员行已不存在的照常列出、用户名为空；逐页翻下来的顺序和总数不变。
func TestMemberChildListsHideDeletedMembersAcrossPagesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{
			"member:points-log:list", "member:balance:list", "member:checkin:list",
		}); err != nil {
			return err
		}
		live, err := insertChildListMemberTx(ctx, tx, f, false)
		if err != nil {
			return err
		}
		deleted, err := insertChildListMemberTx(ctx, tx, f, true)
		if err != nil {
			return err
		}
		missing := snowflake.GenID()
		// 按列表的排序从新到旧排好：第 i 行的时间是 2001-01-(20-i)，签到日期也是这一天。
		owners := []int64{live, deleted, missing, live, deleted, live, missing}
		ids := make([]int64, len(owners))
		for index, owner := range owners {
			ids[index] = snowflake.GenID()
			day := fmt.Sprintf("2001-01-%02d", 20-index)
			for _, statement := range []string{
				"INSERT INTO tenant_member_points_log (id,tenant_id,member_id,change_type,points,balance,created_at) VALUES($1,'default',$2,'checkin',1,1,$3::date)",
				"INSERT INTO tenant_member_balance_log (id,tenant_id,member_id,change_type,amount,before_balance,after_balance,biz_no,created_at) VALUES($1::bigint,'default',$2,'recharge',1,0,1,'page-'||$1::text,$3::date)",
				"INSERT INTO tenant_member_checkin (id,tenant_id,member_id,checkin_date,reward_points) VALUES($1,'default',$2,$3::date,1)",
			} {
				if _, err = tx.ExecContext(ctx, statement, ids[index], owner, day); err != nil {
					return err
				}
			}
		}
		usernames := map[int64]string{live: childListUsername(live), missing: ""}
		var want []childListRow
		for index, owner := range owners {
			if owner != deleted {
				want = append(want, childListRow{Id: ids[index], MemberId: owner, Username: usernames[owner]})
			}
		}
		lists := map[string]childListPage{
			"points log":  pointsLogPage,
			"balance log": balanceLogPage,
			"checkin":     checkinPage,
		}
		for name, list := range lists {
			got, total, err := readAllChildListPages(ctx, list, 2)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if total != len(want) || !reflect.DeepEqual(got, want) {
				return fmt.Errorf("%s must list the same rows in the same order as before: total=%d got=%+v want=%+v", name, total, got, want)
			}
		}
		// 按用户名筛选时第一步仍连会员表：只剩这个未删除会员的记录。
		byName, err := NewMemberService().BalanceLogList(ctx, &model.MemberBalanceLogListInput{Page: 1, PageSize: 10, Username: childListUsername(live),
			CreatedFrom: childListFrom, CreatedTo: childListTo})
		if err != nil {
			return err
		}
		if byName.Total != 3 || len(byName.Items) != 3 || byName.Items[0].Id != ids[0] || byName.Items[2].Id != ids[5] {
			return fmt.Errorf("balance log filtered by username must list only that member's rows: %+v", byName)
		}
		return nil
	})
}

// insertChildListMemberTx 建一个由操作人创建的会员；isDeleted 时把它标成已删除。
func insertChildListMemberTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, isDeleted bool) (int64, error) {
	id := snowflake.GenID()
	userID, err := generateMemberUserID()
	if err != nil {
		return 0, err
	}
	if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: id, TenantId: "default", UserId: userID, Username: childListUsername(id),
		Password: "unused", Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
		return 0, err
	}
	if isDeleted {
		if _, err = tx.ExecContext(ctx, "UPDATE tenant_member SET deleted_at=now() WHERE tenant_id='default' AND id=$1", id); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func childListUsername(id int64) string { return fmt.Sprintf("page_%d", id) }

// readAllChildListPages 从第 1 页翻到取空为止，拼出全部行；总数取第 1 页返回的。
func readAllChildListPages(ctx context.Context, list childListPage, pageSize int) ([]childListRow, int, error) {
	var rows []childListRow
	total := 0
	for page := 1; ; page++ {
		items, pageTotal, err := list(ctx, page, pageSize)
		if err != nil {
			return nil, 0, err
		}
		if page == 1 {
			total = pageTotal
		}
		if len(items) == 0 {
			return rows, total, nil
		}
		rows = append(rows, items...)
	}
}

const (
	childListFrom = "2001-01-01T00:00:00Z"
	childListTo   = "2001-02-01T00:00:00Z"
)

func pointsLogPage(ctx context.Context, page, pageSize int) ([]childListRow, int, error) {
	out, err := NewMemberService().PointsLogList(ctx, &model.MemberPointsLogListInput{Page: page, PageSize: pageSize, CreatedFrom: childListFrom, CreatedTo: childListTo})
	if err != nil {
		return nil, 0, err
	}
	rows := make([]childListRow, 0, len(out.Items))
	for _, item := range out.Items {
		rows = append(rows, childListRow{Id: item.Id, MemberId: item.MemberId, Username: item.Username})
	}
	return rows, out.Total, nil
}

func balanceLogPage(ctx context.Context, page, pageSize int) ([]childListRow, int, error) {
	out, err := NewMemberService().BalanceLogList(ctx, &model.MemberBalanceLogListInput{Page: page, PageSize: pageSize, CreatedFrom: childListFrom, CreatedTo: childListTo})
	if err != nil {
		return nil, 0, err
	}
	rows := make([]childListRow, 0, len(out.Items))
	for _, item := range out.Items {
		rows = append(rows, childListRow{Id: item.Id, MemberId: item.MemberId, Username: item.Username})
	}
	return rows, out.Total, nil
}

func checkinPage(ctx context.Context, page, pageSize int) ([]childListRow, int, error) {
	out, err := NewMemberService().CheckinList(ctx, &model.MemberCheckinListInput{Page: page, PageSize: pageSize, BeginDate: "2001-01-01", EndDate: "2001-01-31"})
	if err != nil {
		return nil, 0, err
	}
	rows := make([]childListRow, 0, len(out.Items))
	for _, item := range out.Items {
		rows = append(rows, childListRow{Id: item.Id, MemberId: item.MemberId, Username: item.Username})
	}
	return rows, out.Total, nil
}
