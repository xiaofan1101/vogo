package logforward

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	forward "vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

const (
	// tickInterval 是推送程序检查的间隔：每秒检查一次，有新日志就发。
	tickInterval = time.Second
	// settleDelay 只读这么久之前写入的日志，也是留给各节点时钟偏差的余量；还没提交的写事务另外挡住（settledUpperTx）。
	settleDelay = 2 * time.Second
	// activeLinger 是登记之后连续读这个（租户、日志种类）的时间：登记可能早于事务提交，也会被 settleDelay 推迟。
	activeLinger = settleDelay + 3*time.Second
	// fullScanInterval 是全量核对的间隔：登记丢失（例如 Redis 重启）时，最多晚这么久发出。
	fullScanInterval = time.Minute
	// batchSize 是一批最多发多少条。
	batchSize = 500
	// batchesPerTick 是每秒对同一个（目标、租户、日志种类）最多发几批，避免一个大租户占满一轮。
	batchesPerTick = 20
	// backlogLimit 是统计积压时最多数到多少条。
	backlogLimit = 10000

	leaderKey = "vogo:log-forward:leader"
	// leaderTTL 是推送租约的时长：每发一批前续一次，要比一批最慢的发送（单次请求超时再加 5 秒余量）长，
	// 否则一次慢发送期间租约过期，另一个节点接手，两边同时推同一批。节点宕机后最多这么久由别的节点接手。
	leaderTTL         = 3 * (forward.RequestTimeout + 5*time.Second)
	targetsVersionKey = "vogo:log-forward:targets-version"
	// targetsVersionTTL 是目标版本号的过期时间：每次改目标都续期；过期后版本号从头算，推送程序看到变化照样重新读。
	targetsVersionTTL = 7 * 24 * time.Hour
	// activeTTL 是「有没有启用的外发目标」登记的过期时间：主节点至少每 fullScanInterval 重读一次目标并续期，
	// 主节点没了就过期，各节点改回照常登记。
	activeTTL = 3 * fullScanInterval

	firstBackoff = time.Second
	maxBackoff   = 5 * time.Minute
)

type activeKey struct {
	tenantID string
	logType  forward.LogType
}

type backoffState struct {
	until time.Time
	delay time.Duration
}

type cachedSender struct {
	sender   forward.Sender
	revision int
	updated  time.Time
}

// forwarder 是推送程序：集群里由拿到 Redis 租约的一个节点推送数据库里的日志。
type forwarder struct {
	node string

	mu             sync.Mutex
	targets        []entity.LogForwardTarget
	targetsVersion string
	targetsLoaded  time.Time
	lastFullScan   time.Time
	active         map[activeKey]time.Time
	backoff        map[int64]backoffState
	senders        map[int64]cachedSender
	notified       map[string]bool
}

var runner = &forwarder{
	node:     strconv.FormatInt(snowflake.GenID(), 10),
	active:   map[activeKey]time.Time{},
	backoff:  map[int64]backoffState{},
	senders:  map[int64]cachedSender{},
	notified: map[string]bool{},
}

var startOnce sync.Once

// Start 启动推送程序（服务启动时调用一次）。
func Start(ctx context.Context) {
	startOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(tickInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					runner.closeSenders()
					return
				case <-ticker.C:
					runner.safeTick(gctx.New())
				}
			}
		}()
	})
}

func (f *forwarder) safeTick(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			g.Log().Errorf(ctx, "日志外发推送程序异常 error=%v", recovered)
		}
	}()
	flushRuntime(ctx)
	if !f.holdLeader(ctx) {
		return
	}
	f.tick(ctx)
}

// leaderScript 原子地取得或续上租约：租约是自己的就续期，没人持有就占用，别人持有返回 0。
// 先 GET 再 PEXPIRE 分两步时，中间租约过期被别的节点拿走，这边的 PEXPIRE 会替别人续期、两边都以为自己是主。
const leaderScript = `local owner=redis.call('GET',KEYS[1])
if owner==ARGV[1] then redis.call('PEXPIRE',KEYS[1],ARGV[2]) return 1 end
if owner then return 0 end
redis.call('SET',KEYS[1],ARGV[1],'PX',ARGV[2])
return 1`

