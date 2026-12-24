package config

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/portalread"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

// settings 返回当前租户在指定页面可维护的配置及其生效值。
// 平台级配置只对平台租户可见；租户没有设置的可继承配置显示平台值。
func (s *Service) settings(ctx context.Context, page string) ([]model.ConfigSetting, error) {
	tenant := bizctx.TenantIDOrDefault(ctx)
	var defs []Definition
	var own map[string]string
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		admin, err := systemaccess.CurrentPlatformAdminTx(ctx, tx)
		if err != nil {
			return err
		}
		defs = slices.DeleteFunc(visibleDefinitions(tenant, admin), func(def Definition) bool { return settingPage(def) != page })
		keys := make([]string, 0, len(defs))
		for _, def := range defs {
			keys = append(keys, def.Key)
		}
		own, err = configValuesTx(ctx, tx, tenant, keys)
		return err
	})
	if err != nil {
		return nil, err
	}
	brandLocked, err := s.brandLocked(ctx, tenant)
	if err != nil {
		return nil, err
	}
	// 租户需要平台的值：没有自己设置的可继承配置、受平台约束的配置，以及套餐不允许修改的品牌设置。
	platformKeys := make([]string, 0, len(defs))
	for _, def := range defs {
		_, customized := own[def.Key]
		locked := brandLocked && def.Group == BrandGroup
		if tenant != consts.DefaultTenantId && ((def.Inherit && !customized) || def.TenantLimit != "" || locked) {
			platformKeys = append(platformKeys, def.Key)
		}
	}
	platform := map[string]string{}
	if len(platformKeys) > 0 {
		if platform, err = s.platformValues(ctx, platformKeys); err != nil {
			return nil, err
		}
	}
	settings := make([]model.ConfigSetting, 0, len(defs))
	for _, def := range defs {
		setting := model.ConfigSetting{
			Key: def.Key, Group: def.Group, Name: i18n.T(ctx, NameKey(def.Key), nil), Remark: i18n.T(ctx, RemarkKey(def.Key), nil),
			Kind: string(def.Kind), Value: def.Default, DefaultValue: def.Default, Min: def.Min, Max: def.Max,
			Options: localizedOptions(ctx, def), Inherit: def.Inherit && tenant != consts.DefaultTenantId,
			Source: model.ConfigSourceDefault,
		}
		if def.Key == UploadAntivirusEnabledKey && antivirusRequired() {
			setting.Locked, setting.Value, setting.DefaultValue = true, "true", "true"
			setting.Remark = i18n.T(ctx, "config.antivirus_required", nil)
		} else if brandLocked && def.Group == BrandGroup {
			setting.Locked = true
			if value, ok := platform[def.Key]; ok {
				setting.Value, setting.Source = value, model.ConfigSourcePlatform
			}
		} else if value, ok := own[def.Key]; ok {
			setting.Value, setting.Source = value, model.ConfigSourceCustom
		} else if value, ok := platform[def.Key]; ok && def.Inherit {
			setting.Value, setting.Source = value, model.ConfigSourcePlatform
		}
		if tenant != consts.DefaultTenantId && def.TenantLimit != "" {
			setting = def.withTenantLimit(setting, def.platformValue(platform))
		}
		if def.Kind == KindSecret {
			// 密文配置只说明是否设置，不返回内容（库里是密文，也不返回）。
			setting.SecretSet = setting.Source == model.ConfigSourceCustom
			setting.Value, setting.DefaultValue = "", ""
		}
		settings = append(settings, setting)
	}
	return settings, nil
}

// CheckMfaRequirement 在业务事务和操作人复核前实测本机，并确认其他在线节点的报告仍然有效。
func CheckMfaRequirement(ctx context.Context) error {
	p := envelope.Probe(ctx)
	if p.Status != envelope.ProbeOK {
		// 探测失败已由 Probe 记录脱敏诊断。未配置不属于故障，只在拦截操作时记一条。
		if p.Status == envelope.ProbeUnconfigured {
			g.Log().Warningf(ctx, "二次验证操作已拦截 node=local status=%s", p.Status)
		}
		return inputerror.Invalid("auth.mfa_not_supported")
	}
	nodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "读取主密钥探测结果失败 error=%s", safelog.DiagnosticError(err))
		return inputerror.Invalid("auth.mfa_not_supported")
	}
	for _, n := range nodes {
		if n.IsCurrent() {
			continue
		}
		status := n.ProbeState(p.Ref)
		if status != envelope.ProbeOK {
			check, reason := "", ""
			if status == envelope.ProbeFail {
				check, reason = n.Probe.Check, n.Probe.Reason
			}
			g.Log().Warningf(ctx, "其他在线节点无法确认二次验证可用 node=%d status=%s check=%s reason=%s", n.NodeID, status, check, reason)
			return inputerror.Invalid("auth.mfa_not_supported")
		}
	}
	return nil
}

