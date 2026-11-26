package jobcenter

import (
	"context"
	"encoding/json"
	"net"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/listfilter"
	coreModel "vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/agentsecret"
	"vogo/internal/service/audituser"
	systemservice "vogo/internal/service/system"
	"vogo/internal/utility/batchids"
)

const taskAgentType = "task"

func (s *Service) TaskEnvironmentOptions(ctx context.Context) ([]jobmodel.TaskEnvironmentOption, error) {
	tenantID := tenantIdFromContext(ctx)
	var rows []struct {
		Id               int64  `json:"id"`
		Code             string `json:"code"`
		Name             string `json:"name"`
		IsDefault        bool   `json:"is_default"`
		TrustedExecution bool   `json:"trusted_execution"`
	}
	err := dao.AgentRuntimeEnvironment.Ctx(ctx).As("e").
		Fields("e.id,e.code,e.name,e.is_default,c.trusted_execution").
		InnerJoin(dao.AgentConfiguration.Table()+" c", "c.tenant_id=e.tenant_id AND c.runtime_environment_id=e.id AND c.agent_type='task' AND c.status='enabled' AND c.deleted_at IS NULL").
		Where("e.tenant_id", tenantID).Where("e.status", "enabled").Where("e.deleted_at IS NULL").
		Order("e.is_default DESC,e.created_at ASC").Scan(&rows)
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.TaskEnvironmentOption, 0, len(rows))
	for _, row := range rows {
		items = append(items, jobmodel.TaskEnvironmentOption{
			Id: row.Id, Code: row.Code, Name: row.Name,
			IsDefault: row.IsDefault, TrustedExecution: row.TrustedExecution,
		})
	}
	return items, nil
}

func (s *Service) TaskAgentConfigurationList(ctx context.Context, input jobmodel.TaskAgentConfigurationListInput) (*jobmodel.TaskAgentConfigurationListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantID := tenantIdFromContext(ctx)
	model := dao.AgentConfiguration.Ctx(ctx).As("c").
		LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=c.tenant_id AND e.id=c.runtime_environment_id AND e.deleted_at IS NULL").
		Where("c.tenant_id", tenantID).Where("c.agent_type", taskAgentType).Where("c.deleted_at IS NULL")
	if input.EnvironmentId > 0 {
		model = model.Where("c.runtime_environment_id", input.EnvironmentId)
	}
	if status := strings.TrimSpace(input.Status); status != "" {
		model = model.Where("c.status", status)
	}
	filters, err := listfilter.Prepare(ctx, nil, tenantIdFromContext(ctx), "taskConfiguration", input.Filters, nil)
	if err != nil {
		return nil, err
	}
	model = filters.Apply(model)
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		entity.AgentConfiguration
		EnvironmentCode string `json:"environment_code"`
		EnvironmentName string `json:"environment_name"`
	}
	if err = model.Fields("c.*,e.code AS environment_code,e.name AS environment_name").
		Order("e.is_default DESC,e.created_at ASC").
		Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]jobmodel.TaskAgentConfigurationItem, 0, len(rows))
	for _, row := range rows {
		settings, err := taskPublicSettings(row.Settings)
		if err != nil {
			return nil, err
		}
		items = append(items, jobmodel.TaskAgentConfigurationItem{
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
				CreatedAt: taskConfigurationTime(row.CreatedAt), UpdatedAt: taskConfigurationTime(row.UpdatedAt)},
			Id: row.Id, EnvironmentId: row.RuntimeEnvironmentId,
			EnvironmentCode: row.EnvironmentCode, EnvironmentName: row.EnvironmentName,
			RouteStrategy: row.RouteStrategy, BlockStrategy: row.BlockStrategy,
			MaxConcurrency: row.MaxConcurrency, TrustedExecution: row.TrustedExecution,
			Settings: settings, Revision: row.Revision, Status: row.Status,
		})
	}
	if err := audituser.Fill(ctx, tenantID, items, func(item *jobmodel.TaskAgentConfigurationItem) *coreModel.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &jobmodel.TaskAgentConfigurationListOutput{Items: items, Total: total}, nil
}

