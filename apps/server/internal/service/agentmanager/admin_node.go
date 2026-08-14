package agentmanager

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	coreService "vogo/internal/service"
	"vogo/internal/service/jobcenter"
	"vogo/utility"
)

func (s *Service) NodeList(ctx context.Context, input agentmodel.NodeListInput) (*agentmodel.NodeListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(input.Page, input.PageSize)
	model := dao.AgentNode.Ctx(ctx).As("n").
		LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=n.tenant_id AND e.id=n.runtime_environment_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.deleted_at IS NULL")
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where("n.agent_id ILIKE ? OR n.name ILIKE ? OR n.hostname ILIKE ?", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}
	if input.RuntimeEnvironmentId > 0 {
		model = model.Where("n.runtime_environment_id", input.RuntimeEnvironmentId)
	}
	if value := strings.TrimSpace(input.AgentType); value != "" {
		model = model.Where("n.agent_type", value)
	}
	if value := strings.TrimSpace(input.Status); value != "" {
		model = model.Where("n.status", value)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		entity.AgentNode
		EnvironmentCode string `json:"environment_code"`
		EnvironmentName string `json:"environment_name"`
	}
	model = model.Fields("n.*,e.code AS environment_code,e.name AS environment_name")
	if err = model.Order("n.created_at DESC").Page(page, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.NodeItem, 0, len(rows))
	for _, row := range rows {
		labels, err := jsonStringMap(row.Labels)
		if err != nil {
			return nil, err
		}
		capabilities, err := jsonStringSlice(row.Capabilities)
		if err != nil {
			return nil, err
		}
		items = append(items, agentmodel.NodeItem{
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId,
			EnvironmentCode: row.EnvironmentCode, EnvironmentName: row.EnvironmentName,
			AgentType: row.AgentType, AgentId: row.AgentId, Name: row.Name, Hostname: row.Hostname,
			Ip: row.Ip, Version: row.Version, Os: row.Os, Arch: row.Arch, Labels: labels,
			Capabilities: capabilities, TotalSlots: row.TotalSlots, AvailableSlots: row.AvailableSlots,
			ConfigRevision: row.ConfigRevision, Status: row.Status, RegisteredAt: formatDBTime(row.RegisteredAt),
			LastSeenAt: formatDBTime(row.LastSeenAt), CredentialExpiresAt: formatDBTime(row.CredentialExpiresAt),
			CertificateFingerprint: row.CertificateFingerprint, UpdatedAt: formatDBTime(row.UpdatedAt),
		})
	}
	return &agentmodel.NodeListOutput{Items: items, Total: total}, nil
}