// holdLeader 取得或续上推送数据库日志的租约；每轮开始和每批发送前调用。
func (f *forwarder) holdLeader(ctx context.Context) bool {
	result, err := g.Redis().Do(ctx, "EVAL", leaderScript, 1, leaderKey, f.node, leaderTTL.Milliseconds())
	return err == nil && result.Int() == 1
}

func (f *forwarder) tick(ctx context.Context) {
	now := time.Now()
	if err := f.reloadTargets(ctx, now); err != nil {
		g.Log().Warningf(ctx, "读取日志外发目标失败 error=%s", safelog.DiagnosticError(err))
		return
	}
	pending, err := forward.TakePending(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "读取待外发日志登记失败 error=%s", safelog.DiagnosticError(err))
	}
	f.mu.Lock()
	for _, item := range pending {
		f.active[activeKey{item.TenantID, item.Type}] = now
	}
	if now.Sub(f.lastFullScan) >= fullScanInterval {
		f.lastFullScan = now
		f.addFullScan(ctx)
	}
	keys := make([]activeKey, 0, len(f.active))
	for key := range f.active {
		keys = append(keys, key)
	}
	f.mu.Unlock()

	// 租户在维护中时不外发它的日志、不写它的外发进度和目标状态，恢复结束后接着发（这期间新写的日志都还在）。
	inMaintenance, err := tenancy.LoadMaintenanceTenants(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "读取租户维护状态失败，本轮不外发 error=%s", safelog.DiagnosticError(err))
		return
	}
	for _, key := range keys {
		if inMaintenance.Has(key.tenantID) {
			continue
		}
		sent := f.forwardKey(ctx, key, inMaintenance)
		f.mu.Lock()
		if marked, ok := f.active[key]; ok && sent == 0 && now.Sub(marked) > activeLinger {
			delete(f.active, key)
		}
		f.mu.Unlock()
	}
}

// reloadTargets 在目标变化（版本号变了）或每分钟重新读取全部启用的目标；目标按所属租户隔离，逐个租户读。
func (f *forwarder) reloadTargets(ctx context.Context, now time.Time) error {
	version, err := g.Redis().Do(ctx, "GET", targetsVersionKey)
	if err != nil {
		return err
	}
	f.mu.Lock()
	fresh := version.String() == f.targetsVersion && now.Sub(f.targetsLoaded) < fullScanInterval && !f.targetsLoaded.IsZero()
	f.mu.Unlock()
	if fresh {
		return nil
	}
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	var targets []entity.LogForwardTarget
	for _, scope := range scopes {
		var rows []entity.LogForwardTarget
		err := tenancy.WithNewTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			return dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{TenantId: scope.Id, Enabled: true}).Scan(&rows)
		})
		if err != nil {
			return err
		}
		targets = append(targets, rows...)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if version.String() != f.targetsVersion {
		// 目标有变化（新增、改设置、重新发送）：这一轮就把各租户核对一遍，不等每分钟的全量核对。
		f.lastFullScan = time.Time{}
	}
	f.targets, f.targetsVersion, f.targetsLoaded = targets, version.String(), now
	forward.SetActive(ctx, len(targets) > 0, activeTTL)
	for id, cached := range f.senders {
		if !f.hasTarget(id) {
			_ = cached.sender.Close()
			delete(f.senders, id)
		}
	}
	return nil
}

func (f *forwarder) hasTarget(id int64) bool {
	for _, target := range f.targets {
		if target.Id == id {
			return true
		}
	}
	return false
}

// addFullScan 把所有目标覆盖的（租户、日志种类）都加进来核对一遍，调用方持锁。
func (f *forwarder) addFullScan(ctx context.Context) {
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return
	}
	for _, target := range f.targets {
		for _, scope := range scopes {
			if !covers(target, scope.Id) {
				continue
			}
			for _, logType := range jsonStrings(target.LogTypes) {
				key := activeKey{scope.Id, forward.LogType(logType)}
				if _, ok := readers[key.logType]; ok {
					if _, exists := f.active[key]; !exists {
						f.active[key] = time.Time{}
					}
				}
			}
		}
	}
}

