// Package logforward 管理日志外发目标并把日志推送出去：平台目标属于默认租户，可按租户范围外发；
// 租户目标只外发本租户的日志。发送本身由 vogo/internal/logforward 完成。
package logforward

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	forward "vogo/internal/library/logforward"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

// 租户范围。
const (
	ScopeOwn      = "own"
	ScopePlatform = "platform"
	ScopeAll      = "all"
	ScopeInclude  = "include"
	ScopeExclude  = "exclude"
)

// maxScopeTenants 是「只发指定租户」「排除指定租户」最多可选的租户数。
const maxScopeTenants = 500

// SecretPurpose 绑定密文的用途：拷到别的目标或别的租户无法解密。
const SecretPurpose = "log_forward_target"

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.log_forward_target", Column: "secret_ciphertext"})
}

type Service struct{}

func New() *Service { return &Service{} }

// isPlatform 判断当前操作人是不是平台租户（默认租户）：平台目标在这里配置。
func isPlatform(ctx context.Context) bool {
	return bizctx.TenantID(ctx) == consts.DefaultTenantId
}

// List 返回当前租户的全部外发目标。
func (s *Service) List(ctx context.Context) ([]model.LogForwardTarget, error) {
	tenantID := bizctx.TenantID(ctx)
	var rows []entity.LogForwardTarget
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		return dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{TenantId: tenantID}).OrderAsc("name").Scan(&rows)
	})
	if err != nil {
		return nil, err
	}
	items := make([]model.LogForwardTarget, 0, len(rows))
	for _, row := range rows {
		item := toTargetModel(ctx, row)
		if containsString(item.LogTypes, string(forward.Runtime)) {
			item.RuntimeDropped = RuntimeDropped(ctx, row.Id)
		}
		items = append(items, item)
	}
	return items, nil
}

func toTargetModel(ctx context.Context, row entity.LogForwardTarget) model.LogForwardTarget {
	var settings forward.Settings
	_ = row.Settings.Scan(&settings)
	lastError := ""
	if row.LastError != "" {
		lastError = i18n.Stored(ctx, row.LastError, row.LastErrorParams.MustToJsonString())
	}
	return model.LogForwardTarget{
		Id: row.Id, Name: row.Name, Kind: row.Kind, Enabled: row.Enabled, LogTypes: jsonStrings(row.LogTypes),
		TenantScope: row.TenantScope, ScopeTenantIds: jsonStrings(row.ScopeTenantIds), IncludeBodies: row.IncludeBodies,
		Settings: settings, SecretSet: row.SecretCiphertext != "", Revision: row.Revision,
		EffectiveFrom: viewtime.Format(row.EffectiveFrom), LastSuccessAt: viewtime.Format(row.LastSuccessAt),
		LastError: lastError, LastErrorAt: viewtime.Format(row.LastErrorAt),
		CreatedAt: viewtime.Format(row.CreatedAt), UpdatedAt: viewtime.Format(row.UpdatedAt),
	}
}

func prepareTarget(ctx context.Context, tenantID string, id int64, in model.LogForwardTargetCreateInput, before *entity.LogForwardTarget, platform bool) (do.LogForwardTarget, error) {
	secret, cipher, err := resolveSecret(ctx, tenantID, id, in, before)
	if err != nil {
		return do.LogForwardTarget{}, err
	}
	if err := (forward.Config{Kind: forward.Kind(in.Kind), Settings: in.Settings, Secret: secret, Restricted: !platform}).Validate(); err != nil {
		return do.LogForwardTarget{}, err
	}

	return do.LogForwardTarget{
		Name: in.Name, Kind: in.Kind, Enabled: in.Enabled, LogTypes: gjson.New(in.LogTypes), TenantScope: in.TenantScope,
		ScopeTenantIds: gjson.New(in.ScopeTenantIds), IncludeBodies: in.IncludeBodies, Settings: gjson.New(in.Settings),
		SecretCiphertext: cipher, UpdatedBy: bizctx.UserID(ctx),
	}, nil
}

