// Package diagnostic 是后台的「性能诊断」：按需采集性能剖析（pprof），列出、解析、下载和删除。
// Server中心 → Server诊断只采 Server 实例（仅平台）；Agent中心 → Agent诊断只采本租户的 Agent。两边按对象类型分开，
// 互相看不到对方的采集。采集、存储和解析在 internal/library/diagnostics；这里负责权限、对象校验和接口数据。
package diagnostic

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/diagnostics"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

// Item 是列表里的一次采集。
type Item struct {
	diagnostics.Record
	DisplayStatus diagnostics.Status
	Error         string
	ExpiresAt     time.Time
}

// CollectInput 是发起采集的参数。
type CollectInput struct {
	TargetType   diagnostics.TargetType
	TargetID     string
	ProfileTypes []diagnostics.ProfileType
	Seconds      int
}

// Download 是一次采集的打包文件（zip，最大 32 MiB）。
type Download struct {
	Content  []byte
	FileName string
}

var fileNameUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// requireAccess 要求操作人有「全部数据」范围（诊断按租户整体管理，与 Agent 管理一致）；Server 实例只有平台能采、能看。
func requireAccess(ctx context.Context, targetType diagnostics.TargetType) (string, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	if targetType == diagnostics.TargetServer && !validation.IsPlatformTenant(tenantID) {
		return "", inputerror.New(consts.CodeNoPermission, "diagnostics.server_platform_only")
	}
	if targetType != diagnostics.TargetServer && targetType != diagnostics.TargetAgent {
		return "", inputerror.Invalid("diagnostics.target_type_invalid")
	}
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return "", err
	}
	if scope.Scope != systemaccess.DataScopeAll {
		return "", inputerror.New(consts.CodeNoPermission, "diagnostics.all_data_scope_required")
	}
	return tenantID, nil
}

// List 返回本租户这一类对象的采集，失败原因按查看人的语言翻译，发起人显示为账号名称。
func List(ctx context.Context, targetType diagnostics.TargetType) ([]Item, error) {
	tenantID, err := requireAccess(ctx, targetType)
	if err != nil {
		return nil, err
	}
	records, err := diagnostics.DefaultStore.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	items := make([]Item, 0, len(records))
	for _, record := range records {
		if record.TargetType == targetType {
			items = append(items, toItem(ctx, record, now))
		}
	}
	audits := make([]model.AuditInfo, len(items))
	for index, item := range items {
		audits[index].CreatedBy = item.CreatedBy
	}
	if err := audituser.Fill(ctx, tenantID, audits, func(info *model.AuditInfo) *model.AuditInfo { return info }); err != nil {
		return nil, err
	}
	for index := range items {
		items[index].CreatedByName = audits[index].CreatedByName
	}
	return items, nil
}

func toItem(ctx context.Context, record diagnostics.Record, now time.Time) Item {
	item := Item{Record: record, DisplayStatus: record.DisplayStatus(now), ExpiresAt: record.CreatedAt.Add(diagnostics.Retention)}
	switch {
	case record.ErrorKey != "":
		item.Error = i18n.T(ctx, record.ErrorKey, record.ErrorParams)
		if record.ErrorText != "" {
			item.Error = i18n.T(ctx, "diagnostics.error_with_detail", i18n.Params{"reason": item.Error, "detail": record.ErrorText})
		}
	case item.DisplayStatus == diagnostics.StatusExpired && record.Status == diagnostics.StatusPending:
		item.Error = i18n.T(ctx, "diagnostics.error_not_picked_up", nil)
	case item.DisplayStatus == diagnostics.StatusExpired:
		item.Error = i18n.T(ctx, "diagnostics.error_not_finished", nil)
	}
	return item
}

