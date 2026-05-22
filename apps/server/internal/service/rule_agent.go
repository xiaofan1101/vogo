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
	dataIntegrationAgentMessageStatsReport   = "agent.stats.report"
	dataIntegrationAgentMessageLogsReport    = "agent.logs.report"
	dataIntegrationAgentMessageMetricsReport = "agent.metrics.report"
	dataIntegrationAgentMessageCheckpoint    = "agent.checkpoint.report"

	dataIntegrationAgentMessageHelloAck     = "server.hello_ack"
	dataIntegrationAgentMessageHeartbeatAck = "server.heartbeat_ack"
	dataIntegrationAgentMessageError        = "server.error"
	dataIntegrationAgentMessageTaskConfig   = "server.task.config"
	dataIntegrationAgentMessageTaskStop     = "server.task.stop"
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

type DataIntegrationAgentTaskConfigPayload struct {
	TenantId      string                                `json:"tenantId"`
	TaskId        int64                                 `json:"taskId"`
	ConfigVersion int64                                 `json:"configVersion"`
	Shards        []DataIntegrationAgentTaskShard       `json:"shards"`
	Integration   DataIntegrationAgentIntegration       `json:"integration"`
	Clean         DataIntegrationAgentCleanConfig       `json:"clean"`
	Outputs       []DataIntegrationAgentOutputConfig    `json:"outputs"`
	FieldSnapshot DataIntegrationAgentFieldSnapshot     `json:"fieldSnapshot,omitempty"`
	Parallelism   DataIntegrationAgentParallelismConfig `json:"parallelism"`
}

type DataIntegrationAgentTaskShard struct {
	ShardKey string         `json:"shardKey"`
	Config   map[string]any `json:"config,omitempty"`
}

type DataIntegrationAgentIntegration struct {
	SourceType string         `json:"sourceType"`
	Config     map[string]any `json:"config"`
}

type DataIntegrationAgentCleanConfig struct {
	Enabled    bool             `json:"enabled"`
	Filter     map[string]any   `json:"filter,omitempty"`
	ParseDepth int              `json:"parseDepth,omitempty"`
	Steps      []map[string]any `json:"steps"`
}

type DataIntegrationAgentOutputConfig struct {
	Type   string         `json:"type"`
	Config map[string]any `json:"config"`
}

type DataIntegrationAgentParallelismConfig struct {
	ReaderConcurrency int `json:"readerConcurrency"`
	CleanWorkers      int `json:"cleanWorkers"`
	OutputWorkers     int `json:"outputWorkers"`
	MaxInFlight       int `json:"maxInFlight"`
	BatchSize         int `json:"batchSize"`
}