// Create 新建外发目标，初始版本为 1。
func (s *Service) Create(ctx context.Context, in model.LogForwardTargetCreateInput) (int64, error) {
	if err := operlog.Require(ctx); err != nil {
		return 0, err
	}
	tenantID := bizctx.TenantID(ctx)
	platform := isPlatform(ctx)
	in, err := normalizeTargetInput(ctx, in, platform)
	if err != nil {
		return 0, err
	}
	if err := requireForwardableLogs(ctx, platform, in.LogTypes); err != nil {
		return 0, err
	}
	var saved entity.LogForwardTarget
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {

		id := snowflake.GenID()

		data, err := prepareTarget(ctx, tenantID, id, in, nil, platform)
		if err != nil {
			return err
		}
		data.Id, data.TenantId, data.Revision, data.EffectiveFrom, data.CreatedBy = id, tenantID, 1, gtime.Now(), bizctx.UserID(ctx)
		if _, err := dao.LogForwardTarget.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
			return nameTaken(err)
		}

		var err2 error
		saved, err2 = loadTargetTx(ctx, tx, tenantID, id)
		return err2
	})
	if err != nil {
		return 0, err
	}
	operlog.Record(ctx, "log_forward_target", "create", strconv.FormatInt(saved.Id, 10), nil, targetAudit(&saved))
	targetsChanged(ctx)
	return saved.Id, nil
}

// Update 修改外发目标。配置变化时递增版本，停用时通知已在外发的租户。
func (s *Service) Update(ctx context.Context, in model.LogForwardTargetUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err := operlog.Require(ctx); err != nil {
		return 0, err
	}
	tenantID := bizctx.TenantID(ctx)
	platform := isPlatform(ctx)
	normalized, err := normalizeTargetInput(ctx, in.LogForwardTargetCreateInput, platform)
	in.LogForwardTargetCreateInput = normalized
	if err != nil {
		return 0, err
	}
	if err := requireForwardableLogs(ctx, platform, in.LogTypes); err != nil {
		return 0, err
	}
	var (
		saved     entity.LogForwardTarget
		before    *entity.LogForwardTarget
		stoppedAt []string
	)
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {

		current, err := loadTargetTx(ctx, tx, tenantID, in.Id)
		if err != nil {
			return err
		}
		before = &current

		id := in.Id

		data, err := prepareTarget(ctx, tenantID, id, in.LogForwardTargetCreateInput, before, platform)
		if err != nil {
			return err
		}
		changed := settingsChanged(*before, in.LogForwardTargetCreateInput)
		if changed {
			data.Revision = before.Revision + 1
			// 新加的日志种类、新纳入的租户没有发送进度，从现在开始发，不补发历史。
			data.EffectiveFrom = gtime.Now()
		}
		if in.Enabled && !before.Enabled {
			// 重新启用时从现在开始发，停用期间的日志不补发。
			if err := deleteCursorsTx(ctx, tx, *before, nil); err != nil {
				return err
			}
		}
		if _, err := dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{Id: id, TenantId: tenantID}).Data(data).Update(); err != nil {
			return nameTaken(err)
		}
		if before.Enabled && !in.Enabled {
			if stoppedAt, err = forwardedTenants(ctx, tx, *before); err != nil {
				return err
			}
		}
		var err2 error
		saved, err2 = loadTargetTx(ctx, tx, tenantID, id)
		return err2
	})
	if err != nil {
		return 0, err
	}
	operlog.Record(ctx, "log_forward_target", "update", strconv.FormatInt(saved.Id, 10), targetAudit(before), targetAudit(&saved))
	if platform && len(stoppedAt) > 0 {
		notifyStopped(ctx, saved, stoppedAt, "disabled")
	}
	targetsChanged(ctx)
	return saved.Id, nil
}

// BatchSetEnabled 启用或停用外发目标。
func (s *Service) BatchSetEnabled(ctx context.Context, ids []int64, enabled bool) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantID(ctx)
	type change struct {
		before, after entity.LogForwardTarget
		stoppedAt     []string
	}
	changes := make([]change, 0, len(ids))
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var ch change
			var err error
			if ch.before, err = loadTargetTx(ctx, tx, tenantID, id); err != nil {
				return err
			}
			if ch.before.Enabled == enabled {
				continue
			}
			if enabled {
				if err := requireForwardableLogs(ctx, isPlatform(ctx), jsonStrings(ch.before.LogTypes)); err != nil {
					return err
				}
			}
			data := do.LogForwardTarget{Enabled: enabled, Revision: ch.before.Revision + 1, UpdatedBy: bizctx.UserID(ctx)}
			if enabled {
				data.EffectiveFrom = gtime.Now()
				if err := deleteCursorsTx(ctx, tx, ch.before, nil); err != nil {
					return err
				}
			} else if ch.stoppedAt, err = forwardedTenants(ctx, tx, ch.before); err != nil {
				return err
			}
			if _, err := dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{Id: id, TenantId: tenantID}).Data(data).Update(); err != nil {
				return err
			}
			if ch.after, err = loadTargetTx(ctx, tx, tenantID, id); err != nil {
				return err
			}
			changes = append(changes, ch)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, ch := range changes {
		operlog.Record(ctx, "log_forward_target", "status", strconv.FormatInt(ch.before.Id, 10), map[string]any{"enabled": ch.before.Enabled}, map[string]any{"enabled": ch.after.Enabled})
		if isPlatform(ctx) && len(ch.stoppedAt) > 0 {
			notifyStopped(ctx, ch.after, ch.stoppedAt, "disabled")
		}
	}
	if len(changes) > 0 {
		targetsChanged(ctx)
	}
	return nil
}

