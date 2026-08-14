package agentmanager

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	coreService "vogo/internal/service"
	"vogo/utility"
)

func (s *Service) RuntimeEnvironmentList(ctx context.Context, input agentmodel.RuntimeEnvironmentListInput) (*agentmodel.RuntimeEnvironmentListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	return runtimeEnvironmentList(ctx, g.DB(), tenantID, input)
}

type runtimeEnvironmentModelSource interface {
	Model(tableNameOrStruct ...any) *gdb.Model
}

func runtimeEnvironmentList(ctx context.Context, source runtimeEnvironmentModelSource, tenantID string, input agentmodel.RuntimeEnvironmentListInput) (*agentmodel.RuntimeEnvironmentListOutput, error) {
	page, pageSize := normalizePage(input.Page, input.PageSize)
	model := source.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(ctx).As("e").
		Fields(`e.id,e.code,e.name,e.description,e.is_default,e.status,e.updated_at,
			COUNT(n.id) AS node_count,
			COUNT(n.id) FILTER (WHERE n.status='online') AS online_count`).
		LeftJoin(dao.AgentNode.Table()+" n", "n.tenant_id=e.tenant_id AND n.runtime_environment_id=e.id AND n.deleted_at IS NULL").
		Where("e.tenant_id", tenantID).Where("e.deleted_at IS NULL").
		Group("e.id,e.code,e.name,e.description,e.is_default,e.status,e.updated_at")
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where("e.code ILIKE ? OR e.name ILIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if status := strings.TrimSpace(input.Status); status != "" {
		model = model.Where("e.status", status)
	}
	totalModel := source.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(ctx).As("e").Where("e.tenant_id", tenantID).Where("e.deleted_at IS NULL")
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		totalModel = totalModel.Where("e.code ILIKE ? OR e.name ILIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if status := strings.TrimSpace(input.Status); status != "" {
		totalModel = totalModel.Where("e.status", status)
	}
	total, err := totalModel.Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Id          int64       `json:"id"`
		Code        string      `json:"code"`
		Name        string      `json:"name"`
		Description string      `json:"description"`
		IsDefault   bool        `json:"is_default"`
		Status      string      `json:"status"`
		NodeCount   int         `json:"node_count"`
		OnlineCount int         `json:"online_count"`
		UpdatedAt   *gtime.Time `json:"updated_at"`
	}
	if err = model.Order("e.is_default DESC,e.created_at ASC").Page(page, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.RuntimeEnvironmentItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, agentmodel.RuntimeEnvironmentItem{
			Id: row.Id, TenantId: tenantID, Code: row.Code, Name: row.Name, Description: row.Description,
			IsDefault: row.IsDefault, Status: row.Status, NodeCount: row.NodeCount,
			OnlineCount: row.OnlineCount, UpdatedAt: formatDBTime(row.UpdatedAt),
		})
	}
	return &agentmodel.RuntimeEnvironmentListOutput{Items: items, Total: total}, nil
}

func (s *Service) PlatformTenantOptions(ctx context.Context) ([]agentmodel.PlatformTenantOption, error) {
	if err := requirePlatformRuntimeAccess(tenantIDFromContext(ctx)); err != nil {
		return nil, err
	}
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	var rows []struct {
		Id     string `json:"id"`
		Name   string `json:"name"`
		Status int    `json:"status"`
	}
	if err := g.DB().Model("public.tenant").Ctx(ctx).
		Fields("id,name,status").Where("deleted_at IS NULL").
		Order("sort ASC,created_at ASC").Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.PlatformTenantOption, 0, len(rows))
	for _, row := range rows {
		items = append(items, agentmodel.PlatformTenantOption{Id: row.Id, Name: row.Name, Status: row.Status})
	}
	return items, nil
}

func (s *Service) PlatformRuntimeEnvironmentList(ctx context.Context, input agentmodel.PlatformRuntimeEnvironmentListInput) (*agentmodel.RuntimeEnvironmentListOutput, error) {
	tenantID, err := platformRuntimeTenantFromContext(ctx, input.TenantId)
	if err != nil {
		return nil, err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	var output *agentmodel.RuntimeEnvironmentListOutput
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var listErr error
		output, listErr = runtimeEnvironmentList(txCtx, tx, tenantID, input.RuntimeEnvironmentListInput)
		return listErr
	})
	return output, err
}

