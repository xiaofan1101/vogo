package member

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	recycleservice "vogo/internal/service/system/recycle"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertLevelWithMemberTx 在默认租户建一个启用的会员等级，并挂一个启用的会员，返回等级和会员的编号。
func insertLevelWithMemberTx(ctx context.Context, tx gdb.TX, actor int64) (levelID, memberID int64, err error) {
	levelID, memberID = snowflake.GenID(), snowflake.GenID()
	if _, err = dao.TenantMemberLevel.Ctx(ctx).TX(tx).Data(do.TenantMemberLevel{Id: levelID, TenantId: consts.DefaultTenantId,
		Name: "占用测试等级", Code: fmt.Sprintf("in_use_%d", levelID), PointsMin: 0, Discount: 1, Status: consts.StatusEnabled, CreatedBy: actor}).Insert(); err != nil {
		return 0, 0, err
	}
	userID, err := generateMemberUserID()
	if err != nil {
		return 0, 0, err
	}
	if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId, UserId: userID,
		Username: fmt.Sprintf("level_member_%d", memberID), Password: "unused", Status: consts.StatusEnabled, LevelId: levelID, CreatedBy: actor}).Insert(); err != nil {
		return 0, 0, err
	}
	return levelID, memberID, nil
}

func memberLevelExistsTx(ctx context.Context, tx gdb.TX, levelID int64) (bool, error) {
	count, err := dao.TenantMemberLevel.Ctx(ctx).TX(tx).Where(do.TenantMemberLevel{Id: levelID, TenantId: consts.DefaultTenantId}).Count()
	return count > 0, err
}

// 会员等级下还有会员时不能删除：报 member.level_in_use，等级保留。会员被删除（进回收站，只打删除标记）后不再占用等级，
// 等级可以删除。
func TestLevelDeleteRejectsLevelsStillInUsePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		levelID, memberID, err := insertLevelWithMemberTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}

		err = NewMemberService().LevelDelete(ctx, []int64{levelID})
		if message, _ := inputerror.Message(err); message.Key != "member.level_in_use" {
			return fmt.Errorf("deleting a level that still has a member got %v, want member.level_in_use", err)
		}
		if exists, err := memberLevelExistsTx(ctx, tx, levelID); err != nil || !exists {
			return fmt.Errorf("a level in use must stay after the rejected delete, exists=%v err=%v", exists, err)
		}

		if err := NewMemberService().Delete(ctx, []int64{memberID}); err != nil {
			return fmt.Errorf("delete member: %w", err)
		}
		if err := NewMemberService().LevelDelete(ctx, []int64{levelID}); err != nil {
			return fmt.Errorf("a level whose only member is in the recycle bin must be deletable: %w", err)
		}
		if exists, err := memberLevelExistsTx(ctx, tx, levelID); err != nil || exists {
			return fmt.Errorf("the level must be gone after the delete, exists=%v err=%v", exists, err)
		}
		return nil
	})
}

// 删除等级时，回收站里仍指向它的会员改为无等级：会员不会被彻底删除，可能由后台或本人恢复，
// 恢复后不能指向已删除的等级（否则后台不换等级就保存不了）。
func TestLevelDeleteDetachesMembersInTheRecycleBinPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		levelID, memberID, err := insertLevelWithMemberTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		if err := NewMemberService().Delete(ctx, []int64{memberID}); err != nil {
			return fmt.Errorf("delete member: %w", err)
		}
		if err := NewMemberService().LevelDelete(ctx, []int64{levelID}); err != nil {
			return fmt.Errorf("delete level: %w", err)
		}
		if levelID, err := memberLevelIDTx(ctx, tx, memberID); err != nil || levelID != 0 {
			return fmt.Errorf("a member in the recycle bin must lose the deleted level, level_id=%d err=%v", levelID, err)
		}
		restore := &model.DeletedDataMutationInput{Resource: "member:tenant-member", Ids: []int64{memberID}}
		if err := recycleservice.New().Restore(ctx, restore); err != nil {
			return fmt.Errorf("restore member: %w", err)
		}
		if levelID, err := memberLevelIDTx(ctx, tx, memberID); err != nil || levelID != 0 {
			return fmt.Errorf("the restored member must have no level, level_id=%d err=%v", levelID, err)
		}
		return nil
	})
}

