package member

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestMemberKeywordDeepPageAndTotalsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		// 创建时间相同。匹配分散在不同字段中，部分会员同时命中多个字段。
		// 最大的两个 ID 分别被状态和软删除排除，分页之前就要过滤掉。
		base := snowflake.GenID()
		keyword := fmt.Sprintf("Member%d", base)
		const live = pgmodel.ListTotalCap + 2
		_, err := tx.ExecContext(ctx, `INSERT INTO tenant_member
			(id, tenant_id, user_id, username, nickname, email, password, status, created_by, created_at, deleted_at)
			SELECT $1::bigint+n, $2, 'dp'||lpad(n::text,8,'0'), 'page_'||($1::bigint+n)::text,
				CASE WHEN n % 2 = 0 THEN $3 ELSE '' END,
				CASE WHEN n % 2 = 1 OR n % 4 = 0 THEN $3||'@example.test' ELSE '' END, 'unused',
				CASE WHEN n = $4::int+1 THEN 2 ELSE 1 END, $5, now(),
				CASE WHEN n = $4::int+2 THEN now() END
			FROM generate_series(1,$4::int+2) AS n`, base, consts.DefaultTenantId, keyword, live, f.Actor)
		if err != nil {
			return err
		}
		ctx = pgmodel.WithCappedListTotal(ctx)
		req := &model.MemberListInput{Keyword: strings.ToLower(keyword), Status: 1, Page: 999, PageSize: 10}
		for _, exact := range []bool{false, true} {
			result, err := NewMemberService().listTx(pgmodel.WithExactListTotal(ctx, exact), tx, consts.DefaultTenantId, req, memberListOptions{withTotal: true})
			if err != nil {
				return err
			}
			want := pgmodel.ListTotalCap
			if exact {
				want = live
			}
			if result.Total != want || result.TotalCapped == exact || len(result.Items) != req.PageSize {
				return fmt.Errorf("exact=%t total=%d capped=%t page size=%d", exact, result.Total, result.TotalCapped, len(result.Items))
			}
			for i, item := range result.Items {
				if item.Id != base+int64(live-(req.Page-1)*req.PageSize-i) {
					return fmt.Errorf("incorrect member on deep page at offset %d", i)
				}
			}
		}
		return nil
	})
}

func TestMemberKeywordTimeBoundaryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		base := snowflake.GenID()
		key := fmt.Sprintf("window%d", base)
		// 历史数据中最新四个 UTC 周共命中 23 条。
		// 第三页横跨新旧记录，最后一页不足 10 条。
		_, err := tx.ExecContext(ctx, `INSERT INTO tenant_member
			(id, tenant_id, user_id, username, nickname, password, created_by, created_at)
			SELECT $1::bigint+n, $2, 'wb'||lpad(n::text,8,'0'), 'window_'||($1::bigint+n)::text,
				CASE WHEN n <= 1023 THEN $3 ELSE '' END, 'unused', $4,
				CASE WHEN n <= 1000 THEN timestamptz '2020-01-01 00:00+00'
					ELSE timestamptz '2022-01-24 00:00+00' - (greatest(1022-n,0)/6)*interval '168 hours' END
			FROM generate_series(1,1323) AS n`, base, consts.DefaultTenantId, key, f.Actor)
		if err != nil {
			return err
		}
		ctx = pgmodel.WithCappedListTotal(ctx)
		for _, page := range []int{1, 2, 3, 103, 104} {
			req := &model.MemberListInput{Keyword: key, Status: -1, Page: page, PageSize: 10}
			result, err := NewMemberService().listTx(ctx, tx, consts.DefaultTenantId, req, memberListOptions{withTotal: true})
			if err != nil {
				return err
			}
			start := 1023 - (page-1)*req.PageSize
			if result.Total != 1023 || result.TotalCapped || len(result.Items) != max(0, min(start, req.PageSize)) {
				return fmt.Errorf("wrong total or page size on page %d: %d, %d", page, result.Total, len(result.Items))
			}
			for i, item := range result.Items {
				if item.Id != base+int64(start-i) {
					return fmt.Errorf("incorrect item %d on page %d", i, page)
				}
			}
		}
		return nil
	})
}