func (s *Service) RuntimeEnvironmentOptions(ctx context.Context) ([]agentmodel.RuntimeEnvironmentOption, error) {
	tenantID := tenantIDFromContext(ctx)
	var rows []struct {
		Id               int64  `json:"id"`
		Code             string `json:"code"`
		Name             string `json:"name"`
		IsDefault        bool   `json:"is_default"`
		TrustedExecution bool   `json:"trusted_execution"`
	}
	if err := dao.AgentRuntimeEnvironment.Ctx(ctx).As("e").
		Fields("e.id,e.code,e.name,e.is_default,COALESCE(c.trusted_execution,false) AS trusted_execution").
		LeftJoin(dao.AgentConfiguration.Table()+" c", "c.tenant_id=e.tenant_id AND c.runtime_environment_id=e.id AND c.agent_type='task' AND c.status='enabled' AND c.deleted_at IS NULL").
		Where("e.tenant_id", tenantID).Where("e.status", "enabled").Where("e.deleted_at IS NULL").
		Order("e.is_default DESC,e.created_at ASC").Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.RuntimeEnvironmentOption, 0, len(rows))
	for _, row := range rows {
		items = append(items, agentmodel.RuntimeEnvironmentOption{
			Id: row.Id, Code: row.Code, Name: row.Name, IsDefault: row.IsDefault, TrustedExecution: row.TrustedExecution,
		})
	}
	return items, nil
}

func (s *Service) RuntimeEnvironmentSave(ctx context.Context, input agentmodel.RuntimeEnvironmentSaveInput) (int64, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	return s.runtimeEnvironmentSave(ctx, tenantIDFromContext(ctx), input)
}

func (s *Service) PlatformRuntimeEnvironmentSave(ctx context.Context, input agentmodel.PlatformRuntimeEnvironmentSaveInput) (int64, error) {
	tenantID, err := platformRuntimeTenantFromContext(ctx, input.TenantId)
	if err != nil {
		return 0, err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	return s.runtimeEnvironmentSave(ctx, tenantID, input.RuntimeEnvironmentSaveInput)
}

func (s *Service) runtimeEnvironmentSave(ctx context.Context, tenantID string, input agentmodel.RuntimeEnvironmentSaveInput) (int64, error) {
	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if !safeEnvironmentCodePattern.MatchString(input.Code) {
		return 0, adminInputError("运行环境编码不合法")
	}
	if input.Name == "" || len([]rune(input.Name)) > 128 {
		return 0, adminInputError("运行环境名称不合法")
	}
	if len([]rune(input.Description)) > 2000 {
		return 0, adminInputError("运行环境描述不能超过 2000 个字符")
	}
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}
	if input.Id == 0 {
		input.Id = utility.GenID()
		err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
			if _, err := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).Data(do.AgentRuntimeEnvironment{
				Id: input.Id, TenantId: tenantID, Code: input.Code, Name: input.Name,
				Description: input.Description, IsDefault: false, Status: status,
				CreatedBy: userID, UpdatedBy: userID,
			}).Insert(); err != nil {
				return err
			}
			_, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Data(do.AgentConfiguration{
				Id: utility.GenID(), TenantId: tenantID, RuntimeEnvironmentId: input.Id,
				AgentType: agentmodel.AgentTypeTask, RouteStrategy: "round_robin", BlockStrategy: "serial",
				MaxConcurrency: 100, TrustedExecution: false,
				Settings: gjson.New(map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}),
				Revision: 1, Status: status, CreatedBy: userID, UpdatedBy: userID,
			}).Insert()
			return err
		})
		return input.Id, err
	}
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var row entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.Id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return adminBusinessError("运行环境不存在")
		}
		if row.Code != input.Code {
			return adminBusinessError("运行环境编码用于 Agent 证书身份，创建后不能修改")
		}
		if row.Status == "enabled" && status == "disabled" {
			if err := ensureNoActiveEnvironmentExecutions(txCtx, tx, tenantID, row.Id); err != nil {
				return err
			}
		}
		_, err := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: row.Id, TenantId: tenantID}).
			Data(do.AgentRuntimeEnvironment{Name: input.Name, Description: input.Description, Status: status, UpdatedBy: userID}).Update()
		return err
	})
	return input.Id, err
}