// forwardKey 把一个（租户、日志种类）的新日志发给每个适用的目标，返回这一轮发出的条数。inMaintenance 是维护中的租户：
// 目标所属的租户在维护中时跳过这个目标（发送失败要写目标的状态）。
func (f *forwarder) forwardKey(ctx context.Context, key activeKey, inMaintenance tenancy.MaintenanceTenants) int {
	if _, ok := readers[key.logType]; !ok {
		return 0
	}
	f.mu.Lock()
	var targets []entity.LogForwardTarget
	for _, target := range f.targets {
		if !inMaintenance.Has(target.TenantId) && covers(target, key.tenantID) && containsString(jsonStrings(target.LogTypes), string(key.logType)) {
			targets = append(targets, target)
		}
	}
	f.mu.Unlock()
	total := 0
	for _, target := range targets {
		if f.backingOff(target.Id) {
			continue
		}
		for batch := 0; batch < batchesPerTick; batch++ {
			if !f.holdLeader(ctx) {
				return total
			}
			sent, err := f.forwardBatch(ctx, target, key)
			if err != nil {
				f.recordFailure(ctx, target, err)
				break
			}
			total += sent
			if sent < batchSize {
				break
			}
		}
	}
	return total
}

// forwardBatch 读一批、发出去、成功后推进进度。读写进度在租户事务里，发送在事务外。
func (f *forwarder) forwardBatch(ctx context.Context, target entity.LogForwardTarget, key activeKey) (int, error) {
	var (
		events []forward.Event
		after  cursorPosition
	)
	err := tenancy.WithNewTenantContext(ctx, key.tenantID, func(ctx context.Context, tx gdb.TX) error {
		upper, err := settledUpperTx(ctx, tx)
		if err != nil {
			return err
		}
		if after, err = loadPosition(ctx, tx, target, key); err != nil {
			return err
		}
		events, err = readBatch(ctx, tx, key.logType, key.tenantID, after, upper, batchSize, target.IncludeBodies)
		return err
	})
	if err != nil || len(events) == 0 {
		return 0, err
	}
	sender, err := f.senderFor(ctx, target)
	if err != nil {
		return 0, err
	}
	sendCtx, cancel := context.WithTimeout(ctx, forward.RequestTimeout+5*time.Second)
	defer cancel()
	if err := sender.Send(sendCtx, events); err != nil {
		f.dropSender(target.Id)
		return 0, err
	}
	last := events[len(events)-1]
	lastID := eventRowID(last.ID)
	err = tenancy.WithNewTenantContext(ctx, key.tenantID, func(ctx context.Context, tx gdb.TX) error {
		return advanceCursorTx(ctx, tx, target, key, after, cursorPosition{Time: last.Time, ID: lastID})
	})
	if err != nil {
		return 0, err
	}
	f.recordSuccess(ctx, target, key.tenantID)
	return len(events), nil
}

// settledUpperTx 返回这一批最多读到的时间点，用数据库的时钟：settleDelay 之前，并且不越过还在进行的写事务里最早的开始时间。
// 日志的完成时间是在业务事务里写的，事务提交可能晚好几秒（等锁、长事务）；只按「几秒之前」读的话，进度先越过去，
// 这条日志提交后就再也读不到了。没提交的日志完成时间不早于它所在事务的开始时间，所以读到最早的写事务开始之前就不会跳过它。
// 只读事务（备份快照）没有事务号，不挡；长时间的写事务会让外发等它结束再发。
func settledUpperTx(ctx context.Context, tx gdb.TX) (time.Time, error) {
	value, err := tx.GetValue(`SELECT LEAST(clock_timestamp(), COALESCE((
		SELECT MIN(xact_start) FROM pg_stat_activity
		 WHERE backend_xid IS NOT NULL AND datname = current_database() AND pid <> pg_backend_pid()
	), clock_timestamp())) - make_interval(secs => $1)`, settleDelay.Seconds())
	if err != nil {
		return time.Time{}, err
	}
	return value.Time(), nil
}