// Delete 删除外发目标和它的发送进度；平台目标删除时通知已经在外发的租户。
func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	tenantID := bizctx.TenantID(ctx)
	var (
		before    entity.LogForwardTarget
		stoppedAt []string
	)
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		if before, err = loadTargetTx(ctx, tx, tenantID, id); err != nil {
			return err
		}
		if before.Enabled {
			if stoppedAt, err = forwardedTenants(ctx, tx, before); err != nil {
				return err
			}
		}
		if err := deleteCursorsTx(ctx, tx, before, nil); err != nil {
			return err
		}
		_, err = dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{Id: id, TenantId: tenantID}).Delete()
		return err
	})
	if err != nil {
		return err
	}
	operlog.Record(ctx, "log_forward_target", "delete", strconv.FormatInt(id, 10), targetAudit(&before), nil)
	if isPlatform(ctx) && len(stoppedAt) > 0 {
		notifyStopped(ctx, before, stoppedAt, "deleted")
	}
	targetsChanged(ctx)
	return nil
}

// Resend 从指定时间重新发送：清掉所选日志种类的发送进度，从这个时间之后的日志重新开始发。
func (s *Service) Resend(ctx context.Context, in model.LogForwardResendInput) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	// 页面按浏览器时区换算后传 RFC3339 时间（带时区偏移）。
	from, err := time.Parse(time.RFC3339, strings.TrimSpace(in.From))
	if err != nil || from.After(time.Now()) {
		return inputerror.Invalid("logforward.resend_time_invalid")
	}
	tenantID := bizctx.TenantID(ctx)
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		target, err := loadTargetTx(ctx, tx, tenantID, in.Id)
		if err != nil {
			return err
		}
		types := in.LogTypes
		for _, logType := range types {
			if !slices.Contains(jsonStrings(target.LogTypes), logType) {
				return inputerror.Invalid("logforward.log_type_invalid")
			}
		}
		if len(types) == 0 {
			types = jsonStrings(target.LogTypes)
		}
		if err := requireForwardableLogs(ctx, isPlatform(ctx), types); err != nil {
			return err
		}
		if err := rewindCursorsTx(ctx, tx, target, types, from); err != nil {
			return err
		}
		if slices.Contains(types, string(forward.Runtime)) {
			requestRuntimeResend(ctx, target.Id, from)
		}
		return nil
	})
	if err != nil {
		return err
	}
	operlog.Record(ctx, "log_forward_target", "resend", strconv.FormatInt(in.Id, 10), nil, map[string]any{"from": in.From, "logTypes": in.LogTypes})
	targetsChanged(ctx)
	return nil
}

// Test 用保存的配置发一条测试日志，确认地址、认证都能通。
func (s *Service) Test(ctx context.Context, id int64) error {
	tenantID := bizctx.TenantID(ctx)
	var target entity.LogForwardTarget
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = loadTargetTx(ctx, tx, tenantID, id)
		return err
	})
	if err != nil {
		return err
	}
	config, err := targetConfig(ctx, target)
	if err != nil {
		return err
	}
	sender, err := forward.NewSender(config)
	if err != nil {
		return sendFailed(ctx, err)
	}
	defer func() { _ = sender.Close() }()
	sendCtx, cancel := context.WithTimeout(ctx, forward.RequestTimeout)
	defer cancel()
	event := forward.Event{ID: "test:" + strconv.FormatInt(snowflake.GenID(), 10), Type: "test", TenantID: tenantID, Time: time.Now(),
		Fields: map[string]any{"message": i18n.Text(i18n.Default, "logforward.test_message", nil), "target": target.Name}}
	if err := sender.Send(sendCtx, []forward.Event{event}); err != nil {
		return sendFailed(ctx, err)
	}
	return nil
}