func (s *Service) RuntimeEnvironmentStatus(ctx context.Context, input agentmodel.RuntimeEnvironmentStatusInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	return s.runtimeEnvironmentStatus(ctx, tenantIDFromContext(ctx), input)
}

func (s *Service) PlatformRuntimeEnvironmentStatus(ctx context.Context, input agentmodel.PlatformRuntimeEnvironmentStatusInput) error {
	tenantID, err := platformRuntimeTenantFromContext(ctx, input.TenantId)
	if err != nil {
		return err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return err
	}
	return s.runtimeEnvironmentStatus(ctx, tenantID, input.RuntimeEnvironmentStatusInput)
}

func (s *Service) runtimeEnvironmentStatus(ctx context.Context, tenantID string, input agentmodel.RuntimeEnvironmentStatusInput) error {
	if err := ensurePositiveID(input.Id, "运行环境 ID"); err != nil {
		return err
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var row entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.Id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return adminBusinessError("运行环境不存在")
		}
		status := "disabled"
		if input.Enabled {
			status = "enabled"
		} else if err := ensureNoActiveEnvironmentExecutions(txCtx, tx, tenantID, row.Id); err != nil {
			return err
		}
		_, err := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: row.Id, TenantId: tenantID}).
			Data(do.AgentRuntimeEnvironment{Status: status, UpdatedBy: userIDFromContext(ctx)}).Update()
		return err
	})
}

func (s *Service) RuntimeEnvironmentDelete(ctx context.Context, id int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	return s.runtimeEnvironmentDelete(ctx, tenantIDFromContext(ctx), id)
}

func (s *Service) PlatformRuntimeEnvironmentDelete(ctx context.Context, tenantID string, id int64) error {
	resolvedTenantID, err := platformRuntimeTenantFromContext(ctx, tenantID)
	if err != nil {
		return err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return err
	}
	return s.runtimeEnvironmentDelete(ctx, resolvedTenantID, id)
}

func (s *Service) runtimeEnvironmentDelete(ctx context.Context, tenantID string, id int64) error {
	if err := ensurePositiveID(id, "运行环境 ID"); err != nil {
		return err
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var row entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return adminBusinessError("运行环境不存在")
		}
		if row.IsDefault {
			return adminBusinessError("默认运行环境不能删除")
		}
		for table, message := range map[string]string{
			dao.AgentNode.Table():                 "运行环境仍有 Agent 节点",
			dao.AgentCertificateAuthority.Table(): "运行环境仍有 mTLS CA",
			dao.JobDefinition.Table():             "运行环境仍有关联任务",
		} {
			count, err := tx.Model(table).Ctx(txCtx).Where("tenant_id", tenantID).
				Where("runtime_environment_id", id).Where("deleted_at IS NULL").Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return adminBusinessError(message)
			}
		}
		now := gtime.Now()
		if _, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{TenantId: tenantID, RuntimeEnvironmentId: id}).Where("deleted_at IS NULL").
			Data(do.AgentConfiguration{DeletedAt: now, DeletedBy: userIDFromContext(ctx), UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
			return err
		}
		_, err := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: id, TenantId: tenantID}).
			Data(do.AgentRuntimeEnvironment{DeletedAt: now, DeletedBy: userIDFromContext(ctx), UpdatedBy: userIDFromContext(ctx)}).Update()
		return err
	})
}

func ensureNoActiveEnvironmentExecutions(ctx context.Context, tx gdb.TX, tenantID string, environmentID int64) error {
	count, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{TenantId: tenantID, RuntimeEnvironmentId: environmentID}).
		WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Where("deleted_at IS NULL").Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return adminBusinessError("运行环境仍有进行中任务，请先终止或排空")
	}
	return nil
}