func (s *Service) TaskAgentConfigurationSave(ctx context.Context, input jobmodel.TaskAgentConfigurationSaveInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := validateTaskAgentConfiguration(input); err != nil {
		return err
	}
	if input.TrustedExecution {
		allowed, err := systemservice.Menu().HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:job:script"})
		if err != nil {
			return err
		}
		if !allowed {
			return permissionError("启用可信执行需要脚本任务管理权限")
		}
	}
	tenantID, userID := tenantIdFromContext(ctx), userIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var existing entity.AgentConfiguration
		if err := optionalScanError(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{Id: input.Id, TenantId: tenantID, AgentType: taskAgentType}).
			LockUpdate().Scan(&existing)); err != nil {
			return err
		}
		if existing.Id == 0 {
			return businessError("Task Agent 配置不存在")
		}
		if existing.TrustedExecution && !input.TrustedExecution {
			count, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
				Where(do.JobDefinition{TenantId: tenantID, RuntimeEnvironmentId: existing.RuntimeEnvironmentId}).
				WhereIn("handler_type", trustedExecutionHandlerTypes()).
				Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return businessError("运行环境仍有脚本或命令任务，不能关闭可信执行")
			}
			// 任务改了处理器类型或运行环境后，旧快照的脚本执行仍可能在排队或重试。拒绝关闭而不是静默取消：
			// 运行中的脚本需要 Agent 配合终止，由管理员显式取消更可控；派发时还会按当前配置再复核一次。
			activeScripts, err := tx.Model(dao.JobExecution.Table()).Ctx(txCtx).
				Where(do.JobExecution{TenantId: tenantID, RuntimeEnvironmentId: existing.RuntimeEnvironmentId}).
				WhereIn("status", activeExecutionStatuses).
				WhereIn("definition_snapshot->>'handlerType'", trustedExecutionHandlerTypes()).
				Count()
			if err != nil {
				return err
			}
			if activeScripts > 0 {
				return businessError("运行环境仍有未结束的脚本或命令执行，请先取消或等待结束后再关闭可信执行")
			}
		}
		existingSettings, err := taskSettingsObject(existing.Settings)
		if err != nil {
			return err
		}
		if err = validateTaskSecretCollisions(input.Settings, existingSettings); err != nil {
			return err
		}
		settings := mergeTaskAgentSettings(input.Settings, existingSettings)
		result, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{Id: existing.Id, TenantId: tenantID}).
			Data(do.AgentConfiguration{
				RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
				MaxConcurrency: input.MaxConcurrency, TrustedExecution: input.TrustedExecution,
				Settings: gjson.New(settings), Revision: existing.Revision + 1, UpdatedBy: userID,
			}).Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return businessError("Task Agent 配置不存在")
		}
		return nil
	})
}

func (s *Service) TaskAgentConfigurationStatus(ctx context.Context, ids []int64, enabled bool) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID, userID := tenantIdFromContext(ctx), userIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var existing entity.AgentConfiguration
			if err := optionalScanError(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
				Where(do.AgentConfiguration{Id: id, TenantId: tenantID, AgentType: taskAgentType}).
				LockUpdate().Scan(&existing)); err != nil {
				return err
			}
			if existing.Id == 0 {
				return businessError("Task Agent 配置不存在")
			}
			status := "disabled"
			if enabled {
				status = "enabled"
			}
			if existing.Status == "enabled" && status == "disabled" {
				count, err := tx.Model(dao.JobExecution.Table()).Ctx(txCtx).
					Where(do.JobExecution{TenantId: tenantID, RuntimeEnvironmentId: existing.RuntimeEnvironmentId}).
					WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Count()
				if err != nil {
					return err
				}
				if count > 0 {
					return businessError("运行环境仍有进行中任务，请先终止或排空")
				}
			}
			if existing.Status == status {
				continue
			}
			result, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
				Where(do.AgentConfiguration{Id: id, TenantId: tenantID, AgentType: taskAgentType}).
				Data(do.AgentConfiguration{Status: status, Revision: existing.Revision + 1, UpdatedBy: userID}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return businessError("Task Agent 配置已被并发修改")
			}
		}
		return nil
	})
}

