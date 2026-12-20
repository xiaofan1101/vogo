package agentmanager

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	coreModel "vogo/internal/model"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	recycleservice "vogo/internal/service/system/recycle"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func recordPlatformRuntimeEnvironmentAudit(ctx context.Context, action, tenantID string, environmentID int64, environmentCode, status string) {
	metadata := map[string]any{
		"tenantId":        tenantID,
		"environmentId":   environmentID,
		"environmentCode": environmentCode,
		"status":          status,
	}
	operlog.Record(ctx, "agent_runtime_environment", action, strconv.FormatInt(environmentID, 10), nil, metadata)
}

func runtimeEnvironmentAuditStatus(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}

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
	totalModel := source.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(ctx).As("e").Where("e.tenant_id", tenantID).Where("e.deleted_at IS NULL")
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		totalModel = totalModel.Where(fieldpolicy.KeywordSQL(ctx, "e.code ILIKE ? OR e.name ILIKE ?"), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
	}
	if status := strings.TrimSpace(input.Status); status != "" {
		totalModel = totalModel.Where("e.status", status)
	}
	total, err := totalModel.Clone().Count()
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
		CreatedBy   int64       `json:"created_by"`
		UpdatedBy   int64       `json:"updated_by"`
		CreatedAt   *gtime.Time `json:"created_at"`
		UpdatedAt   *gtime.Time `json:"updated_at"`
	}
	order := listfilter.Order(ctx, "taskEnvironment", "e.", "e.is_default DESC, e.created_at ASC, e.id ASC")
	// 分页后逐个环境沿已有索引统计，一行环境只关联一行计数，避免把全部节点带入排序。
	const fields = "e.id,e.code,e.name,e.description,e.is_default,e.status,e.created_by,e.updated_by,e.created_at,e.updated_at"
	environments := pgmodel.OrderedPage(totalModel, "e.id", order, page, pageSize).
		Fields("e.tenant_id," + fields)
	model := source.Model(`(?) AS e CROSS JOIN LATERAL (
		SELECT COUNT(*) AS node_count, COUNT(*) FILTER (WHERE n.status='online') AS online_count
		FROM agent_node n
		WHERE n.tenant_id=e.tenant_id AND n.runtime_environment_id=e.id AND n.deleted_at IS NULL
	) stats`, environments).Ctx(ctx).Unscoped().Fields(fields + ",stats.node_count,stats.online_count").Order(order)
	if err = model.Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.RuntimeEnvironmentItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, agentmodel.RuntimeEnvironmentItem{
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
			Id: row.Id, TenantId: tenantID, Code: row.Code, Name: row.Name, Description: row.Description,
			IsDefault: row.IsDefault, Status: row.Status, NodeCount: row.NodeCount,
			OnlineCount: row.OnlineCount,
		})
	}
	if tx, ok := source.(gdb.TX); ok {
		if err := audituser.FillTx(ctx, tx, tenantID, items, func(item *agentmodel.RuntimeEnvironmentItem) *coreModel.AuditInfo {
			return &item.AuditInfo
		}); err != nil {
			return nil, err
		}
	} else if err := audituser.Fill(ctx, tenantID, items, func(item *agentmodel.RuntimeEnvironmentItem) *coreModel.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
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
		Fields("id,name,status").
		Order("created_at DESC,id DESC").Scan(&rows); err != nil {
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
		Id        int64  `json:"id"`
		Code      string `json:"code"`
		Name      string `json:"name"`
		IsDefault bool   `json:"is_default"`
	}
	if err := dao.AgentRuntimeEnvironment.Ctx(ctx).As("e").Fields("e.id,e.code,e.name,e.is_default").
		Where("e.tenant_id", tenantID).Where("e.status", "enabled").Where("e.deleted_at IS NULL").
		Order("e.is_default DESC,e.created_at ASC,e.id ASC").Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.RuntimeEnvironmentOption, 0, len(rows))
	for _, row := range rows {
		items = append(items, agentmodel.RuntimeEnvironmentOption{
			Id: row.Id, Code: row.Code, Name: row.Name, IsDefault: row.IsDefault,
		})
	}
	return items, nil
}