// memberLevelIDTx 读出会员（含回收站里的）当前的等级，无等级时为 0。
func memberLevelIDTx(ctx context.Context, tx gdb.TX, memberID int64) (int64, error) {
	value, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId}).
		Fields("COALESCE(level_id, 0)").Value()
	return value.Int64(), err
}

// committedMemberTenant 是并发交错测试用的已提交数据：一个新租户和其中一个没有角色的后台账号（数据范围为本人）。
// 持锁的一方和另一方各用自己的数据库连接，bizfixture.With 事务里没提交的数据另一方看不到。
type committedMemberTenant struct {
	ctx    context.Context
	tenant string
	actor  int64
}

// newCommittedMemberTenant 建租户和操作人，测试结束时删掉租户里的会员数据。
func newCommittedMemberTenant(t *testing.T) committedMemberTenant {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	actor := bizfixture.InsertGalleryActor(t, tenant)
	t.Cleanup(func() {
		for _, table := range []string{"tenant_member_balance_log", "tenant_member_group_menu", "tenant_member",
			"tenant_member_group", "tenant_member_menu", "tenant_member_level"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared."+table+" WHERE tenant_id=$1", tenant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	return committedMemberTenant{
		ctx:    bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: actor}),
		tenant: tenant,
		actor:  actor,
	}
}

// commit 在租户里开一个事务执行 write 并提交。
func (f committedMemberTenant) commit(t *testing.T, write func(ctx context.Context, tx gdb.TX) error) {
	t.Helper()
	if err := tenancy.Service().WithTenantContext(f.ctx, f.tenant, write); err != nil {
		t.Fatal(err)
	}
}

// insertLevel 提交一个启用的会员等级。
func (f committedMemberTenant) insertLevel(t *testing.T) int64 {
	t.Helper()
	id := snowflake.GenID()
	f.commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.TenantMemberLevel.Ctx(ctx).TX(tx).Data(do.TenantMemberLevel{Id: id, TenantId: f.tenant, Name: "并发等级",
			Code: fmt.Sprintf("lock_%d", id), Discount: 1, Status: consts.StatusEnabled, CreatedBy: f.actor}).Insert()
		return err
	})
	return id
}

// insertMember 提交一个由操作人创建的启用会员，levelID 为 0 时没有等级。
func (f committedMemberTenant) insertMember(t *testing.T, levelID int64) int64 {
	t.Helper()
	id := snowflake.GenID()
	f.commit(t, func(ctx context.Context, tx gdb.TX) error {
		userID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		data := do.TenantMember{Id: id, TenantId: f.tenant, UserId: userID, Username: lockTestMemberUsername(id),
			Password: "unused", Status: consts.StatusEnabled, CreatedBy: f.actor}
		if levelID > 0 {
			data.LevelId = levelID
		}
		_, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return id
}

func lockTestMemberUsername(id int64) string {
	return fmt.Sprintf("lock_member_%d", id)
}

// committedInt 用新连接读一个已提交的数。
func committedInt(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int64()
}

func activeLevelCount(t *testing.T, levelID int64) int64 {
	t.Helper()
	return committedInt(t, "SELECT count(*) FROM shared.tenant_member_level WHERE id=$1 AND deleted_at IS NULL", levelID)
}

// 给会员设等级的事务锁住等级、还没提交时删除这个等级：删除要等它提交，然后发现等级已被占用，报 member.level_in_use。
// 设等级时不锁等级、或删除时不锁等级，删除都会读到旧数据把等级删掉，会员指向已删除的等级。
func TestLevelDeleteWaitsForInFlightLevelAssignmentPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	level := f.insertLevel(t)
	member := f.insertMember(t, 0)

	deleteErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		return NewMemberService().Update(txCtx, &model.MemberUpdateInput{Id: member, MemberCreateInput: model.MemberCreateInput{Username: lockTestMemberUsername(member), Status: consts.StatusEnabled, LevelId: level}})
	}, func() error {
		return NewMemberService().LevelDelete(f.ctx, []int64{level})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasErrorKey(deleteErr, "member.level_in_use") {
		t.Fatalf("deleting a level while a member is being moved onto it got %v, want member.level_in_use", deleteErr)
	}
	if activeLevelCount(t, level) != 1 {
		t.Fatal("the level a member was just moved onto must not be deleted")
	}
}

// 一次删除多个等级是一个整体：后面的等级还有会员、报 member.level_in_use 时，前面已经删掉的空等级也要撤销删除。
func TestLevelDeleteIsAllOrNothingPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	// 删除按编号从小到大处理：先建的空等级编号更小，先被删掉。
	free := f.insertLevel(t)
	used := f.insertLevel(t)
	f.insertMember(t, used)

	if err := NewMemberService().LevelDelete(f.ctx, []int64{used, free}); !hasErrorKey(err, "member.level_in_use") {
		t.Fatalf("deleting levels where one is still in use got %v, want member.level_in_use", err)
	}
	if activeLevelCount(t, free) != 1 {
		t.Fatal("the empty level deleted earlier in the rejected batch must be restored")
	}
}

