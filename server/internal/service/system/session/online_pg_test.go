package session

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// kickTargetSessions 是被踢账号在 Redis 里的在线会话。
var kickTargetSessions = []string{"desktop", "phone"}

// newKickTarget 在已提交的测试租户里建一个没有角色的后台账号，提交它的会话版本（1），并在 Redis 里保存两个在线会话。
// 测试结束删掉会话版本和在线会话；账号随 NewCommittedTenant 删除。
func newKickTarget(t *testing.T) (bizfixture.CommittedTenant, int64) {
	t.Helper()
	ct := bizfixture.NewCommittedTenant(t)
	target := snowflake.GenID()
	t.Cleanup(func() {
		CleanupAdminSessionCache(context.Background(), ct.ID, target)
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.auth_session_version WHERE tenant_id=$1", ct.ID); err != nil {
			t.Errorf("cleanup session versions: %v", err)
		}
	})
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: target, TenantId: ct.ID, Username: fmt.Sprintf("kick_target_%d", target),
			Password: "unusable-test-hash", RealName: "被踢账号", Status: consts.StatusEnabled}).Insert(); err != nil {
			return err
		}
		_, err := EnsureAdminSessionVersionTx(ctx, tx, ct.ID, target)
		return err
	})
	for _, sessionId := range kickTargetSessions {
		if err := New().SaveSession(context.Background(), ct.ID, target, sessionId, "kick_target", "", "", "", onlineFixtureTTLSeconds, false); err != nil {
			t.Fatal(err)
		}
	}
	return ct, target
}

// committedAdminSessionVersion 用新的连接读出已提交的会话版本。
func committedAdminSessionVersion(tenant string, user int64) (int64, error) {
	var version int64
	err := tenancy.WithTenantContext(context.Background(), tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		version, err = CurrentSessionVersionTx(ctx, tx, tenant, SessionPrincipalAdmin, user)
		return err
	})
	return version, err
}

// useOnlineRedis 让在线会话在本测试里走 store，测试结束换回真实 Redis。
func useOnlineRedis(t *testing.T, store onlineRedis) {
	t.Helper()
	previous := onlineRedisStore
	onlineRedisStore = func() onlineRedis { return store }
	t.Cleanup(func() { onlineRedisStore = previous })
}

// versionProbeRedis 转发到真实 Redis；每条命令执行前另开连接读一次已提交的会话版本，记下 Redis 清理时数据库里的权威版本。
type versionProbeRedis struct {
	read func() (int64, error)
	seen []int64
}

func (p *versionProbeRedis) Do(ctx context.Context, command string, args ...any) (*gvar.Var, error) {
	version, err := p.read()
	if err != nil {
		return nil, err
	}
	p.seen = append(p.seen, version)
	return g.Redis().Do(ctx, command, args...)
}

// assertKickTargetSessions 核对被踢账号的在线会话是否还在。
func assertKickTargetSessions(t *testing.T, tenant string, target int64, wantPresent bool) {
	t.Helper()
	for _, sessionId := range kickTargetSessions {
		if present, err := New().MatchSession(context.Background(), tenant, target, sessionId); err != nil || present != wantPresent {
			t.Errorf("online session %s present=%v, want %v (%v)", sessionId, present, wantPresent, err)
		}
	}
}

// 踢人下线的撤销靠数据库会话版本，Redis 在线会话只是事后尽力清理：
//   - 没有数据权限的操作人踢人被拒绝时，会话版本不变，对方的 Redis 在线会话也一个不少——先清 Redis 再检查权限，
//     被拒绝的请求也能把人踢下线；
//   - 有权限时先提交会话版本递增（旧令牌从此失效），清理 Redis 时数据库里已经是新版本——提交前就清 Redis，
//     事务随后失败的话账号被踢下线了，撤销却没有生效。
func TestKickCleansRedisOnlyAfterCommittingTheRevocationPostgres(t *testing.T) {
	ct, target := newKickTarget(t)
	outsider := bizfixture.InsertGalleryActor(t, ct.ID)
	outsiderCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: ct.ID, UserID: outsider})

	if message, _ := inputerror.Message(New().Kick(outsiderCtx, []int64{target})); message.Key != "data_scope.denied" {
		t.Fatalf("an operator outside the account's data scope must be refused with data_scope.denied, got %q", message.Key)
	}
	if version, err := committedAdminSessionVersion(ct.ID, target); err != nil || version != 1 {
		t.Errorf("a rejected kick must leave the session version at 1, got %d (%v)", version, err)
	}
	assertKickTargetSessions(t, ct.ID, target, true)

	probe := &versionProbeRedis{read: func() (int64, error) { return committedAdminSessionVersion(ct.ID, target) }}
	useOnlineRedis(t, probe)
	if err := New().Kick(ct.ActorContext(), []int64{target}); err != nil {
		t.Fatal(err)
	}
	if version, err := committedAdminSessionVersion(ct.ID, target); err != nil || version != 2 {
		t.Errorf("kicking must commit session version 2, got %d (%v)", version, err)
	}
	if len(probe.seen) == 0 {
		t.Error("kicking must clean the account's online sessions in Redis")
	}
	for _, version := range probe.seen {
		if version != 2 {
			t.Errorf("Redis was cleaned while the committed session version was still %d, want 2 (seen %v)", version, probe.seen)
		}
	}
	assertKickTargetSessions(t, ct.ID, target, false)
}

// 批量踢人逐个复核账号，混入不存在的账号时整批不变：已核对过的账号会话版本不递增，Redis 在线会话也保留。
func TestBatchKickLeavesEveryAccountOnlineWhenOneIsRejectedPostgres(t *testing.T) {
	ct, target := newKickTarget(t)
	if err := New().Kick(ct.ActorContext(), []int64{target, snowflake.GenID()}); err == nil {
		t.Fatal("a batch kick containing a missing account must be rejected")
	}
	if version, err := committedAdminSessionVersion(ct.ID, target); err != nil || version != 1 {
		t.Errorf("a rejected batch must leave the session version at 1, got %d (%v)", version, err)
	}
	assertKickTargetSessions(t, ct.ID, target, true)
}

// Redis 清理失败不影响踢人：会话版本已经提交递增，旧令牌即使还留着在线会话也通不过鉴权，踢人照常成功。
func TestKickRevokesEvenWhenRedisCleanupFailsPostgres(t *testing.T) {
	ct, target := newKickTarget(t)
	useOnlineRedis(t, failingOnlineRedis{err: errors.New("redis unavailable")})

	if err := New().Kick(ct.ActorContext(), []int64{target}); err != nil {
		t.Fatalf("a Redis outage after the revocation is committed must not fail the kick, got %v", err)
	}
	if version, err := committedAdminSessionVersion(ct.ID, target); err != nil || version != 2 {
		t.Fatalf("the kick must commit session version 2 even when Redis is down, got %d (%v)", version, err)
	}
}
