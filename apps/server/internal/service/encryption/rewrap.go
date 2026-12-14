package encryption

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
)

const (
	// rewrapStatusKey、rewrapLockKey：重新加密任务的进度（JSON）和全平台只跑一个的锁。
	rewrapStatusKey = "vogo:encryption:rewrap:status"
	rewrapLockKey   = "vogo:encryption:rewrap:lock"
	rewrapLockTTL   = 120
	// rewrapBatch 是每批读取的行数。
	rewrapBatch = 500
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
	locked, err := g.Redis().Do(ctx, "SET", rewrapLockKey, nodeName(), "NX", "EX", rewrapLockTTL)
	if err != nil {
		return err
	}
	if locked.IsNil() {
		return inputerror.Invalid("encryption.rewrap_running")
	}
	status := &RewrapStatus{State: RewrapRunning, StartedAt: time.Now().UTC().Format(time.RFC3339), StartedBy: bizctx.Username(ctx),
		Fields: len(envelope.Fields()), Remaining: map[string]int64{}}
	saveRewrapStatus(ctx, status)
	operlog.Record(ctx, "encryption_settings", "rewrap", settingsKey, nil, map[string]any{"current": settings.Current.Ref().String()})
	go runRewrap(gctx.NeverDone(ctx), settings, status)
	return nil
}

// GetRewrapStatus 返回最近一次重新加密任务的状态；没跑过返回 nil。
func GetRewrapStatus(ctx context.Context) (*RewrapStatus, error) {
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
	defer func() {
		_, _ = g.Redis().Do(ctx, "DEL", rewrapLockKey)
	}()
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
		if err := rewrapTenantField(ctx, rewrapper, field, tenant, status); err != nil {
			return fmt.Errorf("%s.%s tenant %s: %w", field.Table, field.Column, tenant, err)
		}
	}
	return nil
}

// rewrapTenantField 按主键分批读出含信封的行，逐行重新加密后写回；业务密文不变，所以不需要知道信封绑定的对象。
func rewrapTenantField(ctx context.Context, rewrapper *envelope.Rewrapper, field envelope.Field, tenant string, status *RewrapStatus) error {
	var after any
	for {
		var rows gdb.Result
		// 已删除的租户也要扫，直接按编号进入它的数据范围（不经「租户存在」检查）。
		err := tenancy.Service().WithResolvedTenantContext(ctx, tenancy.ScopeInfo{Id: tenant}, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
			query := tenantFieldModel(ctx, tx, field, tenant).Fields(field.Key, field.Column)
			if field.JSON {
				query = query.Where(field.Column+"::text LIKE ?", "%"+envelope.Prefix+"%")
			} else {
				query = query.WhereLike(field.Column, envelope.Prefix+"%")
			}
			if after != nil {
				query = query.WhereGT(field.Key, after)
			}
			var err error
			rows, err = query.OrderAsc(field.Key).Limit(rewrapBatch).All()
			if err != nil || len(rows) == 0 {
				return err
			}
			for _, row := range rows {
				if err := rewrapRow(ctx, tx, rewrapper, field, tenant, row, status); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(rows) < rewrapBatch {
			return nil
		}
		after = rows[len(rows)-1][field.Key].Val()
		_, _ = g.Redis().Do(ctx, "EXPIRE", rewrapLockKey, rewrapLockTTL)
		saveRewrapStatus(ctx, status)
	}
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

func rewrapRow(ctx context.Context, tx gdb.TX, rewrapper *envelope.Rewrapper, field envelope.Field, tenant string, row gdb.Record, status *RewrapStatus) error {
	status.Rows++
	original := row[field.Column].String()
	updated, changed := original, false
	if field.JSON && !envelope.IsEnvelope(original) {
		decoder := json.NewDecoder(strings.NewReader(original))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			status.Failed++
			return nil
		}
		value, changed = walkJSON(ctx, rewrapper, value, status)
		if changed {
			var buf bytes.Buffer
			encoder := json.NewEncoder(&buf)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(value); err != nil {
				return err
			}
			updated = strings.TrimSpace(buf.String())
		}
	} else {
		updated, changed = rewrapString(ctx, rewrapper, original, status)
	}
	if !changed {
		return nil
	}
	// 登记的字段分布在各模块的表里，没有对应的 do 结构体，按「列名, 值」单列更新。
	_, err := tenantFieldModel(ctx, tx, field, tenant).Data(field.Column, updated).
		Where(field.Key, row[field.Key].Val()).Update()
	return err
}

// walkJSON 把 JSON 里所有信封字符串重新加密。
func walkJSON(ctx context.Context, rewrapper *envelope.Rewrapper, value any, status *RewrapStatus) (any, bool) {
	switch typed := value.(type) {
	case string:
		if !envelope.IsEnvelope(typed) {
			return typed, false
		}
		return rewrapString(ctx, rewrapper, typed, status)
	case map[string]any:
		changed := false
		for key, item := range typed {
			next, itemChanged := walkJSON(ctx, rewrapper, item, status)
			typed[key], changed = next, changed || itemChanged
		}
		return typed, changed
	case []any:
		changed := false
		for i, item := range typed {
			next, itemChanged := walkJSON(ctx, rewrapper, item, status)
			typed[i], changed = next, changed || itemChanged
		}
		return typed, changed
	default:
		return value, false
	}
}

var statusMu sync.Mutex

// rewrapString 重新加密一个信封并按结果统计；解不开的保留原样，计入失败和它原来的主密钥。
func rewrapString(ctx context.Context, rewrapper *envelope.Rewrapper, value string, status *RewrapStatus) (string, bool) {
	result, changed, err := rewrapper.Rewrap(ctx, value)
	statusMu.Lock()
	defer statusMu.Unlock()
	if err != nil {
		status.Failed++
		status.LastError = safelog.PublicText(err.Error(), 300)
		result = value
	} else if changed {
		status.Rewrapped++
	}
	if refs, inspectErr := envelope.Inspect(result); inspectErr == nil {
		for _, ref := range refs {
			status.Remaining[ref.String()]++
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
	err = tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		return saveSettingsTx(ctx, tx, after, userID)
	})
	if err != nil {
		return err
	}
	envelope.Invalidate()
	operlog.Record(ctx, "encryption_settings", "remove_history", settingsKey, map[string]any{"history": ref}, nil)
	return nil
}