// logTypeViewCodes 是每种日志的查看权限码（运行日志只有平台目标能选，不在这里）。
var logTypeViewCodes = map[forward.LogType]string{
	forward.Operation:   "security:oper-log:list",
	forward.AdminLogin:  "security:login-log:list",
	forward.MemberLogin: "member:login-log:list",
	forward.Cron:        "system:cron:log-list",
	forward.SMS:         "sms:log:list",
	forward.Job:         "job-center:execution:list",
}

// requireForwardableLogs 要求租户目标只外发操作人自己能看的日志：保存、启用、重新发送时，所选的每种日志都要有查看权限，
// 数据范围还要是「全部数据」，因为外发的是本租户的全部日志，不按部门裁剪。只有外发管理权限、看不到这些日志的人不能借外发拿到它们。
// 平台目标不受这条限制（可以外发全部租户的日志），改为通知被外发的租户管理员（notify.go）。
func requireForwardableLogs(ctx context.Context, platform bool, logTypes []string) error {
	if platform {
		return nil
	}
	for _, logType := range logTypes {
		code, ok := logTypeViewCodes[forward.LogType(logType)]
		if !ok {
			continue
		}
		allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
		if err != nil {
			return err
		}
		if !allowed {
			return inputerror.New(consts.CodeNoPermission, "logforward.log_type_forbidden", i18n.Params{"type": i18n.M("logforward.types." + logType)})
		}
	}
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope != systemaccess.DataScopeAll {
		return inputerror.New(consts.CodeNoPermission, "logforward.full_data_scope_required")
	}
	return nil
}

func normalizeTargetInput(ctx context.Context, in model.LogForwardTargetCreateInput, platform bool) (model.LogForwardTargetCreateInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 64 {
		return in, inputerror.Invalid("logforward.name_invalid")
	}
	if !slices.Contains(forward.Kinds, forward.Kind(in.Kind)) {
		return in, inputerror.Invalid("logforward.kind_invalid")
	}
	if len(in.LogTypes) == 0 {
		return in, inputerror.Invalid("logforward.log_types_required")
	}
	types := make([]string, 0, len(in.LogTypes))
	for _, logType := range forward.AllLogTypes {
		if slices.Contains(in.LogTypes, string(logType)) {
			types = append(types, string(logType))
		}
	}
	if len(types) != len(slices.Compact(slices.Sorted(slices.Values(in.LogTypes)))) {
		return in, inputerror.Invalid("logforward.log_type_invalid")
	}
	if !platform && slices.Contains(types, string(forward.Runtime)) {
		return in, inputerror.Invalid("logforward.runtime_platform_only")
	}
	in.LogTypes = types
	in.Settings = normalizeSettings(in.Settings)
	if !platform {
		in.TenantScope, in.ScopeTenantIds = ScopeOwn, []string{}
		return in, nil
	}
	switch in.TenantScope {
	case ScopePlatform, ScopeAll:
		in.ScopeTenantIds = []string{}
	case ScopeInclude, ScopeExclude:
		ids, err := existingTenantIDs(ctx, in.ScopeTenantIds)
		if err != nil {
			return in, err
		}
		in.ScopeTenantIds = ids
	default:
		return in, inputerror.Invalid("logforward.scope_invalid")
	}
	return in, nil
}

func normalizeSettings(settings forward.Settings) forward.Settings {
	brokers := make([]string, 0, len(settings.Brokers))
	for _, broker := range settings.Brokers {
		if broker = strings.TrimSpace(broker); broker != "" {
			brokers = append(brokers, broker)
		}
	}
	settings.Brokers = brokers
	settings.Topic = strings.TrimSpace(settings.Topic)
	settings.Username = strings.TrimSpace(settings.Username)
	settings.URL = strings.TrimSpace(settings.URL)
	settings.Index = strings.TrimSpace(settings.Index)
	settings.SourceType = strings.TrimSpace(settings.SourceType)
	settings.HeaderName = strings.TrimSpace(settings.HeaderName)
	return settings
}