func (s *Service) RuntimeEnvironmentCreate(ctx context.Context, input agentmodel.RuntimeEnvironmentCreateInput) (int64, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	return s.runtimeEnvironmentCreate(ctx, tenantIDFromContext(ctx), input)
}

func (s *Service) RuntimeEnvironmentUpdate(ctx context.Context, input agentmodel.RuntimeEnvironmentUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	return s.runtimeEnvironmentUpdate(ctx, tenantIDFromContext(ctx), input)
}

func (s *Service) PlatformRuntimeEnvironmentCreate(ctx context.Context, input agentmodel.PlatformRuntimeEnvironmentCreateInput) (int64, error) {
	if err := operlog.Require(ctx); err != nil {
		return 0, err
	}
	tenantID, err := platformRuntimeTenantFromContext(ctx, input.TenantId)
	if err != nil {
		return 0, err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	id, err := s.runtimeEnvironmentCreate(ctx, tenantID, input.RuntimeEnvironmentCreateInput)
	if err != nil {
		return 0, err
	}
	recordPlatformRuntimeEnvironmentAudit(ctx, "create", tenantID, id, strings.TrimSpace(input.Code), runtimeEnvironmentAuditStatus(input.Enabled))
	return id, nil
}

func (s *Service) PlatformRuntimeEnvironmentUpdate(ctx context.Context, input agentmodel.PlatformRuntimeEnvironmentUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err := operlog.Require(ctx); err != nil {
		return 0, err
	}
	tenantID, err := platformRuntimeTenantFromContext(ctx, input.TenantId)
	if err != nil {
		return 0, err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	id, err := s.runtimeEnvironmentUpdate(ctx, tenantID, input.RuntimeEnvironmentUpdateInput)
	if err != nil {
		return 0, err
	}
	recordPlatformRuntimeEnvironmentAudit(ctx, "update", tenantID, id, strings.TrimSpace(input.Code), runtimeEnvironmentAuditStatus(input.Enabled))
	return id, nil
}

func (s *Service) runtimeEnvironmentCreate(ctx context.Context, tenantID string, input agentmodel.RuntimeEnvironmentCreateInput) (int64, error) {
	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if !safeEnvironmentCodePattern.MatchString(input.Code) {
		return 0, adminInputError("agent.environment_code_invalid")
	}
	if input.Name == "" || len([]rune(input.Name)) > 128 {
		return 0, adminInputError("agent.environment_name_invalid")
	}
	if len([]rune(input.Description)) > 2000 {
		return 0, adminInputError("agent.environment_description_too_long")
	}
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}

	recordID := snowflake.GenID()
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		if _, err := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).Data(do.AgentRuntimeEnvironment{
			Id: recordID, TenantId: tenantID, Code: input.Code, Name: input.Name,
			Description: input.Description, IsDefault: false, Status: status,
			CreatedBy: userID, UpdatedBy: userID,
		}).Insert(); err != nil {
			return err
		}
		_, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Data(do.AgentConfiguration{
			Id: snowflake.GenID(), TenantId: tenantID, RuntimeEnvironmentId: recordID,
			AgentType: agentmodel.AgentTypeTask, RouteStrategy: "round_robin", BlockStrategy: "serial",
			MaxConcurrency: 100,
			Settings:       gjson.New(map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}),
			Revision:       1, Status: status, CreatedBy: userID, UpdatedBy: userID,
		}).Insert()
		return err
	})
	return recordID, err
}

