package member

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertListedMemberTx 在默认租户建一个由 actor 创建的启用会员，返回会员编号。
func insertListedMemberTx(ctx context.Context, tx gdb.TX, actor int64, username string, levelID, groupID any) (int64, error) {
	id := snowflake.GenID()
	userID, err := generateMemberUserID()
	if err != nil {
		return 0, err
	}
	_, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: id, TenantId: consts.DefaultTenantId, UserId: userID, Username: username,
		Password: "unused", Status: consts.StatusEnabled, LevelId: levelID, GroupId: groupID, CreatedBy: actor}).Insert()
	return id, err
}

// 会员列表只列未删除的会员；会员的等级已删除时等级名为空（等级编号照旧），分组照常显示名称。总数和列表口径一致。
// 防的情形：列表查询不再靠框架给每张连表补「未删除」条件后，漏掉会员自己的「未删除」条件，回收站里的会员混进列表；
// 或者把已删除的等级、分组的名称连出来。
func TestMemberListShowsOnlyLiveMembersAndLiveNamesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		levelID, groupID := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.TenantMemberLevel.Ctx(ctx).TX(tx).Data(do.TenantMemberLevel{Id: levelID, TenantId: consts.DefaultTenantId,
			Name: "已删除的等级", Code: fmt.Sprintf("gone_%d", levelID), PointsMin: 0, Discount: 1, Status: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: groupID, TenantId: consts.DefaultTenantId,
			Name: "在用的分组", Code: fmt.Sprintf("live_%d", groupID), Status: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		prefix := fmt.Sprintf("live_names_%d", levelID)
		live, err := insertListedMemberTx(ctx, tx, f.Actor, prefix+"_live", levelID, groupID)
		if err != nil {
			return err
		}
		deleted, err := insertListedMemberTx(ctx, tx, f.Actor, prefix+"_deleted", levelID, groupID)
		if err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: deleted}).Delete(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberLevel.Ctx(ctx).TX(tx).Where(do.TenantMemberLevel{TenantId: consts.DefaultTenantId, Id: levelID}).Delete(); err != nil {
			return err
		}

		list, err := Member().List(ctx, &model.MemberListInput{Page: 1, PageSize: 20, Status: -1, Keyword: prefix})
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != live {
			return fmt.Errorf("the list must hold only the live member %d (total 1), got total=%d items=%+v", live, list.Total, list.Items)
		}
		if item := list.Items[0]; item.LevelId != levelID || item.LevelName != "" || item.GroupId != groupID || item.GroupName != "在用的分组" {
			t.Errorf("a deleted level must show no name and a live group its name, got level=%d %q group=%d %q",
				item.LevelId, item.LevelName, item.GroupId, item.GroupName)
		}
		return nil
	})
}

// 导出会员逐页读到不满一页为止，下一页从上一页最后一个会员之后接着读：正好整页数（200 行）和多出一行（201 行）都导出
// 全部会员、不重复，夹具事务里建的会员创建时间都相同，下一页只能靠编号接上；整个导出不对会员表数总数（导出任务提交前
// 用 ExportCSVPage 数过一次）。防的情形：每页都把符合条件的会员重新数一遍，或按页码跳过前面的行，5 万行的导出越往后
// 越慢；改成从上一页末尾接着读后，创建时间相同的会员被漏掉或重复导出，或者漏掉最后一页。
func TestMemberCSVExportReadsEveryPageWithoutRecountingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		prefix := fmt.Sprintf("export_pages_%d", snowflake.GenID())
		insert := func(count int) error {
			for range count {
				if _, err := insertListedMemberTx(ctx, tx, f.Actor, fmt.Sprintf("%s_%d", prefix, snowflake.GenID()), nil, nil); err != nil {
					return err
				}
			}
			return nil
		}
		export := func() ([]string, []string, error) {
			var content []byte
			statements, err := gdb.CatchSQL(ctx, func(ctx context.Context) error {
				download, _, err := Member().ExportCSV(ctx, model.MemberCSVExportInput{Keyword: prefix, Status: -1, ActorUserId: f.Actor, ActorSessionVersion: version})
				if err != nil {
					return err
				}
				defer func() { _ = download.Close() }()
				content, err = io.ReadAll(download)
				return err
			})
			var rows []string
			for _, line := range strings.Split(string(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))), "\n") {
				if strings.Contains(line, prefix) {
					rows = append(rows, line)
				}
			}
			return rows, statements, err
		}
		failures := []string{}
		for _, step := range []struct{ add, want int }{{200, 200}, {1, 201}} {
			if err := insert(step.add); err != nil {
				return err
			}
			rows, statements, err := export()
			if err != nil {
				return err
			}
			unique := map[string]bool{}
			for _, row := range rows {
				unique[row] = true
			}
			if len(rows) != step.want || len(unique) != step.want {
				failures = append(failures, fmt.Sprintf("exporting %d members wrote %d rows (%d distinct)", step.want, len(rows), len(unique)))
			}
			for _, statement := range statements {
				if strings.Contains(statement, "COUNT(") && strings.Contains(statement, "tenant_member") {
					failures = append(failures, fmt.Sprintf("the export must not count the members page by page, ran %s", statement))
					break
				}
			}
		}
		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		return nil
	})
}

