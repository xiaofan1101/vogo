package service

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	_ "github.com/gogf/gf/contrib/nosql/redis/v2"
	"github.com/gogf/gf/v2/test/gtest"

	agentv1 "vogo/api/admin/agent"
	v1 "vogo/api/admin/strategy"
	"vogo/internal/dao"
)

func TestDataIntegrationAgentShardPlannerUsesAgentSlots(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		leases := BuildDataIntegrationAgentShardPlan(DataIntegrationAgentTaskPlanInput{
			TenantId:      "default",
			TaskId:        1001,
			SourceType:    "s3",
			ShardCount:    10,
			ConfigVersion: 3,
		}, []DataIntegrationAgentCapacity{
			{AgentId: "agent-a", AvailableSlots: 2, Capabilities: []string{"s3"}},
			{AgentId: "agent-b", AvailableSlots: 4, Capabilities: []string{"s3"}},
			{AgentId: "agent-c", AvailableSlots: 8, Capabilities: []string{"kafka"}},
		})

		t.Assert(len(leases), 6)
		t.Assert(countDataIntegrationAgentLeases(leases, "agent-a"), 2)
		t.Assert(countDataIntegrationAgentLeases(leases, "agent-b"), 4)
		t.Assert(countDataIntegrationAgentLeases(leases, "agent-c"), 0)
		for _, lease := range leases {
			t.Assert(lease.TaskId, int64(1001))
			t.Assert(lease.ConfigVersion, int64(3))
			t.AssertNE(lease.ShardKey, "")
		}
	})
}

func TestDataIntegrationAgentFieldProfileMergesAcrossAgents(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		runtime.RecordFieldReport(DataIntegrationAgentFieldReport{
			TenantId: "default",
			TaskId:   1001,
			AgentId:  "agent-a",
			Fields: []DataIntegrationAgentFieldSample{
				{Path: "payload.user.id", Type: "string", Sample: "10001", Count: 3, NullCount: 0},
				{Path: "payload.token", Type: "string", Sample: "secret-token", Count: 1, NullCount: 0},
			},
		})
		runtime.RecordFieldReport(DataIntegrationAgentFieldReport{
			TenantId: "default",
			TaskId:   1001,
			AgentId:  "agent-b",
			Fields: []DataIntegrationAgentFieldSample{
				{Path: "payload.user.id", Type: "number", Sample: "10002", Count: 2, NullCount: 1},
			},
		})

		profiles := runtime.FieldProfiles("default", 1001)
		userId := findDataIntegrationAgentFieldProfile(profiles, "payload.user.id")
		token := findDataIntegrationAgentFieldProfile(profiles, "payload.token")

		t.Assert(userId.FieldType, "mixed")
		t.Assert(userId.Count, int64(5))
		t.Assert(userId.NullCount, int64(1))
		t.Assert(len(userId.AgentIds), 2)
		t.Assert(token.SampleValues[0], "***")
	})
}

func TestDataIntegrationAgentRuntimeTracksTaskAndShardStatus(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		runtime.RecordShardLeases([]DataIntegrationAgentShardLease{
			{TenantId: "default", TaskId: 1001, ShardKey: "kafka:1001:0", AgentId: "agent-a", ConfigVersion: 7},
			{TenantId: "default", TaskId: 1001, ShardKey: "kafka:1001:1", AgentId: "agent-a", ConfigVersion: 7},
			{TenantId: "default", TaskId: 1002, ShardKey: "s3:1002:0", AgentId: "agent-b", ConfigVersion: 1},
		})
		runtime.RecordMetricsReport(DataIntegrationAgentMetricsReport{
			AgentId: "agent-a",
			Tasks: []DataIntegrationAgentTaskMetric{
				{TenantId: "default", TaskId: 1001, TaskCode: "risk-kafka", SourceType: "kafka", ConfigVersion: 7, Status: "running", ReadTps: 120.5, CleanTps: 118, OutputTps: 116},
			},
			Shards: []DataIntegrationAgentShardMetric{
				{TenantId: "default", TaskId: 1001, ShardKey: "kafka:1001:0", Status: "running", Checkpoint: "partition=0,offset=42"},
			},
		})

		tasks := runtime.TaskStatuses("default", "agent-a", 0)
		shards := runtime.ShardStatuses("default", "agent-a", 1001)

		t.Assert(len(tasks), 1)
		t.Assert(tasks[0].TaskId, int64(1001))
		t.Assert(tasks[0].ShardCount, 2)
		t.Assert(tasks[0].Status, "running")
		t.Assert(tasks[0].ReadTps, 120.5)
		t.Assert(len(shards), 2)
		t.Assert(shards[0].AgentId, "agent-a")
		t.Assert(findDataIntegrationAgentShardStatus(shards, "kafka:1001:0").Checkpoint, "partition=0,offset=42")
	})
}

func TestDataIntegrationAgentFieldSnapshotOnlyChangesForNewFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		report := DataIntegrationAgentFieldReport{
			TenantId: "default",
			TaskId:   1001,
			AgentId:  "agent-a",
			Fields: []DataIntegrationAgentFieldSample{
				{Path: "payload.user.id", Type: "string", Sample: "10001", Count: 3},
			},
		}
		runtime.RecordFieldReport(report)
		first := runtime.FieldSnapshot("default", 1001)
		runtime.RecordFieldReport(report)
		second := runtime.FieldSnapshot("default", 1001)

		t.Assert(first.Version, int64(1))
		t.Assert(first.Version, second.Version)
		t.Assert(len(first.KnownFieldHashes), 1)
		t.Assert(first.KnownFieldHashes[0], DataIntegrationAgentFieldHash("payload.user.id", "string"))
		t.Assert(runtime.FieldProfiles("default", 1001)[0].Count, int64(3))
	})
}

