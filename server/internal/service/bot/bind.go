package bot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
)

const (
	// bindTimeout 是等群里发来绑定数字的时间，过后断开和钉钉的连接。
	bindTimeout = 5 * time.Minute
	// bindStateTTL 比等待时间长一些，页面还能读到最后的结果。
	bindStateTTL = 10 * time.Minute
	// bindPollInterval 是检查有没有被取消、被新的绑定顶替的间隔。
	bindPollInterval = 2 * time.Second
	// maxConcurrentBinds 是一台 Server 同时等待的绑定数，每个绑定占一条到钉钉的连接。
	maxConcurrentBinds = 20
)

// 绑定状态。
const (
	BindConnecting = "connecting"
	BindWaiting    = "waiting"
	BindFound      = "found"
	BindFailed     = "failed"
	BindExpired    = "expired"
)

// BindState 是一次绑定的进度。存在 Redis 里，页面的查询落到别的 Server 也能读到。
type BindState struct {
	ID        string       `json:"id"`
	UserID    int64        `json:"userId,string"`
	Status    string       `json:"status"`
	Code      string       `json:"code"`
	GroupID   string       `json:"groupId"`
	GroupName string       `json:"groupName"`
	Sender    string       `json:"sender"`
	Reason    i18n.Message `json:"reason"`
	ExpiresAt time.Time    `json:"expiresAt"`
}

type bindRegistry struct{ slots chan struct{} }

func newBindRegistry() *bindRegistry {
	return &bindRegistry{slots: make(chan struct{}, maxConcurrentBinds)}
}

// 每个租户同一时间只有一个绑定：开始新的会顶替旧的，旧的连接随后断开。
func bindKey(tenant string) string { return "vogo:bot:bind:" + tenant }

func saveBindState(ctx context.Context, tenant string, state BindState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return gerror.Wrap(err, "绑定状态序列化失败")
	}
	_, err = g.Redis().Do(ctx, "SET", bindKey(tenant), string(raw), "PX", bindStateTTL.Milliseconds())
	return err
}

func loadBindState(ctx context.Context, tenant string) (BindState, error) {
	var state BindState
	value, err := g.Redis().Do(ctx, "GET", bindKey(tenant))
	if err != nil || value.IsEmpty() {
		return state, err
	}
	return state, json.Unmarshal(value.Bytes(), &state)
}

// startBind 开始等群里发来绑定数字，立即返回；连接在后台保持到收到数字、超时、取消或被新的绑定顶替。
func (s *Service) startBind(ctx context.Context, tenant string, userID int64, config botplatform.Config) (BindState, error) {
	if config.Platform != botplatform.DingTalk {
		return BindState{}, inputerror.Invalid("bot.bind_unsupported")
	}
	select {
	case s.bind.slots <- struct{}{}:
	default:
		return BindState{}, inputerror.Invalid("bot.bind_busy")
	}
	state, err := newBindState(userID, s.now())
	if err == nil {
		err = saveBindState(ctx, tenant, state)
	}
	if err != nil {
		<-s.bind.slots
		return BindState{}, err
	}
	go func() {
		defer func() { <-s.bind.slots }()
		s.waitBind(context.WithoutCancel(ctx), tenant, config, state)
	}()
	return state, nil
}

func newBindState(userID int64, now time.Time) (BindState, error) {
	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return BindState{}, gerror.Wrap(err, "生成绑定数字失败")
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		return BindState{}, gerror.Wrap(err, "生成绑定编号失败")
	}
	code := strconv.FormatInt(number.Int64()+1_000_000, 10)[1:]
	return BindState{ID: hex.EncodeToString(id), UserID: userID, Status: BindConnecting, Code: code, ExpiresAt: now.Add(bindTimeout)}, nil
}

func (s *Service) waitBind(ctx context.Context, tenant string, config botplatform.Config, state BindState) {
	waitCtx, cancel := context.WithTimeout(ctx, bindTimeout)
	defer cancel()
	go func() {
		ticker := time.NewTicker(bindPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-waitCtx.Done():
				return
			case <-ticker.C:
				if current, err := loadBindState(waitCtx, tenant); err == nil && current.ID != state.ID {
					cancel()
					return
				}
			}
		}
	}()
	group, err := s.client.WaitForGroupCode(waitCtx, config, state.Code, func() {
		waiting := state
		waiting.Status = BindWaiting
		replaceBindState(ctx, tenant, waiting)
	})
	switch {
	case err == nil:
		state.Status, state.GroupID, state.GroupName, state.Sender = BindFound, group.ID, group.Name, group.Sender
	case waitCtx.Err() != nil:
		state.Status = BindExpired
	default:
		state.Status = BindFailed
		if reason, coded := inputerror.Message(err); coded {
			state.Reason = reason
		}
	}
	state.Code = ""
	replaceBindState(ctx, tenant, state)
}

// replaceBindState 只在还是同一次绑定时更新，避免覆盖后来开始的绑定或把已取消的写回来。
func replaceBindState(ctx context.Context, tenant string, state BindState) {
	raw, err := json.Marshal(state)
	if err == nil {
		_, err = g.Redis().Do(ctx, "EVAL", `local current=redis.call('GET',KEYS[1])
			if current and string.find(current,ARGV[1],1,true) then redis.call('SET',KEYS[1],ARGV[2],'PX',ARGV[3]) return 1 end return 0`,
			1, bindKey(tenant), `"id":"`+state.ID+`"`, string(raw), bindStateTTL.Milliseconds())
	}
	if err != nil {
		g.Log().Warningf(ctx, "保存机器人绑定状态失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
	}
}