func (s *Service) ConfigurationList(ctx context.Context, input agentmodel.ConfigurationListInput) (*agentmodel.ConfigurationListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(input.Page, input.PageSize)
	model := dao.AgentConfiguration.Ctx(ctx).As("c").
		LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=c.tenant_id AND e.id=c.runtime_environment_id AND e.deleted_at IS NULL").
		Where("c.tenant_id", tenantID).Where("c.deleted_at IS NULL")
	if input.EnvironmentId > 0 {
		model = model.Where("c.runtime_environment_id", input.EnvironmentId)
	}
	if value := strings.TrimSpace(input.AgentType); value != "" {
		model = model.Where("c.agent_type", value)
	}
	if value := strings.TrimSpace(input.Status); value != "" {
		model = model.Where("c.status", value)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		entity.AgentConfiguration
		EnvironmentCode string `json:"environment_code"`
		EnvironmentName string `json:"environment_name"`
	}
	model = model.Fields("c.*,e.code AS environment_code,e.name AS environment_name")
	if err = model.Order("e.is_default DESC,e.created_at ASC,c.agent_type ASC").Page(page, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.ConfigurationItem, 0, len(rows))
	for _, row := range rows {
		settings, err := jsonObject(row.Settings)
		if err != nil {
			return nil, err
		}
		secretSettings, err := parseStoredSecretSettings(settings)
		if err != nil {
			return nil, err
		}
		items = append(items, agentmodel.ConfigurationItem{
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId, EnvironmentCode: row.EnvironmentCode,
			EnvironmentName: row.EnvironmentName, AgentType: row.AgentType, RouteStrategy: row.RouteStrategy,
			BlockStrategy: row.BlockStrategy, MaxConcurrency: row.MaxConcurrency, TrustedExecution: row.TrustedExecution,
			Settings: settings, SecretSettings: summarizeSecretSettings(secretSettings),
			Revision: row.Revision, Status: row.Status, UpdatedAt: formatDBTime(row.UpdatedAt),
		})
	}
	return &agentmodel.ConfigurationListOutput{Items: items, Total: total}, nil
}

func (s *Service) ConfigurationSave(ctx context.Context, input agentmodel.ConfigurationSaveInput) (int64, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	if err := validateConfigurationInput(input); err != nil {
		return 0, err
	}
	if input.TrustedExecution {
		allowed, err := coreService.Menu().HasAnyAccessCode(ctx, userIDFromContext(ctx), []string{"job-center:job:script"})
		if err != nil {
			return 0, err
		}
		if !allowed {
			return 0, adminPermissionError("启用可信执行需要脚本任务管理权限")
		}
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	masterKey, err := s.encryptionKey(ctx)
	if err != nil {
		return 0, err
	}
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}
	requestedID := input.Id
	configurationID := utility.GenID()
	if input.Settings == nil {
		input.Settings = map[string]any{}
	}
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("运行环境不存在")
		}
		var existing entity.AgentConfiguration
		query := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Where(do.AgentConfiguration{TenantId: tenantID}).Where("deleted_at IS NULL")
		if requestedID > 0 {
			query = query.Where("id", requestedID)
		} else {
			query = query.Where("runtime_environment_id", input.RuntimeEnvironmentId).Where("agent_type", input.AgentType)
		}
		if err := normalizeOptionalScan(query.LockUpdate().Scan(&existing)); err != nil {
			return err
		}
		if existing.Id > 0 && (existing.RuntimeEnvironmentId != input.RuntimeEnvironmentId || existing.AgentType != input.AgentType) {
			return adminBusinessError("已有 Agent 配置的运行环境和类型不能修改")
		}
		if existing.Id > 0 && existing.TrustedExecution && !input.TrustedExecution {
			count, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
				Where(do.JobDefinition{TenantId: tenantID, RuntimeEnvironmentId: input.RuntimeEnvironmentId}).
				WhereIn("handler_type", []string{"command", "shell", "python", "nodejs", "php", "powershell"}).
				Where("deleted_at IS NULL").Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return adminBusinessError("运行环境仍有脚本或命令任务，不能关闭可信执行")
			}
		}
		if existing.Id > 0 && existing.Status == "enabled" && status == "disabled" {
			if err := ensureNoActiveEnvironmentExecutions(txCtx, tx, tenantID, input.RuntimeEnvironmentId); err != nil {
				return err
			}
		}
		var existingSettings map[string]any
		if existing.Id > 0 {
			existingSettings, err = jsonObject(existing.Settings)
			if err != nil {
				return err
			}
		} else {
			existingSettings = map[string]any{}
		}
		existingSecrets, err := parseStoredSecretSettings(existingSettings)
		if err != nil {
			return err
		}
		secretInput := input.SecretSettings
		if secretInput == nil {
			secretInput = make([]agentmodel.SecretSettingSaveInput, 0)
			for _, item := range summarizeSecretSettings(existingSecrets) {
				secretInput = append(secretInput, agentmodel.SecretSettingSaveInput{
					Key: item.Key, Provider: item.Provider, Ciphertext: item.Ciphertext, KeyId: item.KeyId,
					Region: item.Region, Endpoint: item.Endpoint, VaultUrl: item.VaultUrl,
					KeyVersion: item.KeyVersion, Algorithm: item.Algorithm, AuthMethod: item.AuthMethod,
				})
			}
		}
		if existing.Id > 0 {
			configurationID = existing.Id
		}
		storedSecrets, err := prepareSecretSettings(masterKey, tenantID, configurationID, secretInput, existingSecrets)
		if err != nil {
			return err
		}
		if err = validateSecretSettingCollisions(input.Settings, summarizeSecretSettings(storedSecrets)); err != nil {
			return err
		}
		settings := gjson.New(storeSecretSettings(input.Settings, storedSecrets))
		if existing.Id == 0 {
			input.Id = configurationID
			_, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Data(do.AgentConfiguration{
				Id: input.Id, TenantId: tenantID, RuntimeEnvironmentId: input.RuntimeEnvironmentId,
				AgentType: input.AgentType, RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
				MaxConcurrency: input.MaxConcurrency, TrustedExecution: input.TrustedExecution, Settings: settings,
				Revision: 1, Status: status, CreatedBy: userID, UpdatedBy: userID,
			}).Insert()
			return err
		}
		input.Id = existing.Id
		_, err = tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{Id: existing.Id, TenantId: tenantID}).Data(do.AgentConfiguration{
			RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
			MaxConcurrency: input.MaxConcurrency, TrustedExecution: input.TrustedExecution,
			Settings: settings, Revision: existing.Revision + 1, Status: status, UpdatedBy: userID,
		}).Update()
		return err
	})
	return input.Id, err
}

