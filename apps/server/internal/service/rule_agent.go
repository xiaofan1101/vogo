package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
)

const (
	dataIntegrationAgentProtocolVersion = "v1"

	dataIntegrationAgentMessageHello         = "agent.hello"
	dataIntegrationAgentMessageHeartbeat     = "agent.heartbeat"
	dataIntegrationAgentMessageFieldsReport  = "agent.fields.report"
	dataIntegrationAgentMessageLogsReport    = "agent.logs.report"
	dataIntegrationAgentMessageMetricsReport = "agent.metrics.report"
	dataIntegrationAgentMessageCheckpoint    = "agent.checkpoint.report"

	dataIntegrationAgentMessageHelloAck     = "server.hello_ack"
	dataIntegrationAgentMessageHeartbeatAck = "server.heartbeat_ack"
	dataIntegrationAgentMessageError        = "server.error"
)

type DataIntegrationAgentTaskPlanInput struct {
	TenantId      string
	TaskId        int64
	SourceType    string
	ShardCount    int
	ConfigVersion int64
}

type DataIntegrationAgentCapacity struct {
	AgentId        string
	AvailableSlots int
	Capabilities   []string
}

type DataIntegrationAgentShardLease struct {
	TenantId      string `json:"tenantId"`
	TaskId        int64  `json:"taskId,string"`
	ShardKey      string `json:"shardKey"`
	AgentId       string `json:"agentId"`
	ConfigVersion int64  `json:"configVersion"`
}

type DataIntegrationAgentFieldReport struct {
	TenantId string                            `json:"tenantId"`
	TaskId   int64                             `json:"taskId"`
	AgentId  string                            `json:"agentId"`
	Fields   []DataIntegrationAgentFieldSample `json:"fields"`
}

type DataIntegrationAgentFieldSample struct {
	Path      string `json:"path"`
	Type      string `json:"type"`
	Sample    string `json:"sample"`
	Hash      string `json:"hash"`
	Count     int64  `json:"count"`
	NullCount int64  `json:"nullCount"`
}

type DataIntegrationAgentFieldProfile struct {
	TenantId     string           `json:"tenantId"`
	TaskId       int64            `json:"taskId,string"`
	FieldPath    string           `json:"fieldPath"`
	FieldType    string           `json:"fieldType"`
	TypeStats    map[string]int64 `json:"typeStats"`
	SampleValues []string         `json:"sampleValues"`
	Count        int64            `json:"count"`
	NullCount    int64            `json:"nullCount"`
	AgentIds     []string         `json:"agentIds"`
	FirstSeenAt  time.Time        `json:"firstSeenAt"`
	LastSeenAt   time.Time        `json:"lastSeenAt"`
}

type DataIntegrationAgentFieldSnapshot struct {
	TenantId         string   `json:"tenantId"`
	TaskId           int64    `json:"taskId,string"`
	Version          int64    `json:"version"`
	KnownFieldHashes []string `json:"knownFieldHashes"`
	MaxParseDepth    int      `json:"maxParseDepth,omitempty"`
}

type DataIntegrationAgentTaskMetric struct {
	TenantId      string  `json:"tenantId"`
	TaskId        int64   `json:"taskId,string"`
	TaskCode      string  `json:"taskCode"`
	SourceType    string  `json:"sourceType"`
	ConfigVersion int64   `json:"configVersion"`
	Status        string  `json:"status"`
	ReadTps       float64 `json:"readTps"`
	CleanTps      float64 `json:"cleanTps"`
	OutputTps     float64 `json:"outputTps"`
}

type DataIntegrationAgentShardMetric struct {
	TenantId      string `json:"tenantId"`
	TaskId        int64  `json:"taskId,string"`
	ShardKey      string `json:"shardKey"`
	ConfigVersion int64  `json:"configVersion"`
	Status        string `json:"status"`
	Checkpoint    string `json:"checkpoint"`
}

type DataIntegrationAgentMetricsReport struct {
	AgentId string                            `json:"agentId"`
	Tasks   []DataIntegrationAgentTaskMetric  `json:"tasks"`
	Shards  []DataIntegrationAgentShardMetric `json:"shards"`
}

