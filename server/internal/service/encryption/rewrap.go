package encryption

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
)

const (
	// rewrapStatusKey 是重新加密任务的进度（JSON）；全平台只跑一个的锁见 rewrap_lock.go。
	rewrapStatusKey = "vogo:encryption:rewrap:status"
	// rewrapConflictRounds 是同一批行写回时发现被别人改过、重新读出来再加密的最多轮数。每一轮都要正好又赶上一次保存才会用掉，
	// 正常一两轮就结束；用完仍写不进去说明有程序在不停改写这些行，任务报错停下，不无限重试。
	rewrapConflictRounds = 10
)

// rewrapSettleWait 是换主密钥后至少隔多久才开始扫描：其他 Server 节点每 5 秒重新读一次加密配置，读到之前还会用旧主密钥写密文，
// 正在处理的请求也可能晚一点才提交。扫描过的表里之后又写进旧主密钥的密文，统计不到，删掉这把历史主密钥后就再也解不开。
// 30 秒是 5 秒加上请求里单条语句的最长时间后取的整数。测试改成 0。
var rewrapSettleWait = 30 * time.Second

// 测试改成很小的值来验证分段、分批接得上。
var (
	// rewrapBatch 是每批最多重新加密的行数（一个短事务里逐行改写）。
	rewrapBatch = 500
	// rewrapScanRows 是每批最多检查的行数：从上一批的位置按主键往后数这么多行，只在这一段里找含信封的行。
	// 不限范围时，含信封的行很少（如开了两步验证的会员）或没有，一条语句要把整个租户的表扫完才凑得够一批：
	// 1000 万条投递记录的租户按 payload::text LIKE 找一批要 1.5 到 1.8 秒，超过后台单条语句 1 秒的合格线。
	// 1 万行一段，一条语句最多读 1 万行，和孤儿巡检分批的行数一致。
	rewrapScanRows = 10000
)

// RewrapStatus 是最近一次重新加密任务的进度和结果。Remaining 是扫描完时各主密钥（按信封里的标识）还剩的信封数。
type RewrapStatus struct {
	State      string           `json:"state"`
	StartedAt  string           `json:"startedAt"`
	FinishedAt string           `json:"finishedAt,omitempty"`
	StartedBy  string           `json:"startedBy"`
	Fields     int              `json:"fields"`
	Done       int              `json:"done"`
	Rows       int64            `json:"rows"`
	Rewrapped  int64            `json:"rewrapped"`
	Failed     int64            `json:"failed"`
	LastError  string           `json:"lastError,omitempty"`
	Remaining  map[string]int64 `json:"remaining"`
}

// 重新加密任务的状态取值。
const (
	RewrapRunning  = "running"
	RewrapFinished = "finished"
	RewrapFailed   = "failed"
)

// StartRewrap 启动重新加密任务：扫描全部登记的加密字段，把信封换成用当前主密钥加密数据密钥，并统计各主密钥还剩多少信封。
// 全平台同时只跑一个。
func StartRewrap(ctx context.Context) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	settings, err := loadSettings(ctx)
	if err != nil {
		return err
	}
	if settings.Current == nil {
		return envelope.ErrMasterKeyMissing
	}
	lock, err := acquireRewrapLock(ctx)
	if err != nil {
		return err
	}
	if lock == nil {
		return inputerror.Invalid("encryption.rewrap_running")
	}
	status := &RewrapStatus{State: RewrapRunning, StartedAt: time.Now().UTC().Format(time.RFC3339), StartedBy: bizctx.Username(ctx),
		Fields: len(envelope.Fields()), Remaining: map[string]int64{}}
	saveRewrapStatus(ctx, status)
	operlog.Record(ctx, "encryption_settings", "rewrap", settingsKey, nil, map[string]any{"current": settings.Current.Ref().String()})
	go func() {
		ctx, release := lock.keep(gctx.NeverDone(ctx))
		defer release()
		runRewrap(ctx, settings, status)
	}()
	return nil
}