// Collect 校验对象后登记一次采集，交给对象领取。返回采集编号。
func Collect(ctx context.Context, input CollectInput) (string, error) {
	tenantID, err := requireAccess(ctx, input.TargetType)
	if err != nil {
		return "", err
	}
	types, seconds, err := normalizeRequest(input.ProfileTypes, input.Seconds)
	if err != nil {
		return "", err
	}
	target, err := findTarget(ctx, tenantID, input.TargetType, input.TargetID)
	if err != nil {
		return "", err
	}
	if !target.Online {
		return "", inputerror.Invalid("diagnostics.target_offline", i18n.Params{"name": target.Name})
	}
	if err := ensureCapacity(ctx, tenantID); err != nil {
		return "", err
	}
	now := time.Now()
	record := diagnostics.Record{
		ID: strconv.FormatInt(snowflake.GenID(), 10), TenantID: tenantID, TargetType: input.TargetType,
		TargetID: input.TargetID, TargetName: target.Name, ProfileTypes: types, Seconds: seconds,
		Status: diagnostics.StatusPending, CreatedBy: bizctx.UserID(ctx), CreatedAt: now,
		Deadline: diagnostics.DeadlineFor(now, types, seconds),
	}
	if err := diagnostics.DefaultStore.Create(ctx, record); err != nil {
		return "", err
	}
	// 记录提交后才交给对象领取：提交前领取的话，别的节点上的对象读不到这条记录。
	tenancy.AfterCommit(ctx, func(ctx context.Context) {
		if err := diagnostics.Enqueue(ctx, diagnostics.RequestFor(record)); err != nil {
			g.Log().Warningf(ctx, "诊断采集请求登记失败 tenant=%s id=%s error=%s", tenantID, record.ID, safelog.DiagnosticError(err))
			if failErr := diagnostics.DefaultStore.Fail(ctx, tenantID, record.ID, i18n.M("diagnostics.error_collect_failed"), ""); failErr != nil {
				g.Log().Warningf(ctx, "诊断采集失败状态写入失败 tenant=%s id=%s error=%s", tenantID, record.ID, safelog.DiagnosticError(failErr))
			}
		}
	})
	return record.ID, nil
}

// normalizeRequest 整理剖析类型并校验时长：有按时长采集的类型时没填用默认 30 秒，只有快照类型时记 0。
func normalizeRequest(profileTypes []diagnostics.ProfileType, seconds int) ([]diagnostics.ProfileType, int, error) {
	types, ok := diagnostics.NormalizeTypes(profileTypes)
	if !ok {
		return nil, 0, inputerror.Invalid("diagnostics.profile_type_invalid")
	}
	if !diagnostics.AnyTimed(types) {
		return types, 0, nil
	}
	if seconds == 0 {
		return types, diagnostics.DefaultSeconds, nil
	}
	if seconds < diagnostics.MinSeconds || seconds > diagnostics.MaxSeconds {
		return nil, 0, inputerror.Invalid("diagnostics.seconds_out_of_range",
			i18n.Params{"min": diagnostics.MinSeconds, "max": diagnostics.MaxSeconds})
	}
	return types, seconds, nil
}

// ensureCapacity 限制一个租户同时进行的采集数，避免一次点出很多份剖析拖慢目标进程。先在请求事务里拿这个租户的发起锁
// （事务结束才放），同时发起的请求排队，后一个能数到前一个刚写的记录，不会先数后插一起超过上限。
func ensureCapacity(ctx context.Context, tenantID string) error {
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "diagnostics:start:"+tenantID)
		return err
	})
	if err != nil {
		return err
	}
	records, err := diagnostics.DefaultStore.List(ctx, tenantID)
	if err != nil {
		return err
	}
	now, inFlight := time.Now(), 0
	for _, record := range records {
		if record.InFlight(now) {
			inFlight++
		}
	}
	if inFlight >= diagnostics.MaxInFlightPerTenant {
		return inputerror.Invalid("diagnostics.too_many_in_flight", i18n.Params{"limit": diagnostics.MaxInFlightPerTenant})
	}
	return nil
}

// load 读取操作人所在租户的一条这一类对象的采集。
func load(ctx context.Context, targetType diagnostics.TargetType, id string) (diagnostics.Record, error) {
	tenantID, err := requireAccess(ctx, targetType)
	if err != nil {
		return diagnostics.Record{}, err
	}
	return loadRecord(ctx, tenantID, targetType, id)
}