func validateTaskAgentConfiguration(input jobmodel.TaskAgentConfigurationSaveInput) error {
	if input.Id <= 0 || !validTaskRouteStrategy(input.RouteStrategy) || !validTaskBlockStrategy(input.BlockStrategy) {
		return inputError("Task Agent 路由或阻塞策略无效")
	}
	if input.MaxConcurrency < 1 || input.MaxConcurrency > 100000 {
		return inputError("Task Agent 最大并发必须在 1 到 100000 之间")
	}
	if input.Settings == nil {
		input.Settings = map[string]any{}
	}
	for key := range input.Settings {
		switch key {
		case "diagnosticIntervalSeconds", "diagnosticRetentionDays", "handlers", "http", "runtime":
			continue
		default:
			return inputError("Task Agent 远程配置包含 Server 保留字段")
		}
	}
	raw, err := json.Marshal(input.Settings)
	if err != nil || len(raw) > 64*1024 {
		return inputError("Task Agent 远程配置必须是不超过 64 KiB 的 JSON 对象")
	}
	if value, ok := taskIntegerSetting(input.Settings, "diagnosticIntervalSeconds"); ok && (value < 5 || value > 3600) {
		return inputError("诊断上报间隔必须在 5 到 3600 秒之间")
	}
	if value, ok := taskIntegerSetting(input.Settings, "diagnosticRetentionDays"); ok && (value < 1 || value > 365) {
		return inputError("诊断数据保留天数必须在 1 到 365 之间")
	}
	return validateTaskAgentHotSettings(input.Settings)
}

func validateTaskAgentHotSettings(settings map[string]any) error {
	if raw, exists := settings["handlers"]; exists {
		handlers, ok := raw.(map[string]any)
		if !ok || !taskKeysAllowed(handlers, "enabled", "allowedCommands", "maxOutputBytes", "killGraceSeconds") {
			return inputError("Task Agent handlers 配置包含不支持的字段")
		}
		var enabled []string
		hasEnabled := false
		if rawEnabled, exists := handlers["enabled"]; exists {
			var valid bool
			enabled, valid = taskStringSlice(rawEnabled)
			hasEnabled = true
			if !valid || len(enabled) == 0 || !taskHandlerNamesAllowed(enabled) {
				return inputError("Task Agent handlers.enabled 必须是至少包含一个受支持处理器名称的数组")
			}
		}
		if rawCommands, exists := handlers["allowedCommands"]; exists {
			commands, valid := taskStringSlice(rawCommands)
			if !valid || len(commands) > 256 {
				return inputError("Task Agent handlers.allowedCommands 必须是不超过 256 项的字符串数组，数组项不能为空")
			}
			if len(commands) == 0 && (!hasEnabled || taskStringSliceContains(enabled, "command")) {
				return inputError("Task Agent command 处理器启用或继承时，handlers.allowedCommands 不能为空")
			}
		}
		for _, key := range []string{"maxOutputBytes", "killGraceSeconds"} {
			if value, exists := handlers[key]; exists && !taskPositiveInteger(value) {
				return inputError("Task Agent handlers 数值限制必须是正整数")
			}
		}
	}
	if raw, exists := settings["http"]; exists {
		httpSettings, ok := raw.(map[string]any)
		if !ok || !taskKeysAllowed(httpSettings, "timeoutSeconds", "maxResponseBytes", "allowedCidrs") {
			return inputError("Task Agent http 配置包含不支持的字段")
		}
		for _, key := range []string{"timeoutSeconds", "maxResponseBytes"} {
			if value, exists := httpSettings[key]; exists && !taskPositiveInteger(value) {
				return inputError("Task Agent http 数值限制必须是正整数")
			}
		}
		if rawCIDRs, exists := httpSettings["allowedCidrs"]; exists {
			cidrs, valid := taskStringSlice(rawCIDRs)
			if !valid || len(cidrs) > 256 {
				return inputError("Task Agent http.allowedCidrs 必须是不超过 256 项的 CIDR 数组")
			}
			for _, cidr := range cidrs {
				if _, _, err := net.ParseCIDR(cidr); err != nil {
					return inputError("Task Agent http.allowedCidrs 包含无效 CIDR")
				}
			}
		}
	}
	if raw, exists := settings["runtime"]; exists {
		runtimeSettings, ok := raw.(map[string]any)
		if !ok || !taskKeysAllowed(runtimeSettings, "maxExecutionSeconds", "maxPayloadBytes", "maxArguments", "maxEnvironmentVariables") {
			return inputError("Task Agent runtime 配置包含不支持的字段")
		}
		for _, key := range []string{"maxExecutionSeconds", "maxPayloadBytes", "maxArguments", "maxEnvironmentVariables"} {
			if value, exists := runtimeSettings[key]; exists && !taskPositiveInteger(value) {
				return inputError("Task Agent runtime 数值限制必须是正整数")
			}
		}
	}
	return nil
}