type DataIntegrationAgentTaskStopPayload struct {
	TenantId      string `json:"tenantId"`
	TaskId        int64  `json:"taskId"`
	ConfigVersion int64  `json:"configVersion,omitempty"`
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

type DataIntegrationAgentStatsReport struct {
	AgentId     string                            `json:"agentId"`
	WindowStart time.Time                         `json:"windowStart"`
	WindowEnd   time.Time                         `json:"windowEnd"`
	Metrics     []DataIntegrationAgentStatsMetric `json:"metrics"`
}

type DataIntegrationAgentStatsMetric struct {
	TenantId string `json:"tenantId"`
	TaskId   int64  `json:"taskId"`
	Name     string `json:"name"`
	GroupKey string `json:"groupKey,omitempty"`
	Value    int64  `json:"value"`
}

type DataIntegrationAgentAggregatedMetric struct {
	TenantId    string    `json:"tenantId"`
	TaskId      int64     `json:"taskId,string"`
	Name        string    `json:"name"`
	GroupKey    string    `json:"groupKey"`
	Value       int64     `json:"value"`
	WindowStart time.Time `json:"windowStart"`
	WindowEnd   time.Time `json:"windowEnd"`
	AgentIds    []string  `json:"agentIds"`
}

type DataIntegrationAgentStrategyRule struct {
	Id                  int64                                `json:"id"`
	Name                string                               `json:"name"`
	EventType           string                               `json:"eventType"`
	Decision            string                               `json:"decision"`
	ConditionExpression string                               `json:"conditionExpression"`
	Priority            int                                  `json:"priority"`
	StopOnMatch         bool                                 `json:"stopOnMatch"`
	Actions             []DataIntegrationAgentStrategyAction `json:"actions"`
}

type DataIntegrationAgentStrategyAction struct {
	ActionType   string         `json:"actionType"`
	ActionParams map[string]any `json:"actionParams"`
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
	stats             map[string]*DataIntegrationAgentAggregatedMetric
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
	runtime  *DataIntegrationAgentRuntime
	mu       sync.Mutex
	conns    map[string]*dataIntegrationAgentConn
	assigned map[string]map[int64]int64
}

type dataIntegrationAgentConn struct {
	agentId string
	ws      *ghttp.WebSocket
	mu      sync.Mutex
}

var dataIntegrationAgentService = &sDataIntegrationAgent{
	runtime:  NewDataIntegrationAgentRuntime(),
	conns:    make(map[string]*dataIntegrationAgentConn),
	assigned: make(map[string]map[int64]int64),
}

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
		stats:             make(map[string]*DataIntegrationAgentAggregatedMetric),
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

func (r *DataIntegrationAgentRuntime) RecordStatsReport(report DataIntegrationAgentStatsReport) {
	if report.AgentId == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, metric := range report.Metrics {
		if metric.TenantId == "" || metric.TaskId == 0 || metric.Name == "" {
			continue
		}
		key := dataIntegrationAgentStatsKey(metric.TenantId, metric.TaskId, metric.Name, metric.GroupKey)
		item := r.stats[key]
		if item == nil {
			item = &DataIntegrationAgentAggregatedMetric{
				TenantId:    metric.TenantId,
				TaskId:      metric.TaskId,
				Name:        metric.Name,
				GroupKey:    metric.GroupKey,
				WindowStart: report.WindowStart,
			}
			r.stats[key] = item
		}
		if item.WindowStart.IsZero() || report.WindowStart.Before(item.WindowStart) {
			item.WindowStart = report.WindowStart
		}
		if report.WindowEnd.After(item.WindowEnd) {
			item.WindowEnd = report.WindowEnd
		}
		item.Value += metric.Value
		item.AgentIds = appendUniqueString(item.AgentIds, report.AgentId)
	}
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

func (s *sDataIntegrationAgent) registerConn(agentId string, ws *ghttp.WebSocket) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns[agentId] = &dataIntegrationAgentConn{agentId: agentId, ws: ws}
	if s.assigned[agentId] == nil {
		s.assigned[agentId] = make(map[int64]int64)
	}
}

func (s *sDataIntegrationAgent) unregisterConn(agentId string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, agentId)
	delete(s.assigned, agentId)
}

func (s *sDataIntegrationAgent) HasConnections() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns) > 0
}

func (s *sDataIntegrationAgent) PushActiveTasks(ctx context.Context) {
	s.mu.Lock()
	conns := make(map[string]*dataIntegrationAgentConn, len(s.conns))
	for agentId, conn := range s.conns {
		conns[agentId] = conn
	}
	s.mu.Unlock()
	if len(conns) == 0 {
		return
	}
	tasks, err := Rule().loadActiveDataIntegrationCleanTasks(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "加载 agent 数据清洗任务失败: %v", err)
		return
	}
	statuses := s.runtime.AgentStatuses()
	activeByAgent := make(map[string]map[int64]int64)
	for _, task := range tasks {
		leases := BuildDataIntegrationAgentShardPlan(DataIntegrationAgentTaskPlanInput{
			TenantId:      task.TenantId,
			TaskId:        task.TaskId,
			SourceType:    task.SourceType,
			ShardCount:    dataIntegrationAgentTaskShardCount(task),
			ConfigVersion: dataIntegrationAgentTaskConfigVersion(task),
		}, dataIntegrationAgentCapacities(statuses))
		if len(leases) == 0 {
			continue
		}
		s.runtime.RecordShardLeases(leases)
		leasesByAgent := make(map[string][]DataIntegrationAgentShardLease)
		for _, lease := range leases {
			leasesByAgent[lease.AgentId] = append(leasesByAgent[lease.AgentId], lease)
		}
		for agentId, agentLeases := range leasesByAgent {
			conn := conns[agentId]
			if conn == nil {
				continue
			}
			payload, err := Rule().buildDataIntegrationAgentTaskConfig(ctx, task, agentLeases)
			if err != nil {
				g.Log().Warningf(ctx, "构建 agent 任务配置失败 [%s/%d]: %v", task.TenantId, task.TaskId, err)
				continue
			}
			if err := conn.writeJSON(dataIntegrationAgentEnvelope{
				Type:    dataIntegrationAgentMessageTaskConfig,
				SentAt:  time.Now(),
				Payload: mustDataIntegrationAgentPayload(payload),
			}); err != nil {
				g.Log().Warningf(ctx, "下发 agent 任务失败 [%s/%d -> %s]: %v", task.TenantId, task.TaskId, agentId, err)
				continue
			}
			if activeByAgent[agentId] == nil {
				activeByAgent[agentId] = make(map[int64]int64)
			}
			activeByAgent[agentId][task.TaskId] = agentLeases[0].ConfigVersion
		}
	}
	s.stopRemovedAssignments(ctx, activeByAgent, conns)
}