// existingTenantIDs 去重并确认租户都存在。
func existingTenantIDs(ctx context.Context, ids []string) ([]string, error) {
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 || len(unique) > maxScopeTenants {
		return nil, inputerror.Invalid("logforward.scope_tenants_invalid")
	}
	count, err := pgmodel.Public(ctx, dao.Tenant).WhereIn(dao.Tenant.Columns().Id, unique).WhereNull(dao.Tenant.Columns().DeletedAt).Count()
	if err != nil {
		return nil, err
	}
	if count != len(unique) {
		return nil, inputerror.Invalid("logforward.scope_tenants_invalid")
	}
	return unique, nil
}

// resolveSecret 返回校验用的明文和要保存的密文：没填新密钥且选择沿用时，解开已保存的密文。
// 改了密钥的去向（类型、地址、broker、认证方式）就要重新填写，免得把已保存的密钥发到新地址。
func resolveSecret(ctx context.Context, tenantID string, id int64, in model.LogForwardTargetCreateInput, before *entity.LogForwardTarget) (string, string, error) {
	if in.Secret == "" && in.KeepSecret && before != nil && before.SecretCiphertext != "" {
		if destinationChanged(*before, in) {
			return "", "", inputerror.Invalid("logforward.secret_reenter")
		}
		plain, err := decryptSecret(ctx, tenantID, id, before.SecretCiphertext)
		return plain, before.SecretCiphertext, err
	}
	if in.Secret == "" {
		return "", "", nil
	}
	cipher, err := envelope.EncryptText(ctx, tenantID, id, SecretPurpose, in.Secret)
	return in.Secret, cipher, err
}

func decryptSecret(ctx context.Context, tenantID string, id int64, cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	return envelope.DecryptText(ctx, tenantID, id, SecretPurpose, cipher)
}

// targetConfig 组装发送配置：租户目标走出站安全策略。
func targetConfig(ctx context.Context, target entity.LogForwardTarget) (forward.Config, error) {
	var settings forward.Settings
	if err := target.Settings.Scan(&settings); err != nil {
		return forward.Config{}, err
	}
	secret, err := decryptSecret(ctx, target.TenantId, target.Id, target.SecretCiphertext)
	if err != nil {
		return forward.Config{}, err
	}
	return forward.Config{Kind: forward.Kind(target.Kind), Settings: settings, Secret: secret, Restricted: target.TenantId != consts.DefaultTenantId}, nil
}

// destinationChanged 判断密钥的去向是否变了；topic、索引、用户名、TLS 等不影响密钥发给谁。
func destinationChanged(before entity.LogForwardTarget, in model.LogForwardTargetCreateInput) bool {
	var saved forward.Settings
	if before.Settings != nil {
		if err := before.Settings.Scan(&saved); err != nil {
			return true
		}
	}
	next := in.Settings
	return before.Kind != in.Kind || saved.URL != next.URL || !slices.Equal(saved.Brokers, next.Brokers) ||
		saved.AuthMode != next.AuthMode || saved.HeaderName != next.HeaderName || saved.SASLMechanism != next.SASLMechanism
}

func settingsChanged(before entity.LogForwardTarget, in model.LogForwardTargetCreateInput) bool {
	return before.Name != in.Name || before.Kind != in.Kind || before.Enabled != in.Enabled || before.TenantScope != in.TenantScope ||
		!slices.Equal(jsonStrings(before.LogTypes), in.LogTypes) || !slices.Equal(jsonStrings(before.ScopeTenantIds), in.ScopeTenantIds)
}

func loadTargetTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) (entity.LogForwardTarget, error) {
	var row entity.LogForwardTarget
	err := dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{Id: id, TenantId: tenantID}).Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return row, err
	}
	if row.Id == 0 {
		return row, inputerror.Invalid("logforward.target_not_found")
	}
	return row, nil
}

func nameTaken(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uk_log_forward_target_name" {
		return inputerror.Invalid("logforward.name_taken")
	}
	return err
}

// targetAudit 是交给操作日志的目标设置，不含密钥。
func targetAudit(target *entity.LogForwardTarget) map[string]any {
	if target == nil {
		return nil
	}
	return map[string]any{
		"name": target.Name, "kind": target.Kind, "enabled": target.Enabled, "logTypes": jsonStrings(target.LogTypes),
		"tenantScope": target.TenantScope, "scopeTenantIds": jsonStrings(target.ScopeTenantIds), "includeBodies": target.IncludeBodies,
		"settings": target.Settings.Map(), "secretSet": target.SecretCiphertext != "",
	}
}