type DataIntegrationAgentTaskStatus struct {
	TenantId      string    `json:"tenantId"`
	AgentId       string    `json:"agentId"`
	TaskId        int64     `json:"taskId,string"`
	TaskCode      string    `json:"taskCode"`
	SourceType    string    `json:"sourceType"`
	Status        string    `json:"status"`
	ShardCount    int       `json:"shardCount"`
	ConfigVersion int64     `json:"configVersion"`
	ReadTps       float64   `json:"readTps"`
	CleanTps      float64   `json:"cleanTps"`
	OutputTps     float64   `json:"outputTps"`
	LastSeenAt    time.Time `json:"lastSeenAt"`
}

type DataIntegrationAgentShardStatus struct {
	TenantId      string    `json:"tenantId"`
	AgentId       string    `json:"agentId"`
	TaskId        int64     `json:"taskId,string"`
	ShardKey      string    `json:"shardKey"`
	Status        string    `json:"status"`
	ConfigVersion int64     `json:"configVersion"`
	Checkpoint    string    `json:"checkpoint"`
	LastSeenAt    time.Time `json:"lastSeenAt"`
}

type DataIntegrationAgentRuntime struct {
	mu                sync.RWMutex
	agents            map[string]DataIntegrationAgentStatus
	fields            map[string]*DataIntegrationAgentFieldProfile
	fieldHashes       map[string]map[string]struct{}
	fieldReportHashes map[string]struct{}
	fieldVersions     map[string]int64
	shards            map[string]*DataIntegrationAgentShardStatus
	tasks             map[string]*DataIntegrationAgentTaskStatus
}

type DataIntegrationAgentStatus struct {
	AgentId        string    `json:"agentId"`
	Hostname       string    `json:"hostname"`
	Version        string    `json:"version"`
	Capabilities   []string  `json:"capabilities"`
	TotalSlots     int       `json:"totalSlots"`
	AvailableSlots int       `json:"availableSlots"`
	LastSeenAt     time.Time `json:"lastSeenAt"`
}