func (s *sDataIntegrationAgent) stopRemovedAssignments(ctx context.Context, activeByAgent map[string]map[int64]int64, conns map[string]*dataIntegrationAgentConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for agentId, assigned := range s.assigned {
		conn := conns[agentId]
		active := activeByAgent[agentId]
		for taskId, version := range assigned {
			if active != nil {
				if activeVersion, ok := active[taskId]; ok && activeVersion == version {
					continue
				}
			}
			if conn != nil {
				if err := conn.writeJSON(dataIntegrationAgentEnvelope{
					Type:   dataIntegrationAgentMessageTaskStop,
					SentAt: time.Now(),
					Payload: mustDataIntegrationAgentPayload(DataIntegrationAgentTaskStopPayload{
						TaskId:        taskId,
						ConfigVersion: version,
					}),
				}); err != nil {
					g.Log().Warningf(ctx, "停止 agent 任务失败 [%d -> %s]: %v", taskId, agentId, err)
				}
			}
			delete(assigned, taskId)
		}
		for taskId, version := range active {
			assigned[taskId] = version
		}
	}
	for agentId, active := range activeByAgent {
		if s.assigned[agentId] == nil {
			s.assigned[agentId] = make(map[int64]int64)
		}
		for taskId, version := range active {
			s.assigned[agentId][taskId] = version
		}
	}
}

func (c *dataIntegrationAgentConn) writeJSON(payload any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ws.WriteJSON(payload)
}

func dataIntegrationAgentCapacities(statuses []DataIntegrationAgentStatus) []DataIntegrationAgentCapacity {
	capacities := make([]DataIntegrationAgentCapacity, 0, len(statuses))
	for _, status := range statuses {
		capacities = append(capacities, DataIntegrationAgentCapacity{
			AgentId:        status.AgentId,
			AvailableSlots: status.AvailableSlots,
			Capabilities:   status.Capabilities,
		})
	}
	return capacities
}

func dataIntegrationAgentTaskShardCount(task dataIntegrationSourceRow) int {
	config := parseRuleConfig(task.TaskConfig)
	value := toInt64(config["readerConcurrency"])
	if value <= 0 {
		value = toInt64(config["shardCount"])
	}
	if value <= 0 {
		return 1
	}
	if value > 64 {
		return 64
	}
	return int(value)
}

func dataIntegrationAgentTaskConfigVersion(task dataIntegrationSourceRow) int64 {
	hash := sha256.Sum256([]byte(dataIntegrationCleanTaskSignature(task)))
	return int64(hash[0])<<56 | int64(hash[1])<<48 | int64(hash[2])<<40 | int64(hash[3])<<32 |
		int64(hash[4])<<24 | int64(hash[5])<<16 | int64(hash[6])<<8 | int64(hash[7])
}

