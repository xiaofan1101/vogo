package jobcenter

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo-agent-scriptspec"

	"vogo/internal/dao"
	jobmodel "vogo/internal/model/jobcenter"
)

// catalogNodeStatuses 是参与内置脚本清单的 Agent 状态：已通过审核、注册过的节点；停用、吊销的不算。
var catalogNodeStatuses = []string{"online", "offline", "draining"}

type catalogNode struct {
	Id           int64       `json:"id"`
	RegisteredAt *gtime.Time `json:"registered_at"`
	Scripts      *gjson.Json `json:"scripts"`
}

// environmentScriptCatalog 汇总运行环境里 Agent 报的内置脚本：同一类型、名称的脚本，多个 Agent 报的说明不同时
// 取最近注册的那一份。tx 为空时在当前连接上查询。
func environmentScriptCatalog(ctx context.Context, tx gdb.TX, tenantID string, environmentID int64) ([]jobmodel.JobScriptItem, error) {
	model := dao.AgentNode.Ctx(ctx)
	if tx != nil {
		model = tx.Model(dao.AgentNode.Table()).Ctx(ctx)
	}
	var nodes []catalogNode
	if err := model.Fields("id,registered_at,scripts").
		Where("tenant_id", tenantID).Where("runtime_environment_id", environmentID).Where("agent_type", taskAgentType).
		WhereIn("status", catalogNodeStatuses).
		Order("registered_at DESC NULLS LAST,id DESC").Scan(&nodes); err != nil {
		return nil, err
	}
	index := map[string]int{}
	items := make([]jobmodel.JobScriptItem, 0)
	for _, node := range nodes {
		for _, spec := range nodeScripts(node.Scripts) {
			key := spec.Type + "/" + spec.Name
			if position, exists := index[key]; exists {
				items[position].AgentCount++
				continue
			}
			index[key] = len(items)
			items = append(items, jobmodel.JobScriptItem{Spec: spec, AgentCount: 1})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Spec.Type != items[j].Spec.Type {
			return items[i].Spec.Type < items[j].Spec.Type
		}
		return items[i].Spec.Name < items[j].Spec.Name
	})
	return items, nil
}

// nodeScripts 读出节点存的脚本说明；不合规的条目（注册时已校验过）跳过。
func nodeScripts(value *gjson.Json) []scriptspec.Spec {
	if value == nil || value.IsNil() {
		return nil
	}
	var specs []scriptspec.Spec
	if err := json.Unmarshal([]byte(value.String()), &specs); err != nil {
		return nil
	}
	result := make([]scriptspec.Spec, 0, len(specs))
	for _, spec := range specs {
		if scriptspec.ValidateSpec(spec) == nil {
			result = append(result, spec)
		}
	}
	return result
}

// environmentScript 返回运行环境里某个内置脚本的说明。
func environmentScript(ctx context.Context, tx gdb.TX, tenantID string, environmentID int64, scriptType, name string) (scriptspec.Spec, bool, error) {
	items, err := environmentScriptCatalog(ctx, tx, tenantID, environmentID)
	if err != nil {
		return scriptspec.Spec{}, false, err
	}
	for _, item := range items {
		if item.Spec.Type == scriptType && item.Spec.Name == name {
			return item.Spec, true, nil
		}
	}
	return scriptspec.Spec{}, false, nil
}

// nodeScriptDigest 返回节点报的某个 Python 脚本的内容摘要；Go 脚本、HTTP 任务和没报的脚本为空。
func nodeScriptDigest(value *gjson.Json, scriptType, name string) string {
	for _, spec := range nodeScripts(value) {
		if spec.Type == scriptType && spec.Name == name {
			return spec.Digest
		}
	}
	return ""
}

// JobScriptList 返回运行环境里可用的内置脚本，供编辑任务时选择。
func (s *Service) JobScriptList(ctx context.Context, environmentID int64) ([]jobmodel.JobScriptItem, error) {
	return environmentScriptCatalog(ctx, nil, tenantIdFromContext(ctx), environmentID)
}