func (s *Service) runtimeEnvironmentUpdate(ctx context.Context, tenantID string, input agentmodel.RuntimeEnvironmentUpdateInput) (int64, error) {
	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if !safeEnvironmentCodePattern.MatchString(input.Code) {
		return 0, adminInputError("agent.environment_code_invalid")
	}
	if input.Name == "" || len([]rune(input.Name)) > 128 {
		return 0, adminInputError("agent.environment_name_invalid")
	}
	if len([]rune(input.Description)) > 2000 {
		return 0, adminInputError("agent.environment_description_too_long")
	}
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}

	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var row entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.Id, TenantId: tenantID}).LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return adminBusinessError("agent.environment_not_found")
		}
		if row.Code != input.Code {
			return adminBusinessError("agent.environment_code_immutable")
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
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	tenantID, err := platformRuntimeTenantFromContext(ctx, input.TenantId)
	if err != nil {
		return err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return err
	}
	if err = s.runtimeEnvironmentStatus(ctx, tenantID, input.RuntimeEnvironmentStatusInput); err != nil {
		return err
	}
	for _, id := range input.Ids {
		recordPlatformRuntimeEnvironmentAudit(ctx, "status", tenantID, id, "", runtimeEnvironmentAuditStatus(input.Enabled))
	}
	return nil
}