func (s *sRule) buildDataIntegrationAgentTaskConfig(ctx context.Context, task dataIntegrationSourceRow, leases []DataIntegrationAgentShardLease) (DataIntegrationAgentTaskConfigPayload, error) {
	if len(leases) == 0 {
		return DataIntegrationAgentTaskConfigPayload{}, fmt.Errorf("agent task leases 不能为空")
	}
	sourceConfig, err := decryptRuleEndpointConfig(parseRuleConfig(task.Config), ruleConfigAesKey(ctx))
	if err != nil {
		return DataIntegrationAgentTaskConfigPayload{}, err
	}
	taskConfig, err := decryptRuleEndpointConfig(parseRuleConfig(task.TaskConfig), ruleConfigAesKey(ctx))
	if err != nil {
		return DataIntegrationAgentTaskConfigPayload{}, err
	}
	integrationConfig := mergeRuleConnectorConfig(sourceConfig, taskConfig)
	integrationConfig["_tenantId"] = task.TenantId
	integrationConfig["_taskId"] = task.TaskId
	integrationConfig["_sourceCode"] = task.Code
	integrationConfig["_eventType"] = task.EventType
	if task.SourceType == "kafka" && strings.TrimSpace(ruleConfigString(integrationConfig, "groupId")) == "" {
		integrationConfig["groupId"] = fmt.Sprintf("vogo-agent-%s-%d", task.TenantId, task.TaskId)
	}
	cleanConfig := parseRuleConfig(task.CleanConfig)
	outputs, err := s.buildDataIntegrationAgentOutputs(ctx, task.TenantId, task.EventType, normalizeRuleDispatchConfig(parseRuleConfig(task.DispatchConfig)))
	if err != nil {
		return DataIntegrationAgentTaskConfigPayload{}, err
	}
	return DataIntegrationAgentTaskConfigPayload{
		TenantId:      task.TenantId,
		TaskId:        task.TaskId,
		ConfigVersion: leases[0].ConfigVersion,
		Shards:        dataIntegrationAgentTaskShards(task, leases),
		Integration: DataIntegrationAgentIntegration{
			SourceType: task.SourceType,
			Config:     integrationConfig,
		},
		Clean: DataIntegrationAgentCleanConfig{
			Enabled:    task.CleanEnabled,
			Filter:     ruleConfigMap(cleanConfig, "filter"),
			ParseDepth: int(toInt64(cleanConfig["parseDepth"])),
			Steps:      ruleConfigMapSlice(cleanConfig, "steps"),
		},
		Outputs:       outputs,
		FieldSnapshot: DataIntegrationAgent().runtime.FieldSnapshot(task.TenantId, task.TaskId, int(toInt64(cleanConfig["parseDepth"]))),
		Parallelism: DataIntegrationAgentParallelismConfig{
			ReaderConcurrency: int(toInt64(taskConfig["readerConcurrency"])),
			CleanWorkers:      int(toInt64(taskConfig["cleanWorkers"])),
			OutputWorkers:     int(toInt64(taskConfig["outputWorkers"])),
			MaxInFlight:       int(toInt64(taskConfig["maxInFlight"])),
			BatchSize:         int(toInt64(taskConfig["batchSize"])),
		},
	}, nil
}

func dataIntegrationAgentTaskShards(task dataIntegrationSourceRow, leases []DataIntegrationAgentShardLease) []DataIntegrationAgentTaskShard {
	shards := make([]DataIntegrationAgentTaskShard, 0, len(leases))
	for _, lease := range leases {
		shards = append(shards, DataIntegrationAgentTaskShard{
			ShardKey: lease.ShardKey,
			Config:   leaseShardConfig(task, lease),
		})
	}
	return shards
}

func leaseShardConfig(task dataIntegrationSourceRow, lease DataIntegrationAgentShardLease) map[string]any {
	if task.SourceType != "kafka" {
		return nil
	}
	return map[string]any{"shardKey": lease.ShardKey}
}

func (s *sRule) buildDataIntegrationAgentOutputs(ctx context.Context, tenantId, eventType string, dispatchConfig map[string]any) ([]DataIntegrationAgentOutputConfig, error) {
	targets := ruleDispatchTargetsFromConfig(normalizeRuleDispatchConfig(dispatchConfig))
	outputs := make([]DataIntegrationAgentOutputConfig, 0, len(targets))
	for _, target := range targets {
		if !target.Enabled {
			continue
		}
		switch target.Type {
		case ruleDispatchTargetStrategyEngine:
			output, err := s.buildDataIntegrationAgentStrategyOutput(ctx, tenantId, eventType)
			if err != nil {
				return nil, err
			}
			outputs = append(outputs, output)
		case ruleDispatchTargetSink:
			output, err := s.loadDataIntegrationAgentSinkOutput(ctx, tenantId, target.SinkCode, target.Config)
			if err != nil {
				return nil, err
			}
			outputs = append(outputs, output)
		default:
			return nil, fmt.Errorf("分发目标类型无效: %s", target.Type)
		}
	}
	if len(outputs) == 0 {
		output, err := s.buildDataIntegrationAgentStrategyOutput(ctx, tenantId, eventType)
		if err != nil {
			return nil, err
		}
		outputs = append(outputs, output)
	}
	return outputs, nil
}

func (s *sRule) buildDataIntegrationAgentStrategyOutput(ctx context.Context, tenantId, eventType string) (DataIntegrationAgentOutputConfig, error) {
	rules, err := s.loadAgentStrategyRules(ctx, tenantId, eventType)
	if err != nil {
		return DataIntegrationAgentOutputConfig{}, err
	}
	sinks, err := s.loadAgentStrategySinks(ctx, tenantId, rules)
	if err != nil {
		return DataIntegrationAgentOutputConfig{}, err
	}
	return DataIntegrationAgentOutputConfig{
		Type: "strategy",
		Config: map[string]any{
			"rules": rules,
			"sinks": sinks,
		},
	}, nil
}