// advanceCursorTx 把进度从 from 推进到 to，只在进度还是读出时的样子才写：这期间「重新发送」把进度调回去了，
// 或者别的节点已经推进过，就不覆盖（这一批已经发出，最多重复，至少送达一次的语义不变）。
func advanceCursorTx(ctx context.Context, tx gdb.TX, target entity.LogForwardTarget, key activeKey, from, to cursorPosition) error {
	data := do.LogForwardCursor{TargetId: target.Id, TenantId: key.tenantID, LogType: string(key.logType), LastTime: gtime.New(to.Time), LastId: to.ID}
	if !from.Saved {
		_, err := dao.LogForwardCursor.Ctx(ctx).TX(tx).Data(data).OnConflict("target_id", "tenant_id", "log_type").InsertIgnore()
		return err
	}
	_, err := dao.LogForwardCursor.Ctx(ctx).TX(tx).
		Where(do.LogForwardCursor{TargetId: target.Id, TenantId: key.tenantID, LogType: string(key.logType), LastTime: gtime.New(from.Time), LastId: from.ID}).
		Data(do.LogForwardCursor{LastTime: data.LastTime, LastId: data.LastId}).Update()
	return err
}

// loadPosition 返回已发到的位置；没有进度时从目标的生效时间开始。
func loadPosition(ctx context.Context, tx gdb.TX, target entity.LogForwardTarget, key activeKey) (cursorPosition, error) {
	var cursor entity.LogForwardCursor
	err := dao.LogForwardCursor.Ctx(ctx).TX(tx).
		Where(do.LogForwardCursor{TargetId: target.Id, TenantId: key.tenantID, LogType: string(key.logType)}).Scan(&cursor)
	if err != nil && !pgmodel.IsNoRows(err) {
		return cursorPosition{}, err
	}
	if cursor.LastTime != nil {
		return cursorPosition{Time: cursor.LastTime.Time, ID: cursor.LastId, Saved: true}, nil
	}
	return cursorPosition{Time: target.EffectiveFrom.Time}, nil
}

func (f *forwarder) senderFor(ctx context.Context, target entity.LogForwardTarget) (forward.Sender, error) {
	f.mu.Lock()
	cached, ok := f.senders[target.Id]
	f.mu.Unlock()
	updated := target.UpdatedAt.Time
	if ok && cached.revision == target.Revision && cached.updated.Equal(updated) {
		return cached.sender, nil
	}
	config, err := targetConfig(ctx, target)
	if err != nil {
		return nil, err
	}
	sender, err := forward.NewSender(config)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	if ok {
		_ = cached.sender.Close()
	}
	f.senders[target.Id] = cachedSender{sender: sender, revision: target.Revision, updated: updated}
	f.mu.Unlock()
	return sender, nil
}

// dropSender 发送失败后丢掉缓存的连接，下次重建：Kafka 等长连接出错后不一定能自己恢复。
func (f *forwarder) dropSender(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if cached, ok := f.senders[id]; ok {
		_ = cached.sender.Close()
		delete(f.senders, id)
	}
}

func (f *forwarder) closeSenders() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, cached := range f.senders {
		_ = cached.sender.Close()
		delete(f.senders, id)
	}
}

func (f *forwarder) backingOff(id int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	state, ok := f.backoff[id]
	return ok && time.Now().Before(state.until)
}

// recordFailure 记下失败原因，按 1 秒起翻倍、最长 5 分钟退避。
func (f *forwarder) recordFailure(ctx context.Context, target entity.LogForwardTarget, err error) {
	f.mu.Lock()
	state := f.backoff[target.Id]
	if state.delay == 0 {
		state.delay = firstBackoff
	} else {
		state.delay = min(state.delay*2, maxBackoff)
	}
	state.until = time.Now().Add(state.delay)
	f.backoff[target.Id] = state
	f.mu.Unlock()
	saveTargetError(ctx, target, err)
}