// UpdateSettings 在一个事务里保存整页配置，任一项无效时全部不写入；保存后应用进程级配置。
func (s *Service) UpdateSettings(ctx context.Context, in model.ConfigUpdateInput) error {
	tenant := bizctx.TenantIDOrDefault(ctx)
	changed := make([]string, 0, len(in.Values)+len(in.Reset))
	for key, value := range in.Values {
		def, err := writableDefinition(tenant, key)
		if err != nil {
			return err
		}
		if err := def.Validate(value); err != nil {
			return err
		}
		changed = append(changed, key)
	}
	for _, key := range in.Reset {
		if _, err := writableDefinition(tenant, key); err != nil {
			return err
		}
		if _, ok := in.Values[key]; ok {
			return inputerror.Invalid("config.save_and_reset_conflict")
		}
		changed = append(changed, key)
	}
	if len(changed) == 0 {
		return nil
	}
	if in.Values[AdminMfaRequiredKey] == "true" || in.Values[MemberMfaRequiredKey] == "true" {
		if err := CheckMfaRequirement(ctx); err != nil {
			return err
		}
	}
	if err := s.checkTenantLimits(ctx, tenant, in.Values); err != nil {
		return err
	}
	if err := s.checkCustomBrandAllowed(ctx, tenant, in.Values); err != nil {
		return err
	}
	if err := s.checkObservabilitySettings(ctx, tenant, in); err != nil {
		return err
	}
	if err := s.checkPlatformRuntimeSettings(ctx, tenant, in); err != nil {
		return err
	}
	if err := s.checkAntivirusSettings(ctx, tenant, in); err != nil {
		return err
	}
	if err := checkIPAllowlistSetting(ctx, in); err != nil {
		return err
	}
	if err := checkIPBlocklistSetting(ctx, in); err != nil {
		return err
	}
	backupStorage, err := s.prepareBackupStorageSetting(ctx, tenant, in)
	if err != nil {
		return err
	}
	stored, err := encryptSecretValues(ctx, tenant, in.Values)
	if err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)
	err = tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		// changed 同时包含保存和重置的键。连同其他配置一起提交时也必须整批拒绝。
		if slices.Contains(changed, DeletedDataViewModeKey) {
			admin, err := systemaccess.CurrentPlatformAdminTx(ctx, tx)
			if err != nil {
				return err
			}
			if !admin {
				return inputerror.New(consts.CodeNoPermission, "config.platform_admin_only")
			}
		}
		if backupStorage != nil {
			if err := backupStorageGuard.CheckTx(ctx, tx, backupStorage.id, backupStorage.fingerprint); err != nil {
				return err
			}
		}
		if err := recordConfigChangesTx(ctx, tx, tenant, in); err != nil {
			return err
		}
		for key, value := range stored {
			def, _ := DefinitionFor(key)
			if err := s.UpsertForTenantTx(ctx, tx, UpsertRuntimeValueInput{
				TenantId: tenant, Key: key, Value: value, Name: i18n.Text(i18n.Default, NameKey(key), nil), Group: def.Group,
				Type: string(def.Kind), Sort: definitionSort(key), UserId: userId,
			}); err != nil {
				return err
			}
		}
		if len(in.Reset) == 0 {
			return nil
		}
		// 恢复默认就是不再自定义：直接删除，不留可在回收站「恢复」的旧值。
		_, err := dao.SysConfig.Ctx(ctx).TX(tx).Unscoped().Where(do.SysConfig{TenantId: tenant}).WhereIn("key", in.Reset).Delete()
		return err
	})
	if err != nil {
		return err
	}
	for _, key := range changed {
		if isObservabilityKey(key) || isPlatformRuntimeKey(key) {
			continue
		}
		if err := s.ApplyRuntimeChange(ctx, key); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(changed, isPlatformRuntimeKey) {
		// 配置已经保存：本机读不到时其他服务器照样在一分钟内的定时刷新里读到，这里只记日志。
		if err := s.refreshPlatformRuntime(ctx); err != nil {
			g.Log().Warningf(ctx, "刷新平台运行参数失败 error=%s", safelog.DiagnosticError(err))
		}
	}
	if slices.ContainsFunc(changed, isObservabilityKey) {
		// 配置已经保存：端口被占用等原因没能生效时不算保存失败，原因显示在页面的「当前生效状态」里。
		if err := s.applyObservability(ctx); err != nil {
			g.Log().Warningf(ctx, "应用指标与链路追踪配置失败 error=%s", safelog.DiagnosticError(err))
		}
	}
	// 协议、官网开关等参数也显示在官网上。
	portalread.Invalidate(ctx, tenant)
	for _, key := range changed {
		if def, _ := DefinitionFor(key); def.Group == BrandGroup || def.Group == FooterGroup {
			s.InvalidatePublicProfile(ctx, tenant)
			break
		}
	}
	return nil
}