// 后台新建会员时记下注册时间和请求 IP，会员列表原样返回这两项：核对异常注册、批量注册时要看。
func TestMemberListReturnsRegistrationTimeAndIPPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const clientIP = "203.0.113.58"
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: clientIP})
		username := fmt.Sprintf("register_info_%d", f.User)
		before := time.Now().Add(-time.Minute)
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Pass-9274!", Status: consts.StatusEnabled}); err != nil {
			return err
		}

		list, err := NewMemberService().List(ctx, &model.MemberListInput{Page: 1, PageSize: 10, Keyword: username, Status: -1})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 {
			return fmt.Errorf("the new member must be listed once, got %d", len(list.Items))
		}
		item := list.Items[0]
		if item.RegisterIp != clientIP {
			t.Errorf("the list must return the registration IP %s, got %q", clientIP, item.RegisterIp)
		}
		if registeredAt := item.RegisterAt; registeredAt == nil || registeredAt.Time.Before(before) || registeredAt.Time.After(time.Now().Add(time.Minute)) {
			t.Errorf("the list must return the registration time of the new member, got %v", registeredAt)
		}
		return nil
	})
}

// 会员登录签发的令牌带数据库里当时的会话版本，之后每次请求都按数据库复核：版本被递增后（改密、注销、强制下线），
// 旧令牌即使 Redis 会话还在也按会话失效拒绝；重新登录拿到新的权威版本。
func TestMemberPortalLoginBindsTheTokenToTheDatabaseSessionVersionPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	t.Cleanup(func() {
		for _, table := range []string{"tenant_member_login_log", "auth_session_version"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared."+table+" WHERE tenant_id=$1", f.tenant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	ctx := bizctx.WithValues(f.ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", snowflake.GenID()%250, snowflake.GenID()/7%250)})
	username, password := fmt.Sprintf("session_bind_%d", snowflake.GenID()), "Session-Bind-9274!"
	if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: password, Status: consts.StatusEnabled}); err != nil {
		t.Fatal(err)
	}
	memberID := committedInt(t, "SELECT id FROM shared.tenant_member WHERE tenant_id=$1 AND username=$2", f.tenant, username)
	revoke := func() {
		f.commit(t, func(ctx context.Context, tx gdb.TX) error {
			return systemsession.BumpMemberSessionVersionTx(ctx, tx, f.tenant, memberID)
		})
	}
	login := func() model.MemberPortalAuthenticatedInput {
		out, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: f.tenant, Username: username, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		claims, err := token.ParseMemberAccessToken(ctx, out.AccessToken)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = g.Redis().Del(context.Background(), membersessions.Key(claims.TenantId, claims.MemberId, claims.SessionId))
		})
		return model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username,
			SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
	}
	profile := func(auth model.MemberPortalAuthenticatedInput) error {
		_, err := NewMemberService().PortalProfile(ctx, &model.MemberPortalProfileInput{TenantId: auth.TenantId, MemberId: auth.MemberId,
			Username: auth.Username, SessionId: auth.SessionId, SessionVersion: auth.SessionVersion})
		return err
	}

	first := login() // 第一次登录建立权威版本 1
	if first.SessionVersion != 1 {
		t.Errorf("the first login must carry the new database session version 1, got %d", first.SessionVersion)
	}
	if err := profile(first); err != nil {
		t.Errorf("a token carrying the current session version must be accepted: %v", err)
	}
	revoke()
	if err := profile(first); gerror.Code(err).Code() != consts.CodeNotLoggedIn {
		t.Errorf("a token issued before the revocation must be rejected as logged out, got %v", err)
	}
	second := login()
	if second.SessionVersion != 2 {
		t.Errorf("logging in again must carry the new session version 2, got %d", second.SessionVersion)
	}
	if err := profile(second); err != nil {
		t.Errorf("the token from the new login must be accepted: %v", err)
	}
}
