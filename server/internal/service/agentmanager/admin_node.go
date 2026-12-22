package agentmanager

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	coreModel "vogo/internal/model"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

func (s *Service) NodeList(ctx context.Context, input agentmodel.NodeListInput) (*agentmodel.NodeListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(input.Page, input.PageSize)
	// 两张表的「未删除」条件都显式写了（环境的写在连表条件里），Unscoped 去掉 ORM 在 WHERE 里再补的
	// "e"."deleted_at" IS NULL：它不改变结果（没连上的环境本来就是空），但环境表里已删除的行多时，规划器按它估计
	// 大部分节点会被筛掉，改成把全部节点取出来按创建时间排序，用不上 idx_agent_node_created。
	model := dao.AgentNode.Ctx(ctx).As("n").Unscoped().
		LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=n.tenant_id AND e.id=n.runtime_environment_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.deleted_at IS NULL")
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where(fieldpolicy.KeywordSQL(ctx, "n.machine_id ILIKE ? OR n.agent_id ILIKE ? OR n.name ILIKE ? OR n.hostname ILIKE ?"),
			pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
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
	order := listfilter.Order(ctx, "taskNode", "n.", "n.created_at DESC, n.id DESC")
	if err = pgmodel.OrderedPage(model, "n.id", order, page, pageSize).
		Fields("n.*,e.code AS environment_code,e.name AS environment_name").Scan(&rows); err != nil {
		return nil, err
	}
	environmentIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		environmentIDs = append(environmentIDs, row.RuntimeEnvironmentId)
	}
	revisions, err := enabledConfigRevisions(ctx, tenantID, environmentIDs)
	if err != nil {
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
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId,
			EnvironmentCode: row.EnvironmentCode, EnvironmentName: row.EnvironmentName,
			AgentType: row.AgentType, MachineId: row.MachineId, AgentId: row.AgentId, Name: row.Name, Hostname: row.Hostname,
			Ip: row.Ip, Version: row.Version, Os: row.Os, Arch: row.Arch, Labels: labels,
			Capabilities: capabilities, TotalSlots: row.TotalSlots, AvailableSlots: row.AvailableSlots,
			ConfigRevision:        row.ConfigRevision,
			CurrentConfigRevision: revisions[configurationKey{row.RuntimeEnvironmentId, row.AgentType}],
			Status:                row.Status, DrainRequested: row.DrainRequested,
			RegisteredAt: formatDBTime(row.RegisteredAt), LastSeenAt: formatDBTime(row.LastSeenAt),
			CredentialExpiresAt: formatDBTime(row.CredentialExpiresAt), CertificateFingerprint: row.CertificateFingerprint,
		})
	}
	if err := audituser.Fill(ctx, tenantID, items, func(item *agentmodel.NodeItem) *coreModel.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &agentmodel.NodeListOutput{Items: items, Total: total}, nil
}

// configurationKey 指一个运行环境里一种 Agent 的配置，每个最多一份启用的。
type configurationKey struct {
	runtimeEnvironmentID int64
	agentType            string
}

// enabledConfigRevisions 取几个运行环境当前启用的配置版本，和节点确认的版本对比就能看出谁还没更新。
func enabledConfigRevisions(ctx context.Context, tenantID string, environmentIDs []int64) (map[configurationKey]int64, error) {
	revisions := make(map[configurationKey]int64, len(environmentIDs))
	if len(environmentIDs) == 0 {
		return revisions, nil
	}
	columns := dao.AgentConfiguration.Columns()
	var rows []entity.AgentConfiguration
	if err := dao.AgentConfiguration.Ctx(ctx).Fields(columns.RuntimeEnvironmentId, columns.AgentType, columns.Revision).
		Where(do.AgentConfiguration{TenantId: tenantID, Status: "enabled"}).
		WhereIn(columns.RuntimeEnvironmentId, environmentIDs).Scan(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		revisions[configurationKey{row.RuntimeEnvironmentId, row.AgentType}] = row.Revision
	}
	return revisions, nil
}