func taskKeysAllowed(settings map[string]any, allowed ...string) bool {
	set := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		set[key] = struct{}{}
	}
	for key := range settings {
		if _, ok := set[key]; !ok {
			return false
		}
	}
	return true
}

func taskStringSlice(value any) ([]string, bool) {
	var items []string
	switch typed := value.(type) {
	case []string:
		items = append([]string(nil), typed...)
	case []any:
		items = make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				return nil, false
			}
			items = append(items, text)
		}
	default:
		return nil, false
	}
	for index := range items {
		items[index] = strings.TrimSpace(items[index])
		if items[index] == "" || len(items[index]) > 1024 {
			return nil, false
		}
	}
	return items, true
}

func taskHandlerNamesAllowed(items []string) bool {
	allowed := map[string]struct{}{"command": {}, "shell": {}, "python": {}, "nodejs": {}, "php": {}, "powershell": {}, "http": {}}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if _, ok := allowed[item]; !ok {
			return false
		}
		if _, duplicated := seen[item]; duplicated {
			return false
		}
		seen[item] = struct{}{}
	}
	return true
}

func taskStringSliceContains(items []string, expected string) bool {
	for _, item := range items {
		if item == expected {
			return true
		}
	}
	return false
}

func taskPositiveInteger(value any) bool {
	parsed, ok := taskIntegerValue(value)
	return ok && parsed > 0
}

func taskIntegerValue(value any) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case float64:
		if typed == float64(int64(typed)) {
			return int64(typed), true
		}
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil
	}
	return 0, false
}

func taskPublicSettings(value *gjson.Json) (map[string]any, error) {
	settings, err := taskSettingsObject(value)
	if err != nil {
		return nil, err
	}
	for key := range settings {
		if strings.HasPrefix(key, "__vogo") {
			delete(settings, key)
		}
	}
	return settings, nil
}

func taskSettingsObject(value *gjson.Json) (map[string]any, error) {
	result := make(map[string]any)
	if value == nil || strings.TrimSpace(value.String()) == "" {
		return result, nil
	}
	if err := json.Unmarshal([]byte(value.String()), &result); err != nil {
		return nil, err
	}
	return result, nil
}

func validateTaskSecretCollisions(public, stored map[string]any) error {
	value, exists := stored[agentsecret.ConfigurationSecretSettingsKey]
	if !exists {
		return nil
	}
	var envelope struct {
		Items []struct {
			Key string `json:"key"`
		} `json:"items"`
	}
	raw, err := json.Marshal(value)
	if err != nil || json.Unmarshal(raw, &envelope) != nil {
		return businessError("Agent 敏感配置存储格式无效")
	}
	for _, item := range envelope.Items {
		if _, collision := public[item.Key]; collision {
			return inputError("Task Agent 远程配置与敏感配置不能使用相同的键")
		}
	}
	return nil
}

func mergeTaskAgentSettings(public, stored map[string]any) map[string]any {
	result := make(map[string]any, len(public)+4)
	for key, value := range public {
		result[key] = value
	}
	for key, value := range stored {
		if strings.HasPrefix(key, "__vogo") {
			result[key] = value
		}
	}
	return result
}

func taskIntegerSetting(settings map[string]any, key string) (int, bool) {
	value, exists := settings[key]
	if !exists {
		return 0, false
	}
	switch typed := value.(type) {
	case int:
		return typed, true
	case float64:
		if typed == float64(int(typed)) {
			return int(typed), true
		}
	case json.Number:
		parsed, err := typed.Int64()
		return int(parsed), err == nil
	}
	return 0, true
}

func validTaskRouteStrategy(value string) bool {
	switch value {
	case "first", "last", "round_robin", "random", "consistent_hash", "lfu", "lru", "failover", "busyover", "sharding_broadcast":
		return true
	default:
		return false
	}
}

func validTaskBlockStrategy(value string) bool {
	switch value {
	case "serial", "discard_later", "cover_early":
		return true
	default:
		return false
	}
}

func taskConfigurationTime(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Time.UTC().Format("2006-01-02T15:04:05Z07:00")
}