func (s *Service) runtimeEnvironmentStatus(ctx context.Context, tenantID string, input agentmodel.RuntimeEnvironmentStatusInput) error {
	ids, err := batchids.NormalizeInt64(input.Ids)
	if err != nil {
		return err
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var row entity.AgentRuntimeEnvironment
			if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
				Where(do.AgentRuntimeEnvironment{Id: id, TenantId: tenantID}).LockUpdate().Scan(&row)); err != nil {
				return err
			}
			if row.Id == 0 {
				return adminBusinessError("agent.environment_not_found")
			}
			status := "disabled"
			if input.Enabled {
				status = "enabled"
			} else if err := ensureNoActiveEnvironmentExecutions(txCtx, tx, tenantID, row.Id); err != nil {
				return err
			}
			if _, err := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
				Where(do.AgentRuntimeEnvironment{Id: row.Id, TenantId: tenantID}).
				Data(do.AgentRuntimeEnvironment{Status: status, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) RuntimeEnvironmentDelete(ctx context.Context, ids []int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	return s.runtimeEnvironmentDelete(ctx, tenantIDFromContext(ctx), ids)
}

func (s *Service) PlatformRuntimeEnvironmentDelete(ctx context.Context, tenantID string, ids []int64) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	resolvedTenantID, err := platformRuntimeTenantFromContext(ctx, tenantID)
	if err != nil {
		return err
	}
	if err = requireAllDataScope(ctx); err != nil {
		return err
	}
	ids, err = batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	if err = s.runtimeEnvironmentDelete(ctx, resolvedTenantID, ids); err != nil {
		return err
	}
	for _, id := range ids {
		recordPlatformRuntimeEnvironmentAudit(ctx, "delete", resolvedTenantID, id, "", "deleted")
	}
	return nil
}

func (s *Service) runtimeEnvironmentDelete(ctx context.Context, tenantID string, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		return tx.Transaction(txCtx, func(txCtx context.Context, tx gdb.TX) error {
			for _, id := range ids {
				var row entity.AgentRuntimeEnvironment
				if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
					Where(do.AgentRuntimeEnvironment{Id: id, TenantId: tenantID}).LockUpdate().Scan(&row)); err != nil {
					return err
				}
				if row.Id == 0 {
					return adminBusinessError("agent.environment_not_found")
				}
				if row.IsDefault {
					return adminBusinessError("agent.environment_default_undeletable")
				}
				for table, key := range map[string]string{
					dao.AgentNode.Table():                 "agent.environment_has_nodes",
					dao.AgentCertificateAuthority.Table(): "agent.environment_has_cas",
					dao.JobDefinition.Table():             "agent.environment_has_jobs",
				} {
					count, err := tx.Model(table).Ctx(txCtx).Where("tenant_id", tenantID).
						Where("runtime_environment_id", id).Count()
					if err != nil {
						return err
					}
					if count > 0 {
						return adminBusinessError(key)
					}
				}
				// 节点、证书颁发机构和任务上面已单独提示；诊断样本、执行记录和用过、过期的接入票据是历史引用。这里拦的是其余以
				// 强关系引用运行环境的数据，以及引用随它一起删除的 Agent 配置的数据：要在连带删除配置之前检查。
				if err := relations.ValidateDeletedDataReferences(referenceCheckContext(txCtx, tenantID), tx, "agent_runtime_environment", id, true); err != nil {
					return err
				}
				userID := userIDFromContext(ctx)
				batch := snowflake.GenID()
				if err := recycleservice.SoftDeleteOwnedRelationsTx(txCtx, tx, tenantID, "agent_runtime_environment", id, userID, batch); err != nil {
					return err
				}
				// Configuration locks also serialize ticket issuance; expired/consumed
				// tickets remain historical references and are never revived.
				ticket, err := dao.AgentEnrollmentTicket.Ctx(txCtx).TX(tx).
					Where(do.AgentEnrollmentTicket{TenantId: tenantID, RuntimeEnvironmentId: id, Status: "issued"}).
					WhereGT("expires_at", gtime.Now()).Fields("id").Limit(1).LockUpdate().One()
				if err != nil {
					return err
				}
				if !ticket.IsEmpty() {
					return adminBusinessError("agent.environment_has_tickets")
				}

				environmentModel := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
					Where(do.AgentRuntimeEnvironment{Id: id, TenantId: tenantID})
				if _, err := environmentModel.Data(do.AgentRuntimeEnvironment{DeletedBy: userID, UpdatedBy: userID, DeleteBatchId: batch}).Update(); err != nil {
					return err
				}
				if _, err := environmentModel.Delete(); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func ensureNoActiveEnvironmentExecutions(ctx context.Context, tx gdb.TX, tenantID string, environmentID int64) error {
	count, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{TenantId: tenantID, RuntimeEnvironmentId: environmentID}).
		WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return adminBusinessError("agent.environment_has_active_executions")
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
	order := "e.is_default DESC,e.created_at ASC,c.agent_type ASC,c.id ASC"
	if err = pgmodel.OrderedPage(model, "c.id", order, page, pageSize).
		Fields("c.*,e.code AS environment_code,e.name AS environment_name").Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.ConfigurationItem, 0, len(rows))
	for _, row := range rows {
		settings, err := jsonObject(row.Settings)
		if err != nil {
			return nil, err
		}
		_, authorityID, validityDays, err := splitEnrollmentSettings(settings)
		if err != nil {
			return nil, err
		}
		items = append(items, agentmodel.ConfigurationItem{
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId, EnvironmentCode: row.EnvironmentCode,
			EnvironmentName: row.EnvironmentName, AgentType: row.AgentType,
			CertificateAuthorityId: authorityID, CertificateValidityDays: validityDays,
			Revision: row.Revision, Status: row.Status,
		})
	}
	if err := audituser.Fill(ctx, tenantID, items, func(item *agentmodel.ConfigurationItem) *coreModel.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &agentmodel.ConfigurationListOutput{Items: items, Total: total}, nil
}

func (s *Service) ConfigurationCreate(ctx context.Context, input agentmodel.ConfigurationCreateInput) (int64, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	if err := validateConfigurationInput(input); err != nil {
		return 0, err
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}

	configurationID := snowflake.GenID()
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID}).LockUpdate().Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("agent.environment_not_found")
		}
		var authority entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: input.CertificateAuthorityId, TenantId: tenantID,
				RuntimeEnvironmentId: input.RuntimeEnvironmentId, Status: "enabled"}).
			LockUpdate().Scan(&authority)); err != nil {
			return err
		}
		if authority.Id == 0 {
			return adminBusinessError("agent.client_ca_unavailable_for_environment")
		}
		var existing entity.AgentConfiguration
		query := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Where(do.AgentConfiguration{TenantId: tenantID})

		query = query.Where("runtime_environment_id", input.RuntimeEnvironmentId).Where("agent_type", input.AgentType)

		if err := normalizeOptionalScan(query.LockUpdate().Scan(&existing)); err != nil {
			return err
		}
		if existing.Id != 0 {
			return adminBusinessError("agent.configuration_already_exists")
		}

		publicSettings := map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}

		settings := gjson.New(storeEnrollmentSettings(publicSettings, input.CertificateAuthorityId, input.CertificateValidityDays))

		_, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Data(do.AgentConfiguration{
			Id: configurationID, TenantId: tenantID, RuntimeEnvironmentId: input.RuntimeEnvironmentId,
			AgentType: input.AgentType, RouteStrategy: "round_robin", BlockStrategy: "serial",
			MaxConcurrency: 100, Settings: settings,
			Revision: 1, Status: status, CreatedBy: userID, UpdatedBy: userID,
		}).Insert()
		return err
	})
	return configurationID, err
}