// encryptSecretValues 返回要写进库里的值：密文配置换成密文，其余原样。
func encryptSecretValues(ctx context.Context, tenant string, values map[string]string) (map[string]string, error) {
	stored := make(map[string]string, len(values))
	for key, value := range values {
		if def, _ := DefinitionFor(key); def.Kind == KindSecret {
			cipher, err := encryptConfigSecret(ctx, tenant, key, value)
			if err != nil {
				return nil, err
			}
			value = cipher
		}
		stored[key] = value
	}
	return stored, nil
}

func visibleDefinitions(tenant string, platformAdmin bool) []Definition {
	return slices.DeleteFunc(Definitions(), func(def Definition) bool {
		return (def.Platform && tenant != consts.DefaultTenantId) ||
			(def.Key == DeletedDataViewModeKey && !platformAdmin)
	})
}

func writableDefinition(tenant, key string) (Definition, error) {
	def, ok := DefinitionFor(key)
	if !ok {
		return Definition{}, inputerror.Invalid("config.item_not_found", i18n.Params{"key": key})
	}
	if def.Platform && tenant != consts.DefaultTenantId {
		return Definition{}, newPlatformConfigError()
	}
	return def, nil
}

// definitionSort 是配置在所属分组里的顺序，从 1 开始。
func definitionSort(key string) int {
	sort := 0
	group := definitionByKey[key].Group
	for _, def := range definitions {
		if def.Group != group {
			continue
		}
		sort++
		if def.Key == key {
			return sort
		}
	}
	return 0
}

func (s *Service) tenantValues(ctx context.Context, tenant string, keys []string) (map[string]string, error) {
	values := map[string]string{}
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		values, err = configValuesTx(ctx, tx, tenant, keys)
		return err
	})
	return values, err
}

// PlatformValues 在独立的平台事务中批量读取平台配置（不套默认值，库里没有的键不在结果里），调用方在租户事务里也能用。
func (s *Service) PlatformValues(ctx context.Context, keys []string) (map[string]string, error) {
	return s.platformValues(ctx, keys)
}

// platformValues 在独立的平台事务中批量读取平台配置，不改变调用方事务的租户上下文。
func (s *Service) platformValues(ctx context.Context, keys []string) (map[string]string, error) {
	scope, err := tenancy.GetTenantScope(ctx, consts.DefaultTenantId)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	err = tenancy.WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		values, err = configValuesTx(ctx, tx, consts.DefaultTenantId, keys)
		return err
	})
	return values, err
}

func configValuesTx(ctx context.Context, tx gdb.TX, tenant string, keys []string) (map[string]string, error) {
	rows, err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: tenant, Status: 1}).WhereIn("key", keys).Fields("key,value").All()
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row["key"].String()] = row["value"].String()
	}
	return values, nil
}

// localizedOptions 返回下拉、多选配置的选项和按请求语言翻译好的名称。
func localizedOptions(ctx context.Context, def Definition) []model.ConfigOption {
	options := make([]model.ConfigOption, 0, len(def.Options))
	for _, value := range def.Options {
		options = append(options, model.ConfigOption{Value: value, Label: i18n.T(ctx, OptionKey(def.Key, value), nil)})
	}
	return options
}

// Groups 返回出现在这些配置里的分组，按配置页的分组顺序，标题按请求语言翻译。
func (s *Service) Groups(ctx context.Context, settings []model.ConfigSetting) []model.ConfigGroup {
	present := make(map[string]bool, len(ConfigGroups))
	for _, setting := range settings {
		present[setting.Group] = true
	}
	groups := make([]model.ConfigGroup, 0, len(present))
	for _, group := range ConfigGroups {
		if present[group] {
			groups = append(groups, model.ConfigGroup{Key: group, Title: i18n.T(ctx, GroupKey(group), nil)})
		}
	}
	return groups
}