func TestMemberKeywordLiteralAndFieldBoundariesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, nil); err != nil {
			return err
		}
		id := snowflake.GenID()
		key := fmt.Sprintf("Bound%d", id)
		literal := key + `%_\中文`
		// 同一个关键词也能匹配他人创建的会员，计数和分页都必须把它排除。
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{
			Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: "qx00012346", Username: "other_" + key,
			Nickname: literal, Password: "unused", CreatedBy: f.User,
		}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{
			Id: id, TenantId: consts.DefaultTenantId, UserId: "qx00012345", Username: key, Nickname: "昵称" + literal,
			RealName: "测试" + key + "\x1f文字", Password: "unused", CreatedBy: f.Actor,
		}).Insert(); err != nil {
			return err
		}
		for _, tc := range []struct {
			keyword string
			want    int
		}{
			{strings.ToLower(literal), 1}, {key + "%_中", 0}, {key + "\x1f昵称", 0},
			{key + "昵称", 0}, {key + "\x1f文字", 1}, {"qx00012345", 1},
		} {
			req := &model.MemberListInput{Keyword: tc.keyword, Status: -1, Page: 1, PageSize: 10}
			result, err := NewMemberService().listTx(ctx, tx, consts.DefaultTenantId, req, memberListOptions{withTotal: true})
			if err != nil {
				return err
			}
			if result.Total != tc.want || len(result.Items) != tc.want || tc.want == 1 && result.Items[0].Id != id {
				return fmt.Errorf("keyword %q matched %d members, expected %d", tc.keyword, result.Total, tc.want)
			}
		}
		// 导出按游标读取，必须与列表匹配到同一会员并保留对应的资料字段。
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		download, _, err := NewMemberService().ExportCSV(ctx, model.MemberCSVExportInput{
			Keyword: "QX00012345", Status: -1, ActorUserId: f.Actor, ActorSessionVersion: version,
		})
		if err != nil {
			return err
		}
		defer func() { _ = download.Close() }()
		rows, err := csv.NewReader(download).ReadAll()
		if err != nil {
			return err
		}
		if len(rows) != 2 {
			return fmt.Errorf("expected one exported member, got %d CSV rows", len(rows))
		}
		rows[0][0] = strings.TrimPrefix(rows[0][0], "\ufeff")
		for field, want := range map[string]string{"user_id": "qx00012345", "username": key, "real_name": "测试" + key + "\x1f文字"} {
			if i := slices.Index(rows[0], field); i < 0 || rows[1][i] != want {
				return fmt.Errorf("missing or incorrect exported member field %s", field)
			}
		}
		return nil
	})
}

// 预检后又增加记录时，关键词命中数可能超过候选探测量。必须按全量结果排序，不能截取前一批再排序。
func TestUsernameCursorDoesNotTruncateMatchesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		key := snowflake.GenID()
		prefix := fmt.Sprintf("order%d", key)
		if _, err := tx.ExecContext(ctx, `INSERT INTO tenant_member (id, tenant_id, user_id, username, created_by, password)
			SELECT $1::bigint+n, $2, 'qz'||lpad(n::text,8,'0'), $3||lpad((1002-n)::text,4,'0'), $4, 'unused'
			FROM generate_series(1,1001) n`, key, consts.DefaultTenantId, prefix, f.Actor); err != nil {
			return err
		}
		ctx, err := listfilter.WithSort(ctx, "member", "username", "asc")
		if err != nil {
			return err
		}
		expected := 1000
		out, err := NewMemberService().listTx(ctx, tx, consts.DefaultTenantId, &model.MemberListInput{
			Keyword: prefix, Status: -1, Page: 1, PageSize: memberCSVExportPageSize,
		}, memberListOptions{expectedTotal: &expected})
		if err != nil {
			return err
		}
		if len(out.Items) != memberCSVExportPageSize {
			return fmt.Errorf("expected a full export batch, got %d rows", len(out.Items))
		}
		for index, item := range out.Items {
			if item.Username != fmt.Sprintf("%s%04d", prefix, index+1) {
				return fmt.Errorf("incorrect username order at position %d across 1001 matches", index+1)
			}
		}
		return nil
	})
}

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

		list, err := NewMemberService().List(ctx, &model.MemberListInput{Page: 1, PageSize: 20, Status: -1, Keyword: prefix})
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
		prefix := fmt.Sprintf("pages_%d", snowflake.GenID())
		names := make([]string, 0, 201)
		insert := func(count int) error {
			for range count {
				// 打乱写入顺序，混用大写和小写，不能按 ID 或原字符串冒充 lower(username)。
				name := fmt.Sprintf("%s_%03d", prefix, (len(names)*43)%201)
				if len(names)%2 == 0 {
					name = strings.ToUpper(name)
				}
				names = append(names, name)
				if _, err := insertListedMemberTx(ctx, tx, f.Actor, name, nil, nil); err != nil {
					return err
				}
			}
			return nil
		}
		export := func() ([]string, []string, error) {
			var content []byte
			statements, err := gdb.CatchSQL(ctx, func(ctx context.Context) error {
				download, _, err := NewMemberService().ExportCSV(ctx, model.MemberCSVExportInput{Keyword: prefix, Status: -1, ActorUserId: f.Actor, ActorSessionVersion: version})
				if err != nil {
					return err
				}
				defer func() { _ = download.Close() }()
				content, err = io.ReadAll(download)
				return err
			})
			var rows []string
			for _, line := range strings.Split(string(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))), "\n") {
				if strings.Contains(strings.ToLower(line), prefix) {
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
		slices.SortFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
		for _, direction := range []string{"asc", "desc"} {
			var orderErr error
			ctx, orderErr = listfilter.WithSort(ctx, "member", "username", direction)
			if orderErr != nil {
				return orderErr
			}
			if direction == "desc" {
				slices.Reverse(names)
			}
			rows, _, err := export()
			if err != nil {
				return err
			}
			if len(rows) != len(names) {
				return fmt.Errorf("%s returned %d names", direction, len(rows))
			}
			for i, want := range names {
				if !strings.Contains(rows[i], want) {
					return fmt.Errorf("%s missing name at index %d", direction, i)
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
		readBefore, err := publishNoticeToTx(ctx, fmt.Sprintf("已读过的通知_%d", member), member)
		if err != nil {
			return err
		}
		unread, err := publishNoticeToTx(ctx, fmt.Sprintf("还没读的通知_%d", member), member)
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
		if err := NewMemberService().PortalNoticeRead(ctx, auth, nil); err != nil {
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