// loadRecord 读取租户的一条采集：对象类型不符的按不存在处理（Agent 页面看不到 Server 的采集，反之亦然），
// Server 实例的采集只有平台能看到。
func loadRecord(ctx context.Context, tenantID string, targetType diagnostics.TargetType, id string) (diagnostics.Record, error) {
	if !diagnostics.ValidID(id) {
		return diagnostics.Record{}, inputerror.Invalid("diagnostics.not_found")
	}
	record, err := diagnostics.DefaultStore.Load(ctx, tenantID, id)
	if errors.Is(err, diagnostics.ErrNotFound) {
		return diagnostics.Record{}, inputerror.Invalid("diagnostics.not_found")
	}
	if err != nil {
		return diagnostics.Record{}, err
	}
	if record.TargetType != targetType ||
		(record.TargetType == diagnostics.TargetServer && !validation.IsPlatformTenant(tenantID)) {
		return diagnostics.Record{}, inputerror.Invalid("diagnostics.not_found")
	}
	return record, nil
}

// loadDone 读取一条已完成的采集。
func loadDone(ctx context.Context, targetType diagnostics.TargetType, id string) (diagnostics.Record, error) {
	record, err := load(ctx, targetType, id)
	if err != nil {
		return record, err
	}
	if record.Status != diagnostics.StatusDone {
		return record, inputerror.Invalid("diagnostics.not_ready")
	}
	return record, nil
}

// Analyze 解析一次采集里的一种剖析：sampleIndex 小于 0 时用剖析的默认取值；协程剖析另外按调用栈列出协程数。
func Analyze(ctx context.Context, targetType diagnostics.TargetType, id string, profileType diagnostics.ProfileType, sampleIndex int) (Item, *diagnostics.Analysis, error) {
	record, err := loadDone(ctx, targetType, id)
	if err != nil {
		return Item{}, nil, err
	}
	if !record.HasType(profileType) {
		return Item{}, nil, inputerror.Invalid("diagnostics.profile_type_not_collected")
	}
	data, err := diagnostics.DefaultStore.OpenProfile(ctx, record.TenantID, record.ID, profileType)
	if errors.Is(err, diagnostics.ErrNotFound) {
		return Item{}, nil, inputerror.Invalid("diagnostics.not_found")
	}
	if err != nil {
		return Item{}, nil, err
	}
	analysis, err := diagnostics.Analyze(bytes.NewReader(data), sampleIndex, profileType == diagnostics.ProfileGoroutine)
	if err != nil {
		g.Log().Warningf(ctx, "解析诊断文件失败 tenant=%s id=%s type=%s error=%s", record.TenantID, record.ID, profileType, safelog.DiagnosticError(err))
		return Item{}, nil, inputerror.Invalid("diagnostics.parse_failed")
	}
	return toItem(ctx, record, time.Now()), analysis, nil
}

// Open 返回一次采集的打包文件，文件名含对象名和采集时间。
func Open(ctx context.Context, targetType diagnostics.TargetType, id string) (Download, error) {
	record, err := loadDone(ctx, targetType, id)
	if err != nil {
		return Download{}, err
	}
	content, err := diagnostics.DefaultStore.ReadBundle(ctx, record.TenantID, record.ID)
	if errors.Is(err, diagnostics.ErrNotFound) {
		return Download{}, inputerror.Invalid("diagnostics.not_found")
	}
	if err != nil {
		return Download{}, err
	}
	name := fileNameUnsafe.ReplaceAllString(record.TargetName, "_")
	if name == "" || name == "_" {
		name = string(record.TargetType) + "-" + record.TargetID
	}
	return Download{Content: content, FileName: name + "-" + record.CreatedAt.Format("20060102-150405") + ".zip"}, nil
}

// Delete 删除采集；还没被领取的在提交后撤回请求。
func Delete(ctx context.Context, targetType diagnostics.TargetType, ids []string) error {
	for _, id := range ids {
		record, err := load(ctx, targetType, id)
		if err != nil {
			return err
		}
		if err := diagnostics.DefaultStore.Delete(ctx, record.TenantID, record.ID); err != nil {
			return err
		}
		tenancy.AfterCommit(ctx, func(ctx context.Context) {
			if err := diagnostics.Withdraw(ctx, diagnostics.RequestFor(record)); err != nil {
				g.Log().Warningf(ctx, "撤回诊断采集请求失败，等它过期 tenant=%s id=%s error=%s", record.TenantID, record.ID, safelog.DiagnosticError(err))
			}
		})
	}
	return nil
}