func (s *sRule) loadDataIntegrationAgentSinkOutput(ctx context.Context, tenantId, sinkCode string, overrideConfig map[string]any) (DataIntegrationAgentOutputConfig, error) {
	var sink struct {
		SinkType string `json:"sink_type"`
		Config   string `json:"config"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT sink_type, config::text AS config
		  FROM sys_data_integration_sink
		 WHERE tenant_id=$1 AND code=$2 AND status=1 AND deleted_at IS NULL
		 LIMIT 1`, tenantId, sinkCode).Scan(&sink); err != nil {
		return DataIntegrationAgentOutputConfig{}, err
	}
	if sink.SinkType == "" {
		return DataIntegrationAgentOutputConfig{}, fmt.Errorf("输出目标不存在或已停用: %s", sinkCode)
	}
	config, err := decryptRuleEndpointConfig(parseRuleConfig(sink.Config), ruleConfigAesKey(ctx))
	if err != nil {
		return DataIntegrationAgentOutputConfig{}, err
	}
	return DataIntegrationAgentOutputConfig{
		Type:   sink.SinkType,
		Config: mergeRuleConnectorConfig(config, overrideConfig),
	}, nil
}

func (s *sRule) loadAgentStrategyRules(ctx context.Context, tenantId, eventType string) ([]DataIntegrationAgentStrategyRule, error) {
	rules, err := s.loadRuntimeRules(ctx, tenantId, eventType)
	if err != nil {
		return nil, err
	}
	items := make([]DataIntegrationAgentStrategyRule, 0, len(rules))
	for _, rule := range rules {
		actions, err := s.loadActions(ctx, rule.TenantId, rule.Id)
		if err != nil {
			return nil, err
		}
		item := DataIntegrationAgentStrategyRule{
			Id:                  rule.Id,
			Name:                rule.Name,
			EventType:           rule.EventType,
			Decision:            rule.Decision,
			ConditionExpression: rule.ConditionExpression,
			Priority:            rule.Priority,
			StopOnMatch:         rule.StopOnMatch,
			Actions:             make([]DataIntegrationAgentStrategyAction, 0, len(actions)),
		}
		for _, action := range actions {
			item.Actions = append(item.Actions, DataIntegrationAgentStrategyAction{
				ActionType:   action.ActionType,
				ActionParams: action.ActionParams,
			})
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *sRule) loadAgentStrategySinks(ctx context.Context, tenantId string, rules []DataIntegrationAgentStrategyRule) (map[string]DataIntegrationAgentOutputConfig, error) {
	sinkCodes := map[string]struct{}{}
	for _, rule := range rules {
		for _, action := range rule.Actions {
			if action.ActionType != "output.send" && action.ActionType != "security.alert" {
				continue
			}
			sinkCode := strings.TrimSpace(fmt.Sprint(action.ActionParams["sinkCode"]))
			if sinkCode != "" {
				sinkCodes[sinkCode] = struct{}{}
			}
		}
	}
	result := make(map[string]DataIntegrationAgentOutputConfig, len(sinkCodes))
	for sinkCode := range sinkCodes {
		output, err := s.loadDataIntegrationAgentSinkOutput(ctx, tenantId, sinkCode, nil)
		if err != nil {
			return nil, err
		}
		result[sinkCode] = output
	}
	return result, nil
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
	agentId := ""
	defer func() {
		if agentId != "" {
			s.unregisterConn(agentId)
		}
	}()
	for {
		var envelope dataIntegrationAgentEnvelope
		if err := ws.ReadJSON(&envelope); err != nil {
			return
		}
		response, err := s.handleEnvelope(ctx, envelope)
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
		if envelope.Type == dataIntegrationAgentMessageHello {
			var payload dataIntegrationAgentHelloPayload
			if err := json.Unmarshal(envelope.Payload, &payload); err == nil && payload.AgentId != "" {
				agentId = payload.AgentId
				s.registerConn(payload.AgentId, ws)
				s.PushActiveTasks(ctx)
			}
		}
	}
}

func (s *sDataIntegrationAgent) handleEnvelope(ctx context.Context, envelope dataIntegrationAgentEnvelope) (dataIntegrationAgentEnvelope, error) {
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
	case dataIntegrationAgentMessageStatsReport:
		var payload DataIntegrationAgentStatsReport
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordStatsReport(payload)
		return dataIntegrationAgentEnvelope{Type: "server.ack", RequestId: envelope.RequestId, SentAt: time.Now()}, nil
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

func dataIntegrationAgentStatsKey(tenantId string, taskId int64, name, groupKey string) string {
	return fmt.Sprintf("%s:%d:%s:%s", tenantId, taskId, name, groupKey)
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