func (s *Service) NodeStatus(ctx context.Context, input agentmodel.NodeStatusInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(input.Ids)
	if err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	identities := make([]agentmodel.Identity, 0, len(ids))
	err = s.withNewTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		policy, err := systemaccess.CurrentFieldPolicy(txCtx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			var node entity.AgentNode
			if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
				Where(do.AgentNode{Id: id, TenantId: tenantID}).LockUpdate().Scan(&node)); err != nil {
				return err
			}
			if node.Id == 0 {
				return adminBusinessError("agent.node_not_found")
			}
			// 待审核节点只能经“批准”或“删除”离开审核：先停用再启用不能代替批准。
			if node.Status == "pending" {
				return adminBusinessError("agent.node_pending_requires_approval")
			}
			status, locatorStatus := "disabled", "disabled"
			if input.Enabled {
				if node.Status == "revoked" {
					return adminBusinessError("agent.node_revoked_cannot_enable")
				}
				status, locatorStatus = "offline", "active"
			} else if err := ensureNoActiveNodeAttempts(txCtx, tx, tenantID, node.Id); err != nil {
				return err
			}
			if err := fieldpolicy.ValidateChanged(policy, "agent-manager:node.status", status, node.Status); err != nil {
				return err
			}
			// 启停都清掉管理员要求的排空：重新启用的节点直接恢复接任务。
			if _, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).
				Data(do.AgentNode{Status: status, DrainRequested: false, AvailableSlots: 0, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
				return err
			}
			if _, err := pgmodel.PublicTX(txCtx, tx, dao.AgentIdentityLocator).
				Where(do.AgentIdentityLocator{TokenId: node.TokenId, TenantId: tenantID}).
				Data(do.AgentIdentityLocator{Status: locatorStatus}).Update(); err != nil {
				return err
			}
			identities = append(identities, agentmodel.Identity{TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId, AgentType: node.AgentType, AgentId: node.AgentId})
		}
		return nil
	})
	if err == nil {
		s.disconnectAgents(ctx, identities)
	}
	return err
}

func (s *Service) NodeApprove(ctx context.Context, input agentmodel.NodeApproveInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := ensurePositiveID(input.Id, "agent.name_node_id"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: input.Id, TenantId: tenantID}).LockUpdate().Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 {
			return adminBusinessError("agent.node_not_found")
		}
		if node.Status != "pending" {
			return adminBusinessError("agent.node_not_pending")
		}
		if node.CredentialExpiresAt == nil || !node.CredentialExpiresAt.After(gtime.Now()) {
			return adminBusinessError("agent.node_credential_expired")
		}
		var trust struct {
			Count int `json:"count"`
		}
		if err := tx.Ctx(txCtx).Raw(`
			SELECT COUNT(*) AS count
			  FROM agent_node_certificate nc
			  JOIN agent_certificate_authority ca
			    ON ca.tenant_id=nc.tenant_id AND ca.id=nc.certificate_authority_id
			   AND ca.status='enabled' AND ca.deleted_at IS NULL
			  JOIN agent_configuration c
			    ON c.tenant_id=nc.tenant_id AND c.runtime_environment_id=nc.runtime_environment_id
			   AND c.agent_type=$3 AND c.status='enabled' AND c.deleted_at IS NULL
			 WHERE nc.tenant_id=$1 AND nc.node_id=$2 AND nc.status='enabled'
			   AND nc.not_before<=NOW() AND nc.not_after>NOW() AND nc.deleted_at IS NULL
		`, tenantID, node.Id, node.AgentType).Scan(&trust); err != nil {
			return err
		}
		if trust.Count != 1 {
			return adminBusinessError("agent.node_certificate_invalidated")
		}
		if _, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: node.Id, TenantId: tenantID, Status: "pending"}).
			Data(do.AgentNode{Status: "offline", AvailableSlots: 0, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
			return err
		}
		result, err := pgmodel.PublicTX(txCtx, tx, dao.AgentIdentityLocator).
			Where(do.AgentIdentityLocator{TokenId: node.TokenId, TenantId: tenantID, NodeId: node.Id, Status: "disabled"}).
			Data(do.AgentIdentityLocator{Status: "active"}).Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return adminBusinessError("agent.node_locator_invalid")
		}
		return nil
	})
}

func (s *Service) NodeDrain(ctx context.Context, input agentmodel.NodeDrainInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := ensurePositiveID(input.Id, "agent.name_node_id"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: input.Id, TenantId: tenantID}).LockUpdate().Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 {
			return adminBusinessError("agent.node_not_found")
		}
		if node.Status == "disabled" || node.Status == "revoked" || node.Status == "pending" {
			return adminBusinessError("agent.node_drain_not_allowed")
		}
		// 管理员要求排空的状态没变就不动节点：字段权限按它比对，只读用户提交与库里相同的值能通过，
		// 这时再写状态会把 Agent 自己停机时的排空改成离线，随后给正在停机的进程下发恢复。
		if node.DrainRequested == input.Draining {
			return nil
		}
		status := "offline"
		if input.Draining {
			status = "draining"
		}
		_, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).
			Data(do.AgentNode{Status: status, DrainRequested: input.Draining, AvailableSlots: 0, UpdatedBy: userIDFromContext(ctx)}).Update()
		return err
	})
	if err == nil {
		s.jobCenterSvc.NotifyAgentCommands(ctx, tenantID)
	}
	return err
}

