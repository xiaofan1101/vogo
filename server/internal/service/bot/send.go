package bot

import (
	"context"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/ratelimit"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
)

const (
	// targetLimit、targetWindow：每个目的地每分钟最多 20 条，不分模块合在一起算。取各平台单个目的地限额里最小的
	// （企业微信、钉钉的群机器人地址都是每分钟 20 条，2026-12-22 核对官方文档）。
	targetLimit  = 20
	targetWindow = time.Minute
	// AlertExpiry 是告警因限速排队的最长时间，超过就取消。每个租户两种告警最多同时产生 100 × 1 + 100 × 2 = 300 条，
	// 300 ÷ 20 = 15 分钟正好发完一轮。
	AlertExpiry = 15 * time.Minute
	// minRetryAfter 避免剩余时间接近 0 时立刻又被限速。
	minRetryAfter = time.Second
)

// 发送结果。前四种见 botplatform；StatusCancelled 表示目的地已不在配置里，这条消息不再发。
const (
	StatusSent      = botplatform.StatusSent
	StatusFailed    = botplatform.StatusFailed
	StatusRetry     = botplatform.StatusRetry
	StatusUnknown   = botplatform.StatusUnknown
	StatusCancelled = "cancelled"
)

// Link 是消息末尾可以点开的地址，只能是系统拼出来的。
type Link = botplatform.Link

// Message 是要发的消息，内容一律按普通文字发。
type Message = botplatform.Message

// Result 是一次发送的结果。Reason 是给人看的原因编码和参数；RetryAfter 只在 StatusRetry 时有值；
// Temporary 表示失败的消息确定没有发出、过一会儿再发可能成功；Permanent 表示再发也一样会失败，不再自动重试。
type Result struct {
	Status     string
	Reason     i18n.Message
	RetryAfter time.Duration
	Temporary  bool
	Permanent  bool
}

// platformClient 是平台接口，测试换成假的。
type platformClient interface {
	Send(ctx context.Context, config botplatform.Config, target botplatform.Target, message botplatform.Message, sendKey string) botplatform.Result
	Check(ctx context.Context, config botplatform.Config) error
	ListGroups(ctx context.Context, config botplatform.Config) ([]botplatform.Group, error)
	CreateGroup(ctx context.Context, config botplatform.Config, name string, userIDs []string) (botplatform.Group, error)
	FindUser(ctx context.Context, config botplatform.Config, phone, email string) (string, int, error)
	WaitForGroupCode(ctx context.Context, config botplatform.Config, code string, connected func()) (botplatform.BoundGroup, error)
}

type rateLimiter func(ctx context.Context, key string) ratelimit.Decision

// Service 持有平台客户端（进程内缓存应用令牌）和发送队列的调度状态，全进程一个实例，用 Default 取用。
type Service struct {
	client platformClient
	allow  rateLimiter
	now    func() time.Time
	start  sync.Once
	bind   *bindRegistry
}

var defaultService = sync.OnceValue(func() *Service {
	client, err := botplatform.New()
	if err != nil {
		// 出站策略只由固定参数构造，失败说明代码写错了。
		panic(err)
	}
	return newService(client, func(ctx context.Context, key string) ratelimit.Decision {
		return ratelimit.Default().AllowKey(ctx, "bot-target", key, targetLimit, targetWindow)
	}, time.Now)
})

// Default 返回进程内唯一的机器人发送服务。
func Default() *Service { return defaultService() }

func newService(client platformClient, allow rateLimiter, now func() time.Time) *Service {
	return &Service{client: client, allow: allow, now: now, bind: newBindRegistry()}
}

// Send 把一条消息发到一处，不能在数据库事务里调用。sendKey 是这次投递的标识，同一条投递重试时保持不变，支持去重的平台用它避免重复。
// 有自己投递队列的模块用它，按结果更新自己的投递记录；没有队列的用 EnqueueTx。
func (s *Service) Send(ctx context.Context, tenant string, ref ConfigRef, destination Destination, message Message, sendKey string) (Result, error) {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return Result{}, gerror.New("机器人消息不能在数据库事务里发送")
	}
	var config botplatform.Config
	var enabled bool
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		config, enabled, err = loadConfigTx(ctx, tx, tenant, ref)
		return err
	}); err != nil {
		return Result{}, err
	}
	if !enabled {
		return Result{Status: StatusFailed, Reason: i18n.M("bot.reason_config_disabled")}, nil
	}
	target, found := findTarget(config, destination)
	if !found {
		return Result{Status: StatusCancelled, Reason: i18n.M("bot.reason_target_removed")}, nil
	}
	return s.deliver(ctx, tenant, config, destination, target, message, sendKey)
}

func (s *Service) deliver(ctx context.Context, tenant string, config botplatform.Config, destination Destination, target botplatform.Target, message Message, sendKey string) (Result, error) {
	if target.Kind == botplatform.TargetUser {
		id, err := s.platformUser(ctx, tenant, config, destination.UserID)
		if err != nil {
			reason, coded := inputerror.Message(err)
			if !coded {
				return Result{}, err
			}
			return Result{Status: StatusFailed, Reason: reason, Temporary: botplatform.IsTemporary(err)}, nil
		}
		target.ID = id
	}
	if decision := s.allow(ctx, destination.Key); !decision.Allowed {
		return Result{Status: StatusRetry, Reason: i18n.M("bot.reason_rate_limited"), RetryAfter: max(decision.RetryAfter, minRetryAfter)}, nil
	}
	sent := s.client.Send(ctx, config, target, message, sendKey)
	if sent.InvalidUser {
		if err := forgetLink(ctx, tenant, config, destination.UserID, target.ID); err != nil {
			g.Log().Warningf(ctx, "作废机器人账号对应失败 tenant=%s user=%d error=%s", tenant, destination.UserID, safelog.DiagnosticError(err))
		}
	}
	return Result{Status: sent.Status, Reason: sent.Reason, RetryAfter: sent.RetryAfter, Temporary: sent.Temporary, Permanent: sent.Permanent}, nil
}