// deleteCursorsTx 删除目标的发送进度（types 为空表示全部种类）。进度按日志所属租户隔离：平台目标逐个租户删。
func deleteCursorsTx(ctx context.Context, tx gdb.TX, target entity.LogForwardTarget, types []string) error {
	tenants, err := cursorTenants(ctx, target, false)
	if err != nil {
		return err
	}
	for _, tenant := range tenants {
		if err := withTenantScopeTx(ctx, tx, tenant, func() error {
			query := dao.LogForwardCursor.Ctx(ctx).TX(tx).Where(do.LogForwardCursor{TargetId: target.Id, TenantId: tenant})
			if len(types) > 0 {
				query = query.WhereIn(dao.LogForwardCursor.Columns().LogType, types)
			}
			_, err := query.Delete()
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// rewindCursorsTx 把目标在所选日志种类上的发送进度退回到 from：进度本来就更早（中间还有没发出的）时不动，
// 免得跳过积压。没有进度的按开始外发时间算。平台目标逐个覆盖的租户处理。
func rewindCursorsTx(ctx context.Context, tx gdb.TX, target entity.LogForwardTarget, types []string, from time.Time) error {
	tenants, err := cursorTenants(ctx, target, true)
	if err != nil {
		return err
	}
	for _, tenant := range tenants {
		err := withTenantScopeTx(ctx, tx, tenant, func() error {
			for _, logType := range types {
				key := activeKey{tenant, forward.LogType(logType)}
				if _, ok := readers[key.logType]; !ok {
					continue
				}
				position, err := loadPosition(ctx, tx, target, key)
				if err != nil {
					return err
				}
				if !from.Before(position.Time) {
					continue
				}
				_, err = dao.LogForwardCursor.Ctx(ctx).TX(tx).
					Data(do.LogForwardCursor{TargetId: target.Id, TenantId: tenant, LogType: logType, LastTime: gtime.New(from), LastId: 0}).
					OnConflict("target_id", "tenant_id", "log_type").Save()
				if err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// maxListedMaintenanceTenants 是提示里最多列出的维护中租户个数。
const maxListedMaintenanceTenants = 5

// cursorTenants 返回要改这个目标发送进度的租户：租户目标只有自己；平台目标是全部租户（onlyCovered 时只要租户范围覆盖的）。
// 其中有维护中的租户时拒绝：维护中的租户可能正在恢复数据，恢复事务锁着发送进度，这次请求会一直等到恢复结束；
// 也不能跳过它，否则重新启用后它会补发停用期间的日志，重新发送也会漏掉它。维护结束后再操作。
func cursorTenants(ctx context.Context, target entity.LogForwardTarget, onlyCovered bool) ([]string, error) {
	if target.TenantId != consts.DefaultTenantId {
		return []string{target.TenantId}, nil
	}
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return nil, err
	}
	maintenance, err := tenancy.LoadMaintenanceTenants(ctx)
	if err != nil {
		return nil, err
	}
	tenants := make([]string, 0, len(scopes))
	var blocked []string
	for _, scope := range scopes {
		if onlyCovered && !covers(target, scope.Id) {
			continue
		}
		if maintenance.Has(scope.Id) {
			blocked = append(blocked, scope.Id)
		}
		tenants = append(tenants, scope.Id)
	}
	if len(blocked) > 0 {
		listed := blocked[:min(len(blocked), maxListedMaintenanceTenants)]
		return nil, inputerror.Invalid("logforward.tenants_in_maintenance", i18n.Params{"tenants": strings.Join(listed, ", "), "count": len(blocked)})
	}
	return tenants, nil
}

// withTenantScopeTx 在同一事务里临时切到另一个租户的数据范围，做完再切回来。
func withTenantScopeTx(ctx context.Context, tx gdb.TX, tenant string, fn func() error) error {
	current := bizctx.TenantID(ctx)
	if tenant == current {
		return fn()
	}
	if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
		return err
	}
	fnErr := fn()
	if err := tenancy.SetTenantScopeTx(ctx, tx, current); err != nil && fnErr == nil {
		return err
	}
	return fnErr
}

// targetsChanged 通知推送程序重新读取外发目标。
func targetsChanged(ctx context.Context) {
	if _, err := g.Redis().Do(ctx, "EVAL", `redis.call('INCR',KEYS[1]) redis.call('PEXPIRE',KEYS[1],ARGV[1]) return 1`, 1, targetsVersionKey, targetsVersionTTL.Milliseconds()); err != nil {
		g.Log().Warningf(ctx, "通知日志外发目标变化失败 error=%s", safelog.DiagnosticError(err))
	}
}