func (s *Service) NodeCredential(ctx context.Context, input agentmodel.NodeCredentialInput) (*agentmodel.NodeCredentialOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	if err := validateNodeCredentialInput(input); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	credential, err := jobcenter.GenerateCredential(jobcenter.AgentTokenPrefix)
	if err != nil {
		return nil, err
	}
	expiresAt, err := parseOptionalTime(input.ExpiresAt, "凭证过期时间")
	if err != nil {
		return nil, err
	}
	now := gtime.Now()
	output := &agentmodel.NodeCredentialOutput{
		TokenId: credential.TokenID, Token: credential.Token, CreatedAt: formatDBTime(now),
		ExpiresAt: formatDBTime(expiresAt),
	}
	var disconnect *agentmodel.Identity
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		if input.Id == 0 {
			var environment entity.AgentRuntimeEnvironment
			if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
				Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID, Status: "enabled"}).
				Where("deleted_at IS NULL").LockUpdate().Scan(&environment)); err != nil {
				return err
			}
			if environment.Id == 0 {
				return adminBusinessError("运行环境不存在或未启用")
			}
			configuration, err := lockEnabledConfiguration(txCtx, tx, tenantID, input.RuntimeEnvironmentId, input.AgentType)
			if err != nil {
				return err
			}
			if err = validateTrustedCredentialPermission(ctx, configuration.TrustedExecution); err != nil {
				return err
			}
			input.Id = utility.GenID()
			if _, err = tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Data(do.AgentNode{
				Id: input.Id, TenantId: tenantID, RuntimeEnvironmentId: input.RuntimeEnvironmentId,
				AgentType: input.AgentType, AgentId: input.AgentId, Name: input.Name,
				TokenId: credential.TokenID, SecretHash: credential.SecretHash,
				Labels: emptyJSONObject(), Capabilities: emptyJSONArray(), TotalSlots: 1, AvailableSlots: 0,
				Status: "pending", CredentialExpiresAt: expiresAt, CreatedBy: userIDFromContext(ctx), UpdatedBy: userIDFromContext(ctx),
			}).Insert(); err != nil {
				return err
			}
			if _, err = tx.ExecContext(txCtx, `INSERT INTO public.agent_identity_locator
				(token_id,tenant_id,runtime_environment_id,node_id,agent_type,status,created_at,updated_at)
				VALUES($1,$2,$3,$4,$5,'active',NOW(),NOW())`,
				credential.TokenID, tenantID, input.RuntimeEnvironmentId, input.Id, input.AgentType); err != nil {
				return err
			}
			output.Id = input.Id
			return nil
		}

		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: input.Id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 {
			return adminBusinessError("Agent 节点不存在")
		}
		if err := ensureNoActiveNodeAttempts(txCtx, tx, tenantID, node.Id); err != nil {
			return err
		}
		configuration, err := lockEnabledConfiguration(txCtx, tx, tenantID, node.RuntimeEnvironmentId, node.AgentType)
		if err != nil {
			return err
		}
		if err = validateTrustedCredentialPermission(ctx, configuration.TrustedExecution); err != nil {
			return err
		}
		if _, err = tx.ExecContext(txCtx, "DELETE FROM public.agent_identity_locator WHERE token_id=$1 AND tenant_id=$2", node.TokenId, tenantID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(txCtx, `INSERT INTO public.agent_identity_locator
			(token_id,tenant_id,runtime_environment_id,node_id,agent_type,status,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,'active',NOW(),NOW())`,
			credential.TokenID, tenantID, node.RuntimeEnvironmentId, node.Id, node.AgentType); err != nil {
			return err
		}
		if _, err = tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).Data(do.AgentNode{
			TokenId: credential.TokenID, SecretHash: credential.SecretHash, CredentialExpiresAt: expiresAt,
			Status: "offline", AvailableSlots: 0, UpdatedBy: userIDFromContext(ctx),
		}).Update(); err != nil {
			return err
		}
		output.Id = node.Id
		disconnect = &agentmodel.Identity{
			TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId,
			AgentType: node.AgentType, AgentId: node.AgentId,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if disconnect != nil {
		s.registry.Disconnect(disconnect.TenantId, disconnect.RuntimeEnvironmentId, disconnect.AgentType, disconnect.AgentId)
	}
	return output, nil
}

func (s *Service) NodeStatus(ctx context.Context, input agentmodel.NodeStatusInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := ensurePositiveID(input.Id, "Agent 节点 ID"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	var identity agentmodel.Identity
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: input.Id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 {
			return adminBusinessError("Agent 节点不存在")
		}
		status, locatorStatus := "disabled", "disabled"
		if input.Enabled {
			if node.Status == "revoked" {
				return adminBusinessError("已撤销的 Agent 节点不能重新启用，请重新创建凭证")
			}
			status, locatorStatus = "offline", "active"
		} else if err := ensureNoActiveNodeAttempts(txCtx, tx, tenantID, node.Id); err != nil {
			return err
		}
		if _, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).
			Data(do.AgentNode{Status: status, AvailableSlots: 0, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, "UPDATE public.agent_identity_locator SET status=$1,updated_at=NOW() WHERE token_id=$2 AND tenant_id=$3", locatorStatus, node.TokenId, tenantID); err != nil {
			return err
		}
		identity = agentmodel.Identity{TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId, AgentType: node.AgentType, AgentId: node.AgentId}
		return nil
	})
	if err == nil {
		s.registry.Disconnect(identity.TenantId, identity.RuntimeEnvironmentId, identity.AgentType, identity.AgentId)
	}
	return err
}

func (s *Service) NodeDrain(ctx context.Context, input agentmodel.NodeDrainInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := ensurePositiveID(input.Id, "Agent 节点 ID"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: input.Id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 {
			return adminBusinessError("Agent 节点不存在")
		}
		if node.Status == "disabled" || node.Status == "revoked" || node.Status == "pending" {
			return adminBusinessError("当前 Agent 状态不允许排空或恢复")
		}
		status := "offline"
		if input.Draining {
			status = "draining"
		}
		_, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).
			Data(do.AgentNode{Status: status, AvailableSlots: 0, UpdatedBy: userIDFromContext(ctx)}).Update()
		return err
	})
}