// 会员门户「全部已读」只改还没读的通知：已读过的保留第一次读到的时间，未读的标成已读并记下时间。
// 防的情形：每次「全部已读」都把会员全部的收件记录重写一遍（收件多时一次要几百毫秒），还把早先的已读时间改成现在。
func TestMemberPortalNoticeReadKeepsTheFirstReadTimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, noticeOperatorPermissions); err != nil {
			return err
		}
		members, err := insertNoticeMembersTx(ctx, tx, f.Actor, 1)
		if err != nil {
			return err
		}
		member := members[0]
		readBefore, err := publishNoticeToTx(ctx, 0, fmt.Sprintf("已读过的通知_%d", member), member)
		if err != nil {
			return err
		}
		unread, err := publishNoticeToTx(ctx, 0, fmt.Sprintf("还没读的通知_%d", member), member)
		if err != nil {
			return err
		}
		firstRead := gtime.NewFromStr("2026-01-02 03:04:05")
		if _, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: readBefore, MemberId: member}).
			Data(do.TenantMemberNoticeRecipient{IsRead: true, ReadAt: firstRead}).Update(); err != nil {
			return err
		}

		if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, consts.DefaultTenantId, member); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, systemsession.SessionPrincipalMember, member)
		if err != nil {
			return err
		}
		sessionID := fmt.Sprintf("notice-read-session-%d", member)
		key := membersessions.Key(consts.DefaultTenantId, member, sessionID)
		if err := g.Redis().SetEX(ctx, key, `{"v":1,"sid":"`+sessionID+`","method":"password"}`, 60); err != nil {
			return err
		}
		defer func() { _, _ = g.Redis().Del(context.Background(), key) }()
		auth := model.MemberPortalAuthenticatedInput{TenantId: consts.DefaultTenantId, MemberId: member, Username: fmt.Sprintf("notice_member_%d", member),
			SessionId: sessionID, SessionVersion: version}
		if err := Member().PortalNoticeRead(ctx, auth, nil); err != nil {
			return err
		}

		for _, notice := range []int64{readBefore, unread} {
			recipients, err := noticeRecipientsTx(ctx, tx, notice)
			if err != nil {
				return err
			}
			rows := recipients[member]
			if len(rows) != 1 || !rows[0].IsRead || rows[0].ReadAt == nil {
				t.Errorf("notice %d must be read once by the member, got %+v", notice, rows)
				continue
			}
			if notice == readBefore && !rows[0].ReadAt.Equal(firstRead) {
				t.Errorf("a notice read before must keep its first read time %s, got %s", firstRead, rows[0].ReadAt)
			}
			if notice == unread && rows[0].ReadAt.Equal(firstRead) {
				t.Errorf("the unread notice must get its own read time, got %s", rows[0].ReadAt)
			}
		}
		return nil
	})
}