// saveTargetError 记日志并把失败原因写到目标上；测试里替换掉，免得连数据库。
var saveTargetError = func(ctx context.Context, target entity.LogForwardTarget, err error) {
	message := safelog.PublicMessage(err, 500)
	g.Log().Warningf(withoutForward(ctx), "日志外发失败 target=%d error=%s", target.Id, safelog.DiagnosticError(err))
	_ = tenancy.WithNewTenantContext(ctx, target.TenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{Id: target.Id, TenantId: target.TenantId}).
			Data(do.LogForwardTarget{LastError: message.Key, LastErrorParams: i18n.ParamsJSON(message.Params), LastErrorAt: gtime.Now()}).Update()
		return err
	})
}

// saveTargetSuccess 把最近成功时间写到目标上；测试里替换掉，免得连数据库。
var saveTargetSuccess = func(ctx context.Context, target entity.LogForwardTarget) {
	err := tenancy.WithNewTenantContext(ctx, target.TenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{Id: target.Id, TenantId: target.TenantId}).
			Data(do.LogForwardTarget{LastSuccessAt: gtime.Now()}).Update()
		return err
	})
	if err != nil {
		// 只影响页面上显示的「最近成功」时间，日志已经发出去了，记一条警告。
		g.Log().Warningf(withoutForward(ctx), "写日志外发目标的最近成功时间失败 tenant=%s target=%d error=%s", target.TenantId, target.Id, safelog.DiagnosticError(err))
	}
}

// recordSuccess 清掉退避、记下最近成功时间；平台目标第一次发出某租户的日志时通知该租户管理员。
func (f *forwarder) recordSuccess(ctx context.Context, target entity.LogForwardTarget, tenantID string) {
	f.mu.Lock()
	delete(f.backoff, target.Id)
	noticeID := strconv.FormatInt(target.Id, 10) + ":" + strconv.Itoa(target.Revision) + ":" + tenantID
	needNotice := target.TenantId == consts.DefaultTenantId && tenantID != consts.DefaultTenantId && !f.notified[noticeID]
	f.mu.Unlock()
	saveTargetSuccess(ctx, target)
	if !needNotice {
		return
	}
	if err := notifyTenant(ctx, target, tenantID, "started"); err != nil {
		g.Log().Warningf(withoutForward(ctx), "给租户管理员发日志外发通知失败 tenant=%s target=%d error=%s", tenantID, target.Id, safelog.DiagnosticError(err))
		return
	}
	f.mu.Lock()
	f.notified[noticeID] = true
	f.mu.Unlock()
}

// Backlog 统计外发目标还没发出的日志条数（每个租户、每种日志最多数到 1 万条）。
func (s *Service) Backlog(ctx context.Context, id int64) ([]BacklogItem, error) {
	tenantID := bizctx.TenantID(ctx)
	var target entity.LogForwardTarget
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = loadTargetTx(ctx, tx, tenantID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return nil, err
	}
	var items []BacklogItem
	for _, scope := range scopes {
		if !covers(target, scope.Id) {
			continue
		}
		for _, logType := range jsonStrings(target.LogTypes) {
			key := activeKey{scope.Id, forward.LogType(logType)}
			if _, ok := readers[key.logType]; !ok {
				continue
			}
			var count int
			err := tenancy.WithNewTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
				after, err := loadPosition(ctx, tx, target, key)
				if err != nil {
					return err
				}
				count, err = countBacklog(ctx, tx, key.logType, scope.Id, after, backlogLimit)
				return err
			})
			if err != nil {
				return nil, err
			}
			if count > 0 {
				items = append(items, BacklogItem{TenantID: scope.Id, LogType: logType, Count: count, Capped: count >= backlogLimit})
			}
		}
	}
	return items, nil
}

// BacklogItem 是一个租户、一种日志还没发出的条数；Capped 表示超过统计上限。
type BacklogItem struct {
	TenantID string
	LogType  string
	Count    int
	Capped   bool
}

// forwardSkipKey 标记推送程序自己写的服务器日志：这些日志不再外发，避免发送失败时越写越多。
type forwardSkipKey struct{}

func withoutForward(ctx context.Context) context.Context {
	return context.WithValue(ctx, forwardSkipKey{}, true)
}

func skipsForward(ctx context.Context) bool {
	skip, _ := ctx.Value(forwardSkipKey{}).(bool)
	return skip
}