func (s *Service) NodeDelete(ctx context.Context, ids []int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	identities := make([]agentmodel.Identity, 0, len(ids))
	err = s.withNewTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var node entity.AgentNode
			if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
				Where(do.AgentNode{Id: id, TenantId: tenantID}).LockUpdate().Scan(&node)); err != nil {
				return err
			}
			if node.Id == 0 {
				return adminBusinessError("agent.node_not_found")
			}
			if err := ensureNoActiveNodeAttempts(txCtx, tx, tenantID, node.Id); err != nil {
				return err
			}
			if _, err := pgmodel.PublicTX(txCtx, tx, dao.AgentIdentityLocator).
				Where(do.AgentIdentityLocator{TokenId: node.TokenId, TenantId: tenantID}).Delete(); err != nil {
				return err
			}
			// 这个节点用过的接入票据一并作废：被删除的机器不能再用安装包里的票据重新接入。
			if _, err := tx.Model(dao.AgentEnrollmentTicket.Table()).Ctx(txCtx).
				Where(do.AgentEnrollmentTicket{TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId,
					UsedMachineId: node.MachineId, UsedAgentId: node.AgentId, Status: "consumed"}).
				Data(do.AgentEnrollmentTicket{Status: "revoked"}).Update(); err != nil {
				return err
			}
			// 节点证书随节点一起撤销并删除：连带删除之前检查有没有别的数据以强关系引用这些证书。
			certificateIDs, err := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
				Where(do.AgentNodeCertificate{TenantId: tenantID, NodeId: node.Id}).Fields("id").LockUpdate().Array()
			if err != nil {
				return err
			}
			for _, certificateID := range certificateIDs {
				if err := relations.ValidateDeletedDataReferences(referenceCheckContext(txCtx, tenantID), tx, "agent_node_certificate", certificateID.Int64(), true); err != nil {
					return err
				}
			}
			now, userID := gtime.Now(), userIDFromContext(ctx)
			certificateModel := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
				Where(do.AgentNodeCertificate{TenantId: tenantID, NodeId: node.Id})
			if _, err := certificateModel.Data(do.AgentNodeCertificate{
				Status: "revoked", RevokedAt: now, DeletedBy: userID, UpdatedBy: userID,
			}).Update(); err != nil {
				return err
			}
			if _, err := certificateModel.Delete(); err != nil {
				return err
			}
			// 证书已随节点撤销并删除（引用节点的证书不算）；诊断样本和执行分片、执行尝试里记下的节点是历史引用。
			if err := relations.ValidateDeletedDataReferences(referenceCheckContext(txCtx, tenantID), tx, "agent_node", node.Id, true); err != nil {
				return err
			}
			nodeModel := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID})
			if _, err := nodeModel.Data(do.AgentNode{
				Status: "revoked", AvailableSlots: 0, DeletedBy: userID, UpdatedBy: userID,
			}).Update(); err != nil {
				return err
			}
			if _, err := nodeModel.Delete(); err != nil {
				return err
			}
			identities = append(identities, agentmodel.Identity{TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId, AgentType: node.AgentType, AgentId: node.AgentId})
		}
		return nil
	})
	if err == nil {
		s.disconnectAgents(ctx, identities)
	}
	return err
}

// requireNodeApprovalPermission 要求当前账号有“批准节点”权限：签发接入票据等同于预先批准节点。
func requireNodeApprovalPermission(ctx context.Context) error {
	allowed, err := systemaccess.HasAnyAccessCode(ctx, userIDFromContext(ctx), []string{"agent-manager:node:approve"})
	if err != nil {
		return err
	}
	if !allowed {
		return adminPermissionError("agent.ticket_approval_permission_required")
	}
	return nil
}

func ensureNoActiveNodeAttempts(ctx context.Context, tx gdb.TX, tenantID string, nodeID int64) error {
	count, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{TenantId: tenantID, AgentId: nodeID}).
		WhereIn("status", []string{"dispatching", "running", "cancelling"}).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return adminBusinessError("agent.node_has_running_tasks")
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