func TestDataIntegrationAgentFieldSnapshotCarriesParseDepth(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		snapshot := runtime.FieldSnapshot("default", 1001, 3)

		t.Assert(snapshot.MaxParseDepth, 3)
	})
}

func TestDataIntegrationAgentRuntimeMergesWindowStatsWithoutPayload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		runtime.RecordStatsReport(DataIntegrationAgentStatsReport{
			AgentId: "agent-a",
			Metrics: []DataIntegrationAgentStatsMetric{
				{TenantId: "default", TaskId: 1001, Name: "records.read", Value: 10},
				{TenantId: "default", TaskId: 1001, Name: "records.output", GroupKey: "risk-alert", Value: 3},
			},
		})
		runtime.RecordStatsReport(DataIntegrationAgentStatsReport{
			AgentId: "agent-b",
			Metrics: []DataIntegrationAgentStatsMetric{
				{TenantId: "default", TaskId: 1001, Name: "records.read", Value: 7},
			},
		})

		readMetric := runtime.stats[dataIntegrationAgentStatsKey("default", 1001, "records.read", "")]
		outputMetric := runtime.stats[dataIntegrationAgentStatsKey("default", 1001, "records.output", "risk-alert")]

		t.Assert(readMetric.Value, int64(17))
		t.Assert(len(readMetric.AgentIds), 2)
		t.Assert(outputMetric.Value, int64(3))
	})
}

func TestDataIntegrationAgentAdminApiTypesExposeRuntimeLists(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, target := range []any{
			agentv1.AgentListReq{},
			agentv1.AgentFieldListReq{},
			v1.DataIntegrationCleanTaskSampleReq{},
		} {
			meta, ok := reflect.TypeOf(target).FieldByName("Meta")
			t.Assert(ok, true)
			t.AssertNE(meta.Tag.Get("path"), "")
		}
		_, ok := reflect.TypeOf(agentv1.AgentFieldListReq{}).FieldByName("TaskId")
		t.Assert(ok, true)
	})
}

func TestDataIntegrationAgentCapacitiesSkipAgentsWithoutDispatch(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		capacities := dataIntegrationAgentCapacities([]DataIntegrationAgentStatus{
			{AgentId: "agent-a", DispatchAllowed: false, AvailableSlots: 8, Capabilities: []string{"kafka"}},
			{AgentId: "agent-b", DispatchAllowed: true, AvailableSlots: 2, Capabilities: []string{"kafka"}},
		})

		t.Assert(len(capacities), 1)
		t.Assert(capacities[0].AgentId, "agent-b")
	})
}

func TestLoadComputeAgentDispatchAllowedReturnsFalseForNewAgent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		agentId := "test-new-agent-dispatch"
		_, err := dao.SysComputeAgent.Ctx(ctx).Where("agent_id", agentId).Delete()
		t.AssertNil(err)

		allowed, err := loadComputeAgentDispatchAllowed(ctx, agentId)

		t.AssertNil(err)
		t.Assert(allowed, false)
	})
}

func TestDataIntegrationAgentHelloPersistsPendingAgent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		agentId := "test-agent-hello-pending"
		_, err := dao.SysComputeAgent.Ctx(ctx).Where("agent_id", agentId).Delete()
		t.AssertNil(err)
		t.Cleanup(func() {
			_, _ = dao.SysComputeAgent.Ctx(ctx).Where("agent_id", agentId).Delete()
		})

		payload := dataIntegrationAgentHelloPayload{
			AgentId:      agentId,
			Hostname:     "test-host",
			Version:      "0.1.0-test",
			Capabilities: []string{"kafka"},
			AgentIp:      []string{"10.0.0.5"},
		}
		payload.Slots.Total = 4
		payload.Slots.Available = 4
		rawPayload, err := json.Marshal(payload)
		t.AssertNil(err)

		response, err := DataIntegrationAgent().handleEnvelope(ctx, dataIntegrationAgentEnvelope{
			Type:    dataIntegrationAgentMessageHello,
			Payload: rawPayload,
		})
		t.AssertNil(err)
		t.Assert(response.Type, dataIntegrationAgentMessageHelloAck)

		var row struct {
			AgentId        string `json:"agent_id"`
			AgentIp        string `json:"agent_ip"`
			RegisterStatus string `json:"register_status"`
			DispatchStatus string `json:"dispatch_status"`
		}
		err = dao.SysComputeAgent.Ctx(ctx).
			Fields("agent_id, agent_ip::text AS agent_ip, register_status, dispatch_status").
			Where("agent_id", agentId).
			Scan(&row)
		t.AssertNil(err)
		t.Assert(row.AgentId, agentId)
		t.Assert(row.AgentIp, `["10.0.0.5"]`)
		t.Assert(row.RegisterStatus, "pending")
		t.Assert(row.DispatchStatus, "disabled")
	})
}

func countDataIntegrationAgentLeases(leases []DataIntegrationAgentShardLease, agentId string) int {
	count := 0
	for _, lease := range leases {
		if lease.AgentId == agentId {
			count++
		}
	}
	return count
}

func findDataIntegrationAgentFieldProfile(profiles []DataIntegrationAgentFieldProfile, path string) DataIntegrationAgentFieldProfile {
	for _, profile := range profiles {
		if profile.FieldPath == path {
			return profile
		}
	}
	return DataIntegrationAgentFieldProfile{}
}

func findDataIntegrationAgentShardStatus(items []DataIntegrationAgentShardStatus, shardKey string) DataIntegrationAgentShardStatus {
	for _, item := range items {
		if item.ShardKey == shardKey {
			return item
		}
	}
	return DataIntegrationAgentShardStatus{}
}