func (s *Service) ConfigurationUpdate(ctx context.Context, input agentmodel.ConfigurationUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	if err := validateConfigurationInput(input.ConfigurationCreateInput); err != nil {
		return 0, err
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}
	requestedID := input.Id

	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID}).LockUpdate().Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("agent.environment_not_found")
		}
		var authority entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: input.CertificateAuthorityId, TenantId: tenantID,
				RuntimeEnvironmentId: input.RuntimeEnvironmentId, Status: "enabled"}).
			LockUpdate().Scan(&authority)); err != nil {
			return err
		}
		if authority.Id == 0 {
			return adminBusinessError("agent.client_ca_unavailable_for_environment")
		}
		var existing entity.AgentConfiguration
		query := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Where(do.AgentConfiguration{TenantId: tenantID})

		query = query.Where("id", requestedID)

		if err := normalizeOptionalScan(query.LockUpdate().Scan(&existing)); err != nil {
			return err
		}
		if existing.Id == 0 {
			return adminBusinessError("agent.package_configuration_not_found")
		}
		if existing.RuntimeEnvironmentId != input.RuntimeEnvironmentId || existing.AgentType != input.AgentType {
			return adminBusinessError("agent.configuration_target_immutable")
		}
		if existing.Status == "enabled" && status == "disabled" {
			if err := ensureNoActiveEnvironmentExecutions(txCtx, tx, tenantID, input.RuntimeEnvironmentId); err != nil {
				return err
			}
		}
		existingSettings, parseErr := jsonObject(existing.Settings)
		if parseErr != nil {
			return parseErr
		}

		publicSettings, _, _, err := splitEnrollmentSettings(existingSettings)
		if err != nil {
			return err
		}

		settings := gjson.New(storeEnrollmentSettings(publicSettings, input.CertificateAuthorityId, input.CertificateValidityDays))

		_, err = tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{Id: existing.Id, TenantId: tenantID}).Data(do.AgentConfiguration{
			Settings: settings, Revision: existing.Revision + 1, Status: status, UpdatedBy: userID,
		}).Update()
		return err
	})
	return input.Id, err
}

func (s *Service) ConfigurationStatus(ctx context.Context, ids []int64, enabled bool) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	return s.jobCenterSvc.TaskAgentConfigurationStatus(ctx, ids, enabled)
}

func validateConfigurationInput(input agentmodel.ConfigurationCreateInput) error {
	if input.RuntimeEnvironmentId <= 0 || input.AgentType != agentmodel.AgentTypeTask {
		return adminInputError("agent.configuration_target_invalid")
	}
	if input.CertificateAuthorityId <= 0 || input.CertificateValidityDays < 1 || input.CertificateValidityDays > maxCertificateValidityDays {
		return adminInputError("agent.client_ca_or_validity_invalid")
	}
	return nil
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