// GetRewrapStatus 返回最近一次重新加密任务的状态；没跑过返回 nil。进度记着「运行中」、锁却没有人持有时，说明跑任务的 Server 进程
// 已经退出（或丢了锁、自己停下），任务不会再有进展：按失败返回并写明原因，管理员可以重新开始。
func GetRewrapStatus(ctx context.Context) (*RewrapStatus, error) {
	status, err := loadRewrapStatus(ctx)
	if err != nil || status == nil || status.State != RewrapRunning {
		return status, err
	}
	held, err := rewrapLockHeld(ctx)
	if err != nil || held {
		return status, err
	}
	// 任务结束时先写最终状态、再放锁，读到「运行中」之后它可能正好结束，或者又开始了新的一次，所以再读一次。
	startedAt := status.StartedAt
	if status, err = loadRewrapStatus(ctx); err != nil || status == nil || status.State != RewrapRunning || status.StartedAt != startedAt {
		return status, err
	}
	status.State, status.LastError = RewrapFailed, i18n.T(ctx, "encryption.rewrap_interrupted", nil)
	return status, nil
}

func loadRewrapStatus(ctx context.Context) (*RewrapStatus, error) {
	value, err := g.Redis().Do(ctx, "GET", rewrapStatusKey)
	if err != nil || value.IsNil() {
		return nil, err
	}
	var status RewrapStatus
	if err := json.Unmarshal(value.Bytes(), &status); err != nil {
		return nil, err
	}
	return &status, nil
}

func saveRewrapStatus(ctx context.Context, status *RewrapStatus) {
	value, _ := json.Marshal(status)
	if _, err := g.Redis().Do(ctx, "SET", rewrapStatusKey, string(value)); err != nil {
		g.Log().Warningf(ctx, "保存重新加密进度失败 error=%s", safelog.DiagnosticError(err))
	}
}

func runRewrap(ctx context.Context, settings envelope.Settings, status *RewrapStatus) {
	waitContext(ctx, settleWait(settings, time.Now()))
	rewrapper := envelope.NewRewrapper(settings)
	tenants, err := allTenantIDs(ctx)
	if err == nil {
		for _, field := range envelope.Fields() {
			if err = rewrapField(ctx, rewrapper, field, tenants, status); err != nil {
				break
			}
			status.Done++
			saveRewrapStatus(ctx, status)
		}
	}
	if ctx.Err() != nil {
		// 锁丢了：别的节点可能已经开始新的一次，不能再写进度。
		g.Log().Warningf(ctx, "重新加密任务丢了锁，已停下 rows=%d rewrapped=%d failed=%d", status.Rows, status.Rewrapped, status.Failed)
		return
	}
	status.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	status.State = RewrapFinished
	if err != nil {
		status.State, status.LastError = RewrapFailed, safelog.PublicText(err.Error(), 300)
		g.Log().Warningf(ctx, "重新加密任务失败 error=%s", safelog.DiagnosticError(err))
	} else {
		g.Log().Infof(ctx, "重新加密任务完成 rows=%d rewrapped=%d failed=%d", status.Rows, status.Rewrapped, status.Failed)
	}
	saveRewrapStatus(ctx, status)
}

// settleWait 返回离最近一次换主密钥满 rewrapSettleWait 还差多久。换下时间是保存配置的那个节点记的，
// 两个节点时钟不一致时也最多等 rewrapSettleWait。
func settleWait(settings envelope.Settings, now time.Time) time.Duration {
	var wait time.Duration
	for _, config := range settings.History {
		retiredAt, err := time.Parse(time.RFC3339, config.RetiredAt)
		if err != nil {
			continue
		}
		wait = max(wait, retiredAt.Add(rewrapSettleWait).Sub(now))
	}
	return min(wait, rewrapSettleWait)
}

// waitContext 等一段时间，ctx 取消时提前返回。
func waitContext(ctx context.Context, wait time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(wait):
	}
}

// allTenantIDs 返回全部租户，包括已删除、还能从回收站恢复的：它们的密文也要改用新主密钥，
// 否则删掉历史主密钥后恢复出来就解不开。
func allTenantIDs(ctx context.Context) ([]string, error) {
	values, err := pgmodel.Public(ctx, dao.Tenant).Unscoped().Fields(dao.Tenant.Columns().Id).OrderAsc(dao.Tenant.Columns().Id).Array()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(values))
	for _, value := range values {
		ids = append(ids, value.String())
	}
	return ids, nil
}