func validateConfigurationInput(input agentmodel.ConfigurationSaveInput) error {
	if input.RuntimeEnvironmentId <= 0 || input.AgentType != agentmodel.AgentTypeTask {
		return adminInputError("Agent 配置的运行环境或类型无效")
	}
	if !allowedRouteStrategy(input.RouteStrategy) || !allowedBlockStrategy(input.BlockStrategy) {
		return adminInputError("Agent 路由或阻塞策略无效")
	}
	if input.MaxConcurrency < 1 || input.MaxConcurrency > 100000 {
		return adminInputError("Agent 最大并发必须在 1 到 100000 之间")
	}
	if input.Settings == nil {
		input.Settings = map[string]any{}
	}
	raw, err := json.Marshal(input.Settings)
	if err != nil || len(raw) > 64*1024 {
		return adminInputError("Agent 配置必须是不超过 64 KiB 的 JSON 对象")
	}
	if value, ok := integerSetting(input.Settings, "diagnosticIntervalSeconds"); ok && (value < 5 || value > 3600) {
		return adminInputError("诊断上报间隔必须在 5 到 3600 秒之间")
	}
	if value, ok := integerSetting(input.Settings, "diagnosticRetentionDays"); ok && (value < 1 || value > 365) {
		return adminInputError("诊断数据保留天数必须在 1 到 365 之间")
	}
	return nil
}

func integerSetting(settings map[string]any, key string) (int, bool) {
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

func allowedRouteStrategy(value string) bool {
	switch value {
	case "first", "last", "round_robin", "random", "consistent_hash", "lfu", "lru", "failover", "busyover", "sharding_broadcast":
		return true
	default:
		return false
	}
}

func allowedBlockStrategy(value string) bool {
	switch value {
	case "serial", "discard_later", "cover_early":
		return true
	default:
		return false
	}
}

func jsonObject(value *gjson.Json) (map[string]any, error) {
	if value == nil || strings.TrimSpace(value.String()) == "" {
		return map[string]any{}, nil
	}
	result := make(map[string]any)
	if err := json.Unmarshal([]byte(value.String()), &result); err != nil {
		return nil, err
	}
	return result, nil
}

func formatDBTime(value *gtime.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.Time.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
}