type dataIntegrationAgentEnvelope struct {
	Type      string          `json:"type"`
	RequestId string          `json:"requestId,omitempty"`
	SentAt    time.Time       `json:"sentAt,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

type dataIntegrationAgentHelloPayload struct {
	AgentId      string   `json:"agentId"`
	Hostname     string   `json:"hostname"`
	Version      string   `json:"version"`
	Capabilities []string `json:"capabilities"`
	Slots        struct {
		Total     int `json:"total"`
		Available int `json:"available"`
	} `json:"slots"`
}

type dataIntegrationAgentHeartbeatPayload struct {
	AgentId string `json:"agentId"`
	Slots   struct {
		Total     int `json:"total"`
		Available int `json:"available"`
	} `json:"slots"`
}

type sDataIntegrationAgent struct {
	runtime *DataIntegrationAgentRuntime
}

var dataIntegrationAgentService = &sDataIntegrationAgent{runtime: NewDataIntegrationAgentRuntime()}

func DataIntegrationAgent() *sDataIntegrationAgent {
	return dataIntegrationAgentService
}

func NewDataIntegrationAgentRuntime() *DataIntegrationAgentRuntime {
	return &DataIntegrationAgentRuntime{
		agents:            make(map[string]DataIntegrationAgentStatus),
		fields:            make(map[string]*DataIntegrationAgentFieldProfile),
		fieldHashes:       make(map[string]map[string]struct{}),
		fieldReportHashes: make(map[string]struct{}),
		fieldVersions:     make(map[string]int64),
		shards:            make(map[string]*DataIntegrationAgentShardStatus),
		tasks:             make(map[string]*DataIntegrationAgentTaskStatus),
	}
}

func BuildDataIntegrationAgentShardPlan(input DataIntegrationAgentTaskPlanInput, capacities []DataIntegrationAgentCapacity) []DataIntegrationAgentShardLease {
	if input.ShardCount <= 0 {
		return nil
	}
	leases := make([]DataIntegrationAgentShardLease, 0, input.ShardCount)
	shardIndex := 0
	for _, capacity := range capacities {
		if capacity.AgentId == "" || capacity.AvailableSlots <= 0 || !dataIntegrationAgentSupports(capacity.Capabilities, input.SourceType) {
			continue
		}
		for slot := 0; slot < capacity.AvailableSlots && shardIndex < input.ShardCount; slot++ {
			leases = append(leases, DataIntegrationAgentShardLease{
				TenantId:      input.TenantId,
				TaskId:        input.TaskId,
				ShardKey:      fmt.Sprintf("%s:%d:%d", input.SourceType, input.TaskId, shardIndex),
				AgentId:       capacity.AgentId,
				ConfigVersion: input.ConfigVersion,
			})
			shardIndex++
		}
		if shardIndex >= input.ShardCount {
			break
		}
	}
	return leases
}

func (r *DataIntegrationAgentRuntime) RecordAgentHello(payload dataIntegrationAgentHelloPayload) {
	if payload.AgentId == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents[payload.AgentId] = DataIntegrationAgentStatus{
		AgentId:        payload.AgentId,
		Hostname:       payload.Hostname,
		Version:        payload.Version,
		Capabilities:   append([]string{}, payload.Capabilities...),
		TotalSlots:     payload.Slots.Total,
		AvailableSlots: payload.Slots.Available,
		LastSeenAt:     time.Now(),
	}
}

func (r *DataIntegrationAgentRuntime) RecordHeartbeat(payload dataIntegrationAgentHeartbeatPayload) {
	if payload.AgentId == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	status := r.agents[payload.AgentId]
	status.AgentId = payload.AgentId
	status.TotalSlots = payload.Slots.Total
	status.AvailableSlots = payload.Slots.Available
	status.LastSeenAt = time.Now()
	r.agents[payload.AgentId] = status
}

func (r *DataIntegrationAgentRuntime) RecordShardLeases(leases []DataIntegrationAgentShardLease) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, lease := range leases {
		if lease.TenantId == "" || lease.TaskId == 0 || lease.AgentId == "" || lease.ShardKey == "" {
			continue
		}
		shardKey := dataIntegrationAgentShardStatusKey(lease.TenantId, lease.TaskId, lease.ShardKey)
		r.shards[shardKey] = &DataIntegrationAgentShardStatus{
			TenantId:      lease.TenantId,
			AgentId:       lease.AgentId,
			TaskId:        lease.TaskId,
			ShardKey:      lease.ShardKey,
			Status:        "assigned",
			ConfigVersion: lease.ConfigVersion,
			LastSeenAt:    now,
		}
		taskKey := dataIntegrationAgentTaskStatusKey(lease.TenantId, lease.AgentId, lease.TaskId)
		task := r.tasks[taskKey]
		if task == nil {
			task = &DataIntegrationAgentTaskStatus{
				TenantId:   lease.TenantId,
				AgentId:    lease.AgentId,
				TaskId:     lease.TaskId,
				Status:     "assigned",
				LastSeenAt: now,
			}
			r.tasks[taskKey] = task
		}
		task.ConfigVersion = lease.ConfigVersion
		task.LastSeenAt = now
	}
	r.refreshTaskShardCountsLocked()
}

func (r *DataIntegrationAgentRuntime) RecordMetricsReport(report DataIntegrationAgentMetricsReport) {
	if report.AgentId == "" {
		return
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, metric := range report.Tasks {
		if metric.TenantId == "" || metric.TaskId == 0 {
			continue
		}
		key := dataIntegrationAgentTaskStatusKey(metric.TenantId, report.AgentId, metric.TaskId)
		task := r.tasks[key]
		if task == nil {
			task = &DataIntegrationAgentTaskStatus{
				TenantId: metric.TenantId,
				AgentId:  report.AgentId,
				TaskId:   metric.TaskId,
			}
			r.tasks[key] = task
		}
		task.TaskCode = metric.TaskCode
		task.SourceType = metric.SourceType
		task.Status = normalizeDataIntegrationAgentStatus(metric.Status, "running")
		task.ConfigVersion = metric.ConfigVersion
		task.ReadTps = metric.ReadTps
		task.CleanTps = metric.CleanTps
		task.OutputTps = metric.OutputTps
		task.LastSeenAt = now
	}
	for _, metric := range report.Shards {
		if metric.TenantId == "" || metric.TaskId == 0 || metric.ShardKey == "" {
			continue
		}
		key := dataIntegrationAgentShardStatusKey(metric.TenantId, metric.TaskId, metric.ShardKey)
		shard := r.shards[key]
		if shard == nil {
			shard = &DataIntegrationAgentShardStatus{
				TenantId: metric.TenantId,
				TaskId:   metric.TaskId,
				ShardKey: metric.ShardKey,
			}
			r.shards[key] = shard
		}
		shard.AgentId = report.AgentId
		shard.Status = normalizeDataIntegrationAgentStatus(metric.Status, "running")
		if metric.ConfigVersion > 0 {
			shard.ConfigVersion = metric.ConfigVersion
		}
		shard.Checkpoint = metric.Checkpoint
		shard.LastSeenAt = now
	}
	r.refreshTaskShardCountsLocked()
}

func (r *DataIntegrationAgentRuntime) RecordFieldReport(report DataIntegrationAgentFieldReport) {
	if report.TenantId == "" || report.TaskId == 0 {
		return
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	snapshotKey := dataIntegrationAgentFieldSnapshotKey(report.TenantId, report.TaskId)
	if r.fieldHashes[snapshotKey] == nil {
		r.fieldHashes[snapshotKey] = make(map[string]struct{})
	}
	for _, field := range report.Fields {
		path := strings.TrimSpace(field.Path)
		if path == "" {
			continue
		}
		fieldHash := strings.TrimSpace(field.Hash)
		if fieldHash == "" {
			fieldHash = DataIntegrationAgentFieldHash(path, field.Type)
		}
		if _, ok := r.fieldHashes[snapshotKey][fieldHash]; !ok {
			r.fieldHashes[snapshotKey][fieldHash] = struct{}{}
			r.fieldVersions[snapshotKey]++
		}
		reportHash := dataIntegrationAgentFieldReportHash(report.TenantId, report.TaskId, report.AgentId, fieldHash, field.Sample)
		if _, ok := r.fieldReportHashes[reportHash]; ok {
			continue
		}
		r.fieldReportHashes[reportHash] = struct{}{}
		key := dataIntegrationAgentFieldKey(report.TenantId, report.TaskId, path)
		profile := r.fields[key]
		if profile == nil {
			profile = &DataIntegrationAgentFieldProfile{
				TenantId:    report.TenantId,
				TaskId:      report.TaskId,
				FieldPath:   path,
				FieldType:   field.Type,
				TypeStats:   make(map[string]int64),
				FirstSeenAt: now,
			}
			r.fields[key] = profile
		}
		if field.Type != "" {
			profile.TypeStats[field.Type] += maxDataIntegrationAgentInt64(field.Count, 1)
		}
		profile.FieldType = dataIntegrationAgentMergedFieldType(profile.TypeStats)
		profile.Count += field.Count
		profile.NullCount += field.NullCount
		profile.LastSeenAt = now
		profile.SampleValues = appendLimitedSample(profile.SampleValues, maskDataIntegrationAgentSample(path, field.Sample), 5)
		profile.AgentIds = appendUniqueString(profile.AgentIds, report.AgentId)
	}
}

func (r *DataIntegrationAgentRuntime) FieldSnapshot(tenantId string, taskId int64, maxParseDepth ...int) DataIntegrationAgentFieldSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	snapshotKey := dataIntegrationAgentFieldSnapshotKey(tenantId, taskId)
	hashes := make([]string, 0, len(r.fieldHashes[snapshotKey]))
	for hash := range r.fieldHashes[snapshotKey] {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)
	depth := 0
	if len(maxParseDepth) > 0 && maxParseDepth[0] > 0 {
		depth = maxParseDepth[0]
	}
	return DataIntegrationAgentFieldSnapshot{
		TenantId:         tenantId,
		TaskId:           taskId,
		Version:          r.fieldVersions[snapshotKey],
		KnownFieldHashes: hashes,
		MaxParseDepth:    depth,
	}
}

func (r *DataIntegrationAgentRuntime) FieldProfiles(tenantId string, taskId int64) []DataIntegrationAgentFieldProfile {
	r.mu.RLock()
	defer r.mu.RUnlock()
	profiles := make([]DataIntegrationAgentFieldProfile, 0)
	for _, profile := range r.fields {
		if profile.TenantId != tenantId || profile.TaskId != taskId {
			continue
		}
		cloned := *profile
		cloned.TypeStats = cloneStringInt64Map(profile.TypeStats)
		cloned.SampleValues = append([]string{}, profile.SampleValues...)
		cloned.AgentIds = append([]string{}, profile.AgentIds...)
		profiles = append(profiles, cloned)
	}
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].FieldPath < profiles[j].FieldPath
	})
	return profiles
}

func (r *DataIntegrationAgentRuntime) AgentStatuses() []DataIntegrationAgentStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]DataIntegrationAgentStatus, 0, len(r.agents))
	for _, status := range r.agents {
		status.Capabilities = append([]string{}, status.Capabilities...)
		items = append(items, status)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].AgentId < items[j].AgentId
	})
	return items
}

func (r *DataIntegrationAgentRuntime) TaskStatuses(tenantId, agentId string, taskId int64) []DataIntegrationAgentTaskStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]DataIntegrationAgentTaskStatus, 0, len(r.tasks))
	for _, status := range r.tasks {
		if tenantId != "" && status.TenantId != tenantId {
			continue
		}
		if agentId != "" && status.AgentId != agentId {
			continue
		}
		if taskId > 0 && status.TaskId != taskId {
			continue
		}
		items = append(items, *status)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].AgentId == items[j].AgentId {
			return items[i].TaskId < items[j].TaskId
		}
		return items[i].AgentId < items[j].AgentId
	})
	return items
}

func (r *DataIntegrationAgentRuntime) ShardStatuses(tenantId, agentId string, taskId int64) []DataIntegrationAgentShardStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]DataIntegrationAgentShardStatus, 0, len(r.shards))
	for _, status := range r.shards {
		if tenantId != "" && status.TenantId != tenantId {
			continue
		}
		if agentId != "" && status.AgentId != agentId {
			continue
		}
		if taskId > 0 && status.TaskId != taskId {
			continue
		}
		items = append(items, *status)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].TaskId == items[j].TaskId {
			return items[i].ShardKey < items[j].ShardKey
		}
		return items[i].TaskId < items[j].TaskId
	})
	return items
}

func (s *sRule) AgentList(ctx context.Context, req *v1.DataIntegrationAgentListReq) (*v1.DataIntegrationAgentListRes, error) {
	statuses := DataIntegrationAgent().runtime.AgentStatuses()
	items := make([]v1.DataIntegrationAgentItem, 0, len(statuses))
	for _, status := range statuses {
		items = append(items, v1.DataIntegrationAgentItem{
			AgentId:        status.AgentId,
			Hostname:       status.Hostname,
			Version:        status.Version,
			Capabilities:   status.Capabilities,
			TotalSlots:     status.TotalSlots,
			AvailableSlots: status.AvailableSlots,
			LastSeenAt:     status.LastSeenAt.Format(time.RFC3339),
		})
	}
	return &v1.DataIntegrationAgentListRes{Items: items, Total: len(items)}, nil
}

func (s *sRule) AgentFieldList(ctx context.Context, req *v1.DataIntegrationAgentFieldListReq) (*v1.DataIntegrationAgentFieldListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	profiles := DataIntegrationAgent().runtime.FieldProfiles(tenantId, req.TaskId)
	items := make([]v1.DataIntegrationAgentFieldItem, 0, len(profiles))
	for _, profile := range profiles {
		items = append(items, v1.DataIntegrationAgentFieldItem{
			TaskId:       profile.TaskId,
			FieldPath:    profile.FieldPath,
			FieldType:    profile.FieldType,
			TypeStats:    profile.TypeStats,
			SampleValues: profile.SampleValues,
			Count:        profile.Count,
			NullCount:    profile.NullCount,
			AgentIds:     profile.AgentIds,
			FirstSeenAt:  profile.FirstSeenAt.Format(time.RFC3339),
			LastSeenAt:   profile.LastSeenAt.Format(time.RFC3339),
		})
	}
	return &v1.DataIntegrationAgentFieldListRes{Items: items, Total: len(items)}, nil
}

func (s *sRule) AgentTaskList(ctx context.Context, req *v1.DataIntegrationAgentTaskListReq) (*v1.DataIntegrationAgentTaskListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	statuses := DataIntegrationAgent().runtime.TaskStatuses(tenantId, req.AgentId, req.TaskId)
	items := make([]v1.DataIntegrationAgentTaskItem, 0, len(statuses))
	for _, status := range statuses {
		items = append(items, v1.DataIntegrationAgentTaskItem{
			TenantId:      status.TenantId,
			AgentId:       status.AgentId,
			TaskId:        status.TaskId,
			TaskCode:      status.TaskCode,
			SourceType:    status.SourceType,
			Status:        status.Status,
			ShardCount:    status.ShardCount,
			ConfigVersion: status.ConfigVersion,
			ReadTps:       status.ReadTps,
			CleanTps:      status.CleanTps,
			OutputTps:     status.OutputTps,
			LastSeenAt:    formatDataIntegrationAgentTime(status.LastSeenAt),
		})
	}
	return &v1.DataIntegrationAgentTaskListRes{Items: items, Total: len(items)}, nil
}

func (s *sRule) AgentShardList(ctx context.Context, req *v1.DataIntegrationAgentShardListReq) (*v1.DataIntegrationAgentShardListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	statuses := DataIntegrationAgent().runtime.ShardStatuses(tenantId, req.AgentId, req.TaskId)
	items := make([]v1.DataIntegrationAgentShardItem, 0, len(statuses))
	for _, status := range statuses {
		items = append(items, v1.DataIntegrationAgentShardItem{
			TenantId:      status.TenantId,
			AgentId:       status.AgentId,
			TaskId:        status.TaskId,
			ShardKey:      status.ShardKey,
			Status:        status.Status,
			ConfigVersion: status.ConfigVersion,
			Checkpoint:    status.Checkpoint,
			LastSeenAt:    formatDataIntegrationAgentTime(status.LastSeenAt),
		})
	}
	return &v1.DataIntegrationAgentShardListRes{Items: items, Total: len(items)}, nil
}

func (s *sDataIntegrationAgent) ServeWebSocket(r *ghttp.Request) {
	ctx := r.Context()
	expectedToken := strings.TrimSpace(g.Cfg().MustGet(ctx, "rule.agentToken", "dev-rule-agent-token").String())
	token := strings.TrimSpace(r.GetHeader("X-Agent-Token"))
	if token == "" {
		token = strings.TrimSpace(r.Get("token").String())
	}
	if expectedToken != "" && token != expectedToken {
		r.Response.WriteStatus(http.StatusUnauthorized)
		return
	}
	ws, err := r.WebSocket()
	if err != nil {
		g.Log().Warningf(ctx, "agent websocket upgrade 失败: %v", err)
		r.Exit()
		return
	}
	defer ws.Close()
	s.serveConn(ctx, ws)
}

func (s *sDataIntegrationAgent) serveConn(ctx context.Context, ws *ghttp.WebSocket) {
	for {
		var envelope dataIntegrationAgentEnvelope
		if err := ws.ReadJSON(&envelope); err != nil {
			return
		}
		response, err := s.handleEnvelope(envelope)
		if err != nil {
			response = dataIntegrationAgentEnvelope{
				Type:      dataIntegrationAgentMessageError,
				RequestId: envelope.RequestId,
				SentAt:    time.Now(),
				Payload:   mustDataIntegrationAgentPayload(map[string]any{"message": err.Error()}),
			}
		}
		if response.Type == "" {
			continue
		}
		if err := ws.WriteJSON(response); err != nil {
			g.Log().Warningf(ctx, "agent websocket 写入失败: %v", err)
			return
		}
	}
}

func (s *sDataIntegrationAgent) handleEnvelope(envelope dataIntegrationAgentEnvelope) (dataIntegrationAgentEnvelope, error) {
	switch envelope.Type {
	case dataIntegrationAgentMessageHello:
		var payload dataIntegrationAgentHelloPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordAgentHello(payload)
		return dataIntegrationAgentEnvelope{
			Type:      dataIntegrationAgentMessageHelloAck,
			RequestId: envelope.RequestId,
			SentAt:    time.Now(),
			Payload: mustDataIntegrationAgentPayload(map[string]any{
				"accepted":        true,
				"protocolVersion": dataIntegrationAgentProtocolVersion,
			}),
		}, nil
	case dataIntegrationAgentMessageHeartbeat:
		var payload dataIntegrationAgentHeartbeatPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordHeartbeat(payload)
		return dataIntegrationAgentEnvelope{Type: dataIntegrationAgentMessageHeartbeatAck, RequestId: envelope.RequestId, SentAt: time.Now()}, nil
	case dataIntegrationAgentMessageFieldsReport:
		var payload DataIntegrationAgentFieldReport
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordFieldReport(payload)
		return dataIntegrationAgentEnvelope{
			Type:      "server.fields_ack",
			RequestId: envelope.RequestId,
			SentAt:    time.Now(),
			Payload:   mustDataIntegrationAgentPayload(s.runtime.FieldSnapshot(payload.TenantId, payload.TaskId)),
		}, nil
	case dataIntegrationAgentMessageMetricsReport:
		var payload DataIntegrationAgentMetricsReport
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordMetricsReport(payload)
		return dataIntegrationAgentEnvelope{Type: "server.ack", RequestId: envelope.RequestId, SentAt: time.Now()}, nil
	case dataIntegrationAgentMessageLogsReport, dataIntegrationAgentMessageCheckpoint:
		return dataIntegrationAgentEnvelope{Type: "server.ack", RequestId: envelope.RequestId, SentAt: time.Now()}, nil
	default:
		return dataIntegrationAgentEnvelope{}, fmt.Errorf("不支持的 agent 消息类型: %s", envelope.Type)
	}
}

func dataIntegrationAgentSupports(capabilities []string, sourceType string) bool {
	if sourceType == "" {
		return true
	}
	for _, capability := range capabilities {
		if capability == sourceType || capability == "*" {
			return true
		}
	}
	return false
}

func dataIntegrationAgentFieldKey(tenantId string, taskId int64, path string) string {
	return fmt.Sprintf("%s:%d:%s", tenantId, taskId, path)
}

func dataIntegrationAgentFieldSnapshotKey(tenantId string, taskId int64) string {
	return fmt.Sprintf("%s:%d", tenantId, taskId)
}

func dataIntegrationAgentTaskStatusKey(tenantId, agentId string, taskId int64) string {
	return fmt.Sprintf("%s:%s:%d", tenantId, agentId, taskId)
}

func dataIntegrationAgentShardStatusKey(tenantId string, taskId int64, shardKey string) string {
	return fmt.Sprintf("%s:%d:%s", tenantId, taskId, shardKey)
}

func DataIntegrationAgentFieldHash(path, fieldType string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(path) + "\x00" + strings.TrimSpace(fieldType)))
	return hex.EncodeToString(sum[:])
}

func dataIntegrationAgentFieldReportHash(tenantId string, taskId int64, agentId, fieldHash, sample string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s\x00%s\x00%s", tenantId, taskId, agentId, fieldHash, sample)))
	return hex.EncodeToString(sum[:])
}

func dataIntegrationAgentMergedFieldType(stats map[string]int64) string {
	if len(stats) == 0 {
		return ""
	}
	if len(stats) == 1 {
		for typ := range stats {
			return typ
		}
	}
	return "mixed"
}

func appendLimitedSample(samples []string, sample string, limit int) []string {
	if sample == "" {
		return samples
	}
	for _, existing := range samples {
		if existing == sample {
			return samples
		}
	}
	if len(samples) >= limit {
		return samples
	}
	return append(samples, sample)
}

func appendUniqueString(items []string, item string) []string {
	if item == "" {
		return items
	}
	for _, existing := range items {
		if existing == item {
			return items
		}
	}
	return append(items, item)
}

func maskDataIntegrationAgentSample(path, sample string) string {
	lower := strings.ToLower(path)
	for _, keyword := range []string{"password", "token", "secret", "authorization", "apikey", "api_key"} {
		if strings.Contains(lower, keyword) {
			return "***"
		}
	}
	return sample
}

func cloneStringInt64Map(input map[string]int64) map[string]int64 {
	output := make(map[string]int64, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func (r *DataIntegrationAgentRuntime) refreshTaskShardCountsLocked() {
	counts := make(map[string]int)
	for _, shard := range r.shards {
		key := dataIntegrationAgentTaskStatusKey(shard.TenantId, shard.AgentId, shard.TaskId)
		counts[key]++
	}
	for key, task := range r.tasks {
		task.ShardCount = counts[key]
	}
}

func normalizeDataIntegrationAgentStatus(status, fallback string) string {
	status = strings.TrimSpace(status)
	if status == "" {
		return fallback
	}
	return status
}

func formatDataIntegrationAgentTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

func maxDataIntegrationAgentInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func mustDataIntegrationAgentPayload(payload any) json.RawMessage {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return data
}