// rewrapField 逐个租户（平台表只在平台租户下）扫描一个字段。
func rewrapField(ctx context.Context, rewrapper *envelope.Rewrapper, field envelope.Field, allTenants []string, status *RewrapStatus) error {
	tenants := allTenants
	if field.Platform {
		tenants = []string{consts.DefaultTenantId}
	}
	for _, tenant := range tenants {
		if err := waitTenantMaintenanceEnded(ctx, tenant); err != nil {
			return err
		}
		if err := rewrapTenantField(ctx, rewrapper, field, tenant, status); err != nil {
			return gerror.Wrapf(err, "%s.%s tenant %s", field.Table, field.Column, tenant)
		}
	}
	return nil
}

// rewrapMaintenanceWait 是租户在维护中时重新加密每隔多久再看一次。
const rewrapMaintenanceWait = 5 * time.Second

// waitTenantMaintenanceEnded 在租户维护中时等维护解除再改写它的密文（维护期间可能正在恢复）：恢复事务锁着它的行，现在改要等恢复提交；
// 跳过它接着做别的租户，任务最后标成完成，这个租户的密文却还是旧主密钥加密的，删掉旧主密钥后就解不开。
func waitTenantMaintenanceEnded(ctx context.Context, tenant string) error {
	for {
		inMaintenance, err := tenancy.InMaintenance(ctx, tenant)
		if err != nil || !inMaintenance {
			return err
		}
		if waitContext(ctx, rewrapMaintenanceWait); ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

// rewrapTenantField 按主键分段扫描（每段最多 rewrapScanRows 行），读出段里含信封的行，重新加密后写回；
// 业务密文不变，所以不需要知道信封绑定的对象。每批最多改写 rewrapBatch 行，段里没改完的下一批接着改。
func rewrapTenantField(ctx context.Context, rewrapper *envelope.Rewrapper, field envelope.Field, tenant string, status *RewrapStatus) error {
	var after any
	for {
		var (
			rows  gdb.Result
			upper *gvar.Var
		)
		err := inTenantData(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			var err error
			if upper, err = rewrapScanUpper(ctx, tx, field, tenant, after); err != nil {
				return err
			}
			rows, err = envelopeRowsModel(ctx, tx, field, tenant, after, upper).OrderAsc(field.Key).Limit(rewrapBatch).All()
			return err
		})
		if err != nil {
			return err
		}
		if err := rewrapRows(ctx, rewrapper, field, tenant, rows, status); err != nil {
			return err
		}
		switch {
		case len(rows) == rewrapBatch:
			// 这一段里可能还有含信封的行，从改到的最后一行接着找。
			after = rows[len(rows)-1][field.Key].Val()
		case upper.IsNil():
			// 这一段已经到了表尾。
			return nil
		default:
			after = upper.Val()
		}
		saveRewrapStatus(ctx, status)
	}
}

// inTenantData 在一个新的短事务里访问一个租户的数据。已删除的租户也要扫，直接按编号进入它的数据范围（不经「租户存在」检查）。
func inTenantData(ctx context.Context, tenant string, run func(ctx context.Context, tx gdb.TX) error) error {
	return tenancy.WithResolvedTenantContext(ctx, tenancy.ScopeInfo{Id: tenant}, gdb.PropagationRequiresNew, run)
}

// rewrapRows 重新加密一批行并写回。加密可能要调用外部 KMS，放在事务外；写回只改内容还和读到时一样的行，
// 期间被别人保存过的行重新读出来再加密，不会用旧内容盖掉刚保存的新内容。
func rewrapRows(ctx context.Context, rewrapper *envelope.Rewrapper, field envelope.Field, tenant string, rows gdb.Result, status *RewrapStatus) error {
	status.Rows += int64(len(rows))
	for round := 0; len(rows) > 0; round++ {
		if round == rewrapConflictRounds {
			return gerror.Newf("%d 行在重新加密期间不断被改写，写回 %d 次都没有成功", len(rows), rewrapConflictRounds)
		}
		writes := make([]*rowRewrite, 0, len(rows))
		for _, row := range rows {
			rewrite, err := rewrapRow(ctx, rewrapper, field, row)
			if err != nil {
				return err
			}
			if !rewrite.changed() {
				status.add(rewrite.tally)
				continue
			}
			writes = append(writes, rewrite)
		}
		if err := writeRewrapped(ctx, field, tenant, writes); err != nil {
			return err
		}
		stale := make([]any, 0)
		for _, rewrite := range writes {
			if rewrite.written {
				status.add(rewrite.tally)
			} else {
				stale = append(stale, rewrite.key)
			}
		}
		if len(stale) == 0 {
			return nil
		}
		err := inTenantData(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			var err error
			rows, err = envelopeRowsModel(ctx, tx, field, tenant, nil, nil).WhereIn(field.Key, stale).OrderAsc(field.Key).All()
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// writeRewrapped 在一个短事务里写回一批行，只改内容还和读到时一样的；没改到的（被别人改过或删掉了）written 为 false。
func writeRewrapped(ctx context.Context, field envelope.Field, tenant string, writes []*rowRewrite) error {
	if len(writes) == 0 {
		return nil
	}
	return inTenantData(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, rewrite := range writes {
			// 登记的字段分布在各模块的表里，没有对应的 do 结构体，按「列名, 值」单列更新。
			result, err := tenantFieldModel(ctx, tx, field, tenant).Data(field.Column, rewrite.updated).
				Where(field.Key, rewrite.key).Where(field.Column+"::text = ?", rewrite.original).Update()
			if err != nil {
				return err
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			rewrite.written = affected > 0
		}
		return nil
	})
}

// rewrapScanUpper 返回这一段扫描的上界：主键大于 after 的第 rewrapScanRows 行的主键（按主键索引数行，不读表里的列）；
// 剩下的行不到这么多时返回空，这一段扫到表尾。
func rewrapScanUpper(ctx context.Context, tx gdb.TX, field envelope.Field, tenant string, after any) (*gvar.Var, error) {
	query := tenantFieldModel(ctx, tx, field, tenant).Fields(field.Key)
	if after != nil {
		query = query.WhereGT(field.Key, after)
	}
	return query.OrderAsc(field.Key).Limit(rewrapScanRows-1, 1).Value()
}

// envelopeRowsModel 返回这一段（主键大于 after、不超过 upper；upper 为空时到表尾）里含信封的行的查询。
// 内容一律按 ::text 读出，写回时用同样的文字核对这一行有没有被改过（jsonb 列经驱动转换后的文字可能和库里的不同）。
func envelopeRowsModel(ctx context.Context, tx gdb.TX, field envelope.Field, tenant string, after any, upper *gvar.Var) *gdb.Model {
	query := tenantFieldModel(ctx, tx, field, tenant).Fields(field.Key, field.Column+"::text AS "+field.Column)
	if field.JSON {
		query = query.Where(field.Column+"::text LIKE ?", "%"+envelope.Prefix+"%")
	} else {
		query = query.WhereLike(field.Column, envelope.Prefix+"%")
	}
	if after != nil {
		query = query.WhereGT(field.Key, after)
	}
	if !upper.IsNil() {
		query = query.WhereLTE(field.Key, upper.Val())
	}
	return query
}

// tenantFieldModel 返回一个字段所在表的查询：租户业务表带上租户条件。shared 下的表是按 tenant_id 分区的父表，
// 只靠行级安全过滤时数据库规划查询要把所有租户的分区都过一遍、全部加锁；带上租户条件只读这个租户的分区。
func tenantFieldModel(ctx context.Context, tx gdb.TX, field envelope.Field, tenant string) *gdb.Model {
	query := tx.Model(field.Table).Ctx(ctx).Unscoped()
	if !field.Platform {
		query = query.Where("tenant_id", tenant)
	}
	return query
}

// rewrapTally 是一行里各信封的处理结果，这一行写回成功（或不用写回）后才并入任务进度：写回时发现行已被改过的那次不算。
type rewrapTally struct {
	rewrapped int64
	failed    int64
	lastError string
	remaining map[string]int64
}

// add 把一行的处理结果并入任务进度。
func (s *RewrapStatus) add(tally rewrapTally) {
	s.Rewrapped += tally.rewrapped
	s.Failed += tally.failed
	if tally.lastError != "" {
		s.LastError = tally.lastError
	}
	for ref, count := range tally.remaining {
		s.Remaining[ref] += count
	}
}

// rowRewrite 是一行重新加密前后的内容。
type rowRewrite struct {
	key      any
	original string
	updated  string
	tally    rewrapTally
	// written：已经写回。
	written bool
}

func (r *rowRewrite) changed() bool { return r.updated != r.original }

// rewrapRow 重新加密一行里的全部信封，只算出新内容，不写库。JSON 解析不了的行保留原样，计为失败。
func rewrapRow(ctx context.Context, rewrapper *envelope.Rewrapper, field envelope.Field, row gdb.Record) (*rowRewrite, error) {
	original := row[field.Column].String()
	rewrite := &rowRewrite{key: row[field.Key].Val(), original: original, updated: original, tally: rewrapTally{remaining: map[string]int64{}}}
	if !field.JSON || envelope.IsEnvelope(original) {
		rewrite.updated, _ = rewrapString(ctx, rewrapper, original, &rewrite.tally)
		return rewrite, nil
	}
	decoder := json.NewDecoder(strings.NewReader(original))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		rewrite.tally.failed++
		return rewrite, nil
	}
	value, changed := walkJSON(ctx, rewrapper, value, &rewrite.tally)
	if !changed {
		return rewrite, nil
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	rewrite.updated = strings.TrimSpace(buf.String())
	return rewrite, nil
}

// walkJSON 把 JSON 里所有信封字符串重新加密。
func walkJSON(ctx context.Context, rewrapper *envelope.Rewrapper, value any, tally *rewrapTally) (any, bool) {
	switch typed := value.(type) {
	case string:
		if !envelope.IsEnvelope(typed) {
			return typed, false
		}
		return rewrapString(ctx, rewrapper, typed, tally)
	case map[string]any:
		changed := false
		for key, item := range typed {
			next, itemChanged := walkJSON(ctx, rewrapper, item, tally)
			typed[key], changed = next, changed || itemChanged
		}
		return typed, changed
	case []any:
		changed := false
		for i, item := range typed {
			next, itemChanged := walkJSON(ctx, rewrapper, item, tally)
			typed[i], changed = next, changed || itemChanged
		}
		return typed, changed
	default:
		return value, false
	}
}

// rewrapString 重新加密一个信封并按结果统计；解不开的保留原样，计入失败和它原来的主密钥。
func rewrapString(ctx context.Context, rewrapper *envelope.Rewrapper, value string, tally *rewrapTally) (string, bool) {
	result, changed, err := rewrapper.Rewrap(ctx, value)
	if err != nil {
		tally.failed++
		tally.lastError = safelog.PublicText(err.Error(), 300)
		result = value
	} else if changed {
		tally.rewrapped++
	}
	if refs, inspectErr := envelope.Inspect(result); inspectErr == nil {
		for _, ref := range refs {
			tally.remaining[ref.String()]++
		}
	}
	return result, changed
}

// RemoveHistory 删除一把历史主密钥。只有在它进入历史之后跑完过一次重新加密、且统计里它已经没有信封时才能删，
// 否则删掉以后这些信封再也解不开。
func RemoveHistory(ctx context.Context, ref, password, code string) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	if err := VerifyOperator(ctx, password, code); err != nil {
		return err
	}
	before, err := loadSettings(ctx)
	if err != nil {
		return err
	}
	status, err := GetRewrapStatus(ctx)
	if err != nil {
		return err
	}
	after := before
	after.History = nil
	removed := false
	for _, config := range before.History {
		if config.Ref().String() != ref {
			after.History = append(after.History, config)
			continue
		}
		if status == nil || status.State != RewrapFinished || status.StartedAt < config.RetiredAt || status.Remaining[ref] > 0 {
			return inputerror.Invalid("encryption.history_in_use")
		}
		removed = true
	}
	if !removed {
		return inputerror.Invalid("encryption.history_not_found")
	}
	userID := bizctx.UserID(ctx)
	err = tenancy.WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		return saveSettingsIfUnchangedTx(ctx, tx, before, after, userID)
	})
	if err != nil {
		return err
	}
	envelope.Invalidate()
	operlog.Record(ctx, "encryption_settings", "remove_history", settingsKey, map[string]any{"history": ref}, nil)
	return nil
}