func (s *Service) NodeDelete(ctx context.Context, id int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := ensurePositiveID(id, "Agent 节点 ID"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	var identity agentmodel.Identity
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 {
			return adminBusinessError("Agent 节点不存在")
		}
		if err := ensureNoActiveNodeAttempts(txCtx, tx, tenantID, node.Id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, "DELETE FROM public.agent_identity_locator WHERE token_id=$1 AND tenant_id=$2", node.TokenId, tenantID); err != nil {
			return err
		}
		now := gtime.Now()
		if _, err := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
			Where(do.AgentNodeCertificate{TenantId: tenantID, NodeId: node.Id}).Where("deleted_at IS NULL").
			Data(do.AgentNodeCertificate{Status: "revoked", RevokedAt: now, DeletedAt: now, DeletedBy: userIDFromContext(ctx), UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
			return err
		}
		if _, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).Data(do.AgentNode{
			Status: "revoked", AvailableSlots: 0, DeletedAt: now, DeletedBy: userIDFromContext(ctx), UpdatedBy: userIDFromContext(ctx),
		}).Update(); err != nil {
			return err
		}
		identity = agentmodel.Identity{TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId, AgentType: node.AgentType, AgentId: node.AgentId}
		return nil
	})
	if err == nil {
		s.registry.Disconnect(identity.TenantId, identity.RuntimeEnvironmentId, identity.AgentType, identity.AgentId)
	}
	return err
}

func validateNodeCredentialInput(input agentmodel.NodeCredentialInput) error {
	if input.Id > 0 {
		if strings.TrimSpace(input.ExpiresAt) != "" {
			_, err := parseOptionalTime(input.ExpiresAt, "凭证过期时间")
			return err
		}
		return nil
	}
	if input.RuntimeEnvironmentId <= 0 || input.AgentType != agentmodel.AgentTypeTask {
		return adminInputError("运行环境或 Agent 类型无效")
	}
	if !safeEnvelopeIDPattern.MatchString(strings.TrimSpace(input.AgentId)) {
		return adminInputError("Agent ID 只能使用 1-128 位 ASCII 字母、数字、点、下划线、冒号和短横线")
	}
	if len([]rune(strings.TrimSpace(input.Name))) > 128 {
		return adminInputError("Agent 名称不能超过 128 个字符")
	}
	_, err := parseOptionalTime(input.ExpiresAt, "凭证过期时间")
	return err
}

func parseOptionalTime(value, name string) (*gtime.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, adminInputError(name + "必须为 RFC3339 时间")
	}
	if !parsed.After(time.Now()) {
		return nil, adminInputError(name + "必须晚于当前时间")
	}
	return gtime.New(parsed), nil
}

func lockEnabledConfiguration(ctx context.Context, tx gdb.TX, tenantID string, environmentID int64, agentType string) (*entity.AgentConfiguration, error) {
	var row entity.AgentConfiguration
	if err := normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(ctx).
		Where(do.AgentConfiguration{TenantId: tenantID, RuntimeEnvironmentId: environmentID, AgentType: agentType, Status: "enabled"}).
		Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return nil, adminBusinessError("Agent 配置不存在或未启用")
	}
	return &row, nil
}

func validateTrustedCredentialPermission(ctx context.Context, trusted bool) error {
	if !trusted {
		return nil
	}
	allowed, err := coreService.Menu().HasAnyAccessCode(ctx, userIDFromContext(ctx), []string{"job-center:job:script"})
	if err != nil {
		return err
	}
	if !allowed {
		return adminPermissionError("为可信运行环境签发 Agent 凭证需要脚本任务管理权限")
	}
	return nil
}

func ensureNoActiveNodeAttempts(ctx context.Context, tx gdb.TX, tenantID string, nodeID int64) error {
	count, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{TenantId: tenantID, AgentId: nodeID}).
		WhereIn("status", []string{"dispatching", "running", "cancelling"}).Where("deleted_at IS NULL").Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return adminBusinessError("Agent 仍有运行中任务，请先排空")
	}
	return nil
}

func jsonStringMap(value interface{ String() string }) (map[string]string, error) {
	result := map[string]string{}
	if value == nil || strings.TrimSpace(value.String()) == "" {
		return result, nil
	}
	if err := json.Unmarshal([]byte(value.String()), &result); err != nil {
		return nil, err
	}
	return result, nil
}

func jsonStringSlice(value interface{ String() string }) ([]string, error) {
	result := []string{}
	if value == nil || strings.TrimSpace(value.String()) == "" {
		return result, nil
	}
	if err := json.Unmarshal([]byte(value.String()), &result); err != nil {
		return nil, err
	}
	return result, nil
}

func emptyJSONObject() *gjson.Json { return gjson.New(map[string]any{}) }
func emptyJSONArray() *gjson.Json  { return gjson.New([]string{}) }
