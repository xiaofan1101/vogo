package service

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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
	AgentId         string    `json:"agentId"`
	Hostname        string    `json:"hostname"`
	Version         string    `json:"version"`
	Capabilities    []string  `json:"capabilities"`
	DispatchAllowed bool      `json:"dispatchAllowed"`
	TotalSlots      int       `json:"totalSlots"`
	AvailableSlots  int       `json:"availableSlots"`
	LastSeenAt      time.Time `json:"lastSeenAt"`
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
	runtime    *DataIntegrationAgentRuntime
	mu         sync.Mutex
	conns      map[string]*dataIntegrationAgentConn
	assigned   map[string]map[int64]int64
	authNonces map[string]time.Time
}

type dataIntegrationAgentConn struct {
	agentId string
	ws      *ghttp.WebSocket
	mu      sync.Mutex
}

type dataIntegrationAgentAccessConfig struct {
	ClockSkewSeconds int                               `json:"clockSkewSeconds"`
	RegistryPath     string                            `json:"registryPath"`
	RequireMTLS      bool                              `json:"requireMtls"`
	CA               dataIntegrationAgentCAConfig      `json:"ca"`
	EnrollTokens     []dataIntegrationAgentEnrollToken `json:"enrollTokens"`
	Agents           []dataIntegrationAgentAccessItem  `json:"agents"`
}

type dataIntegrationAgentCAConfig struct {
	CertPath     string `json:"certPath"`
	KeyPath      string `json:"keyPath"`
	AutoGenerate bool   `json:"autoGenerate"`
	CommonName   string `json:"commonName"`
}

type dataIntegrationAgentEnrollToken struct {
	Name           string   `json:"name"`
	Token          string   `json:"token"`
	Disabled       bool     `json:"disabled"`
	AutoApprove    bool     `json:"autoApprove"`
	Capabilities   []string `json:"capabilities"`
	AllowedIpCidrs []string `json:"allowedIpCidrs"`
	CertTTLHours   int      `json:"certTtlHours"`
}

type dataIntegrationAgentAccessItem struct {
	AgentId                string   `json:"agentId"`
	Secret                 string   `json:"secret"`
	PreviousSecrets        []string `json:"previousSecrets"`
	CertificateFingerprint string   `json:"certificateFingerprint"`
	CertificatePem         string   `json:"certificatePem"`
	Disabled               bool     `json:"disabled"`
	AllowDispatch          bool     `json:"allowDispatch"`
	Capabilities           []string `json:"capabilities"`
	AllowedIpCidrs         []string `json:"allowedIpCidrs"`
	EnabledHeartbeat       bool     `json:"enabledHeartbeat"`
}

type dataIntegrationAgentAccessGrant struct {
	AgentId       string
	AllowDispatch bool
	Capabilities  []string
}

type dataIntegrationAgentAuthRequest struct {
	AgentId                string
	Timestamp              string
	Nonce                  string
	Path                   string
	Signature              string
	CertificateFingerprint string
	ClientIp               string
	PeerCertificates       []*x509.Certificate
}

type dataIntegrationAgentRegistry struct {
	Agents []dataIntegrationAgentRegistryEntry `json:"agents"`
}

type dataIntegrationAgentRegistryEntry struct {
	AgentId                string   `json:"agentId"`
	Hostname               string   `json:"hostname"`
	CertificateFingerprint string   `json:"certificateFingerprint"`
	CertificatePem         string   `json:"certificatePem"`
	AllowDispatch          bool     `json:"allowDispatch"`
	Disabled               bool     `json:"disabled"`
	Capabilities           []string `json:"capabilities"`
	AllowedIpCidrs         []string `json:"allowedIpCidrs"`
	RegisteredAt           string   `json:"registeredAt"`
	UpdatedAt              string   `json:"updatedAt"`
}

var dataIntegrationAgentService = &sDataIntegrationAgent{
	runtime:    NewDataIntegrationAgentRuntime(),
	conns:      make(map[string]*dataIntegrationAgentConn),
	assigned:   make(map[string]map[int64]int64),
	authNonces: make(map[string]time.Time),
}

func DataIntegrationAgent() *sDataIntegrationAgent {
	return dataIntegrationAgentService
}

func (s *sDataIntegrationAgent) ConfigureServerTLS(ctx context.Context, server *ghttp.Server) error {
	config := loadDataIntegrationAgentAccessConfig(ctx)
	if !config.RequireMTLS {
		return nil
	}
	caCert, _, _, err := loadOrCreateDataIntegrationAgentCA(config.CA, time.Now())
	if err != nil {
		return err
	}
	clientCAs := x509.NewCertPool()
	clientCAs.AddCert(caCert)
	server.SetTLSConfig(&tls.Config{
		ClientAuth: tls.VerifyClientCertIfGiven,
		ClientCAs:  clientCAs,
		MinVersion: tls.VersionTLS12,
	})
	return nil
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
	r.RecordAuthorizedAgentHello(payload, false)
}

func (r *DataIntegrationAgentRuntime) RecordAuthorizedAgentHello(payload dataIntegrationAgentHelloPayload, dispatchAllowed bool) {
	if payload.AgentId == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents[payload.AgentId] = DataIntegrationAgentStatus{
		AgentId:         payload.AgentId,
		Hostname:        payload.Hostname,
		Version:         payload.Version,
		Capabilities:    append([]string{}, payload.Capabilities...),
		DispatchAllowed: dispatchAllowed,
		TotalSlots:      payload.Slots.Total,
		AvailableSlots:  payload.Slots.Available,
		LastSeenAt:      time.Now(),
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

func (s *sDataIntegrationAgent) consumeAuthNonce(key string, expiresAt time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for nonceKey, expires := range s.authNonces {
		if !expires.After(now) {
			delete(s.authNonces, nonceKey)
		}
	}
	if _, ok := s.authNonces[key]; ok {
		return false
	}
	s.authNonces[key] = expiresAt
	return true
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
		if err := persistComputeAgentShardLeases(ctx, leases); err != nil {
			g.Log().Warningf(ctx, "持久化 agent 任务租约失败 [%s/%d]: %v", task.TenantId, task.TaskId, err)
		}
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

func (s *sRule) AgentEnroll(ctx context.Context, req *v1.DataIntegrationAgentEnrollReq) (*v1.DataIntegrationAgentEnrollRes, error) {
	config := loadDataIntegrationAgentAccessConfig(ctx)
	res, err := enrollDataIntegrationAgent(ctx, req, config, time.Now())
	if err != nil {
		return nil, err
	}
	if err := persistComputeAgentRegistration(ctx, req, res); err != nil {
		g.Log().Warningf(ctx, "持久化 agent 注册信息失败: %v", err)
	}
	return res, nil
}

func enrollDataIntegrationAgent(ctx context.Context, req *v1.DataIntegrationAgentEnrollReq, config dataIntegrationAgentAccessConfig, now time.Time) (*v1.DataIntegrationAgentEnrollRes, error) {
	token, ok := findDataIntegrationAgentEnrollToken(config, req.EnrollToken)
	if !ok {
		return nil, fmt.Errorf("agent 注册令牌无效")
	}
	csr, err := parseDataIntegrationAgentCSR(req.CsrPem)
	if err != nil {
		return nil, err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("agent CSR 签名无效: %w", err)
	}
	if csr.Subject.CommonName != "" && csr.Subject.CommonName != req.AgentId {
		return nil, fmt.Errorf("agent CSR 身份与请求不一致")
	}
	caCert, caKey, caCertPEM, err := loadOrCreateDataIntegrationAgentCA(config.CA, now)
	if err != nil {
		return nil, err
	}
	ttlHours := token.CertTTLHours
	if ttlHours <= 0 {
		ttlHours = 24 * 365
	}
	template := &x509.Certificate{
		SerialNumber:          dataIntegrationAgentSerialNumber(),
		Subject:               pkix.Name{CommonName: req.AgentId},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(time.Duration(ttlHours) * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, caCert, csr.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("签发 agent 证书失败: %w", err)
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, err
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}))
	fingerprint := dataIntegrationAgentCertificateFingerprint(cert)
	capabilities := intersectDataIntegrationAgentStrings(req.Capabilities, token.Capabilities)
	if len(capabilities) == 0 {
		capabilities = normalizeDataIntegrationAgentStrings(token.Capabilities)
	}
	registry, err := loadDataIntegrationAgentRegistry(config.RegistryPath)
	if err != nil {
		return nil, err
	}
	timestamp := now.Format(time.RFC3339)
	registry.Upsert(dataIntegrationAgentRegistryEntry{
		AgentId:                req.AgentId,
		Hostname:               req.Hostname,
		CertificateFingerprint: fingerprint,
		CertificatePem:         certPEM,
		AllowDispatch:          token.AutoApprove,
		Disabled:               false,
		Capabilities:           capabilities,
		AllowedIpCidrs:         normalizeDataIntegrationAgentStrings(token.AllowedIpCidrs),
		RegisteredAt:           timestamp,
		UpdatedAt:              timestamp,
	})
	if err := saveDataIntegrationAgentRegistry(config.RegistryPath, registry); err != nil {
		return nil, err
	}
	return &v1.DataIntegrationAgentEnrollRes{
		AgentId:          req.AgentId,
		CertificatePem:   certPEM,
		CaCertificatePem: string(caCertPEM),
		Fingerprint:      fingerprint,
		DispatchAllowed:  token.AutoApprove,
	}, nil
}

func findDataIntegrationAgentEnrollToken(config dataIntegrationAgentAccessConfig, token string) (dataIntegrationAgentEnrollToken, bool) {
	for _, item := range config.EnrollTokens {
		if !item.Disabled && strings.TrimSpace(item.Token) != "" && strings.TrimSpace(item.Token) == token {
			item.Capabilities = normalizeDataIntegrationAgentStrings(item.Capabilities)
			item.AllowedIpCidrs = normalizeDataIntegrationAgentStrings(item.AllowedIpCidrs)
			return item, true
		}
	}
	return dataIntegrationAgentEnrollToken{}, false
}

func parseDataIntegrationAgentCSR(csrPEM string) (*x509.CertificateRequest, error) {
	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil {
		return nil, fmt.Errorf("agent CSR PEM 无效")
	}
	return x509.ParseCertificateRequest(block.Bytes)
}

func loadOrCreateDataIntegrationAgentCA(config dataIntegrationAgentCAConfig, now time.Time) (*x509.Certificate, *rsa.PrivateKey, []byte, error) {
	if config.CertPath != "" && config.KeyPath != "" {
		if cert, key, certPEM, err := loadDataIntegrationAgentCA(config.CertPath, config.KeyPath); err == nil {
			return cert, key, certPEM, nil
		} else if !config.AutoGenerate {
			return nil, nil, nil, err
		}
	}
	if !config.AutoGenerate {
		return nil, nil, nil, fmt.Errorf("agent CA 不存在且未启用自动生成")
	}
	if config.CommonName == "" {
		config.CommonName = "vogo-agent-ca"
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber:          dataIntegrationAgentSerialNumber(),
		Subject:               pkix.Name{CommonName: config.CommonName},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, nil, err
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, nil, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if config.CertPath != "" && config.KeyPath != "" {
		if err := os.MkdirAll(filepath.Dir(config.CertPath), 0o700); err != nil {
			return nil, nil, nil, err
		}
		if err := os.WriteFile(config.CertPath, certPEM, 0o644); err != nil {
			return nil, nil, nil, err
		}
		if err := os.WriteFile(config.KeyPath, keyPEM, 0o600); err != nil {
			return nil, nil, nil, err
		}
	}
	return cert, key, certPEM, nil
}

func loadDataIntegrationAgentCA(certPath, keyPath string) (*x509.Certificate, *rsa.PrivateKey, []byte, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, nil, err
	}
	cert, err := parseDataIntegrationAgentCertificatePEM(string(certPEM))
	if err != nil {
		return nil, nil, nil, err
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, nil, nil, fmt.Errorf("agent CA 私钥 PEM 无效")
	}
	key, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, nil, nil, err
	}
	return cert, key, certPEM, nil
}

func dataIntegrationAgentSerialNumber() *big.Int {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return serial
}

func (s *sRule) AgentList(ctx context.Context, req *v1.DataIntegrationAgentListReq) (*v1.DataIntegrationAgentListRes, error) {
	if items, err := listPersistedComputeAgents(ctx); err == nil {
		return &v1.DataIntegrationAgentListRes{Items: items, Total: len(items)}, nil
	} else {
		g.Log().Warningf(ctx, "读取持久化 agent 列表失败，回退内存状态: %v", err)
	}
	statuses := DataIntegrationAgent().runtime.AgentStatuses()
	items := make([]v1.DataIntegrationAgentItem, 0, len(statuses))
	seen := map[string]struct{}{}
	for _, status := range statuses {
		seen[status.AgentId] = struct{}{}
		items = append(items, v1.DataIntegrationAgentItem{
			AgentId:         status.AgentId,
			Hostname:        status.Hostname,
			Version:         status.Version,
			Capabilities:    status.Capabilities,
			DispatchAllowed: status.DispatchAllowed,
			Online:          true,
			TotalSlots:      status.TotalSlots,
			AvailableSlots:  status.AvailableSlots,
			LastSeenAt:      status.LastSeenAt.Format(time.RFC3339),
		})
	}
	config := loadDataIntegrationAgentAccessConfig(ctx)
	if registry, err := loadDataIntegrationAgentRegistry(config.RegistryPath); err == nil {
		for _, entry := range registry.Agents {
			if _, ok := seen[entry.AgentId]; ok {
				continue
			}
			items = append(items, v1.DataIntegrationAgentItem{
				AgentId:         entry.AgentId,
				Hostname:        entry.Hostname,
				Capabilities:    entry.Capabilities,
				DispatchAllowed: entry.AllowDispatch && !entry.Disabled,
				Online:          false,
			})
		}
	}
	return &v1.DataIntegrationAgentListRes{Items: items, Total: len(items)}, nil
}

func (s *sRule) AgentFieldList(ctx context.Context, req *v1.DataIntegrationAgentFieldListReq) (*v1.DataIntegrationAgentFieldListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	if items, err := listPersistedComputeAgentFields(ctx, tenantId, req.TaskId); err == nil {
		return &v1.DataIntegrationAgentFieldListRes{Items: items, Total: len(items)}, nil
	} else {
		g.Log().Warningf(ctx, "读取持久化 agent 字段失败，回退内存状态: %v", err)
	}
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
	if items, err := listPersistedComputeAgentTasks(ctx, tenantId, req.AgentId, req.TaskId); err == nil {
		return &v1.DataIntegrationAgentTaskListRes{Items: items, Total: len(items)}, nil
	} else {
		g.Log().Warningf(ctx, "读取持久化 agent 任务失败，回退内存状态: %v", err)
	}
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
	if items, err := listPersistedComputeAgentShards(ctx, tenantId, req.AgentId, req.TaskId); err == nil {
		return &v1.DataIntegrationAgentShardListRes{Items: items, Total: len(items)}, nil
	} else {
		g.Log().Warningf(ctx, "读取持久化 agent 分片失败，回退内存状态: %v", err)
	}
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

func buildComputeAgentUpsertSQL() string {
	return `
		INSERT INTO public.sys_compute_agent
			(agent_id, hostname, version, capabilities, dispatch_status, online_status, total_slots, available_slots, last_seen_at, registered_at, updated_at)
		VALUES
			($1, $2, $3, CAST($4 AS jsonb), $5, 'online', $6, $7, $8, COALESCE((SELECT registered_at FROM public.sys_compute_agent WHERE agent_id=$1), $8), $8)
		ON CONFLICT (agent_id)
		DO UPDATE SET hostname = EXCLUDED.hostname,
		              version = EXCLUDED.version,
		              capabilities = EXCLUDED.capabilities,
		              dispatch_status = EXCLUDED.dispatch_status,
		              online_status = 'online',
		              total_slots = EXCLUDED.total_slots,
		              available_slots = EXCLUDED.available_slots,
		              last_seen_at = EXCLUDED.last_seen_at,
		              updated_at = EXCLUDED.updated_at`
}

func buildComputeAgentHeartbeatUpsertSQL() string {
	return `
		INSERT INTO public.sys_compute_agent_heartbeat
			(agent_id, total_slots, available_slots, payload, reported_at)
		VALUES
			($1, $2, $3, CAST($4 AS jsonb), $5)
		ON CONFLICT (agent_id)
		DO UPDATE SET total_slots = EXCLUDED.total_slots,
		              available_slots = EXCLUDED.available_slots,
		              payload = EXCLUDED.payload,
		              reported_at = EXCLUDED.reported_at`
}

func buildComputeAgentHeartbeatTouchSQL() string {
	return `
		UPDATE public.sys_compute_agent
		   SET total_slots = $2,
		       available_slots = $3,
		       online_status = 'online',
		       last_seen_at = $4,
		       updated_at = $4
		 WHERE agent_id = $1`
}

func buildComputeAgentRegistrationUpsertSQL() string {
	return `
		INSERT INTO public.sys_compute_agent
			(agent_id, hostname, capabilities, certificate_fingerprint, certificate_pem, dispatch_status, online_status, registered_at, updated_at)
		VALUES
			($1, $2, CAST($3 AS jsonb), $4, $5, $6, 'offline', $7, $7)
		ON CONFLICT (agent_id)
		DO UPDATE SET hostname = EXCLUDED.hostname,
		              capabilities = EXCLUDED.capabilities,
		              certificate_fingerprint = EXCLUDED.certificate_fingerprint,
		              certificate_pem = EXCLUDED.certificate_pem,
		              dispatch_status = EXCLUDED.dispatch_status,
		              updated_at = EXCLUDED.updated_at`
}

func buildComputeAgentTaskStatusUpsertSQL() string {
	return `
		INSERT INTO public.sys_compute_agent_task_status
			(tenant_id, agent_id, task_id, task_code, source_type, status, shard_count, config_version, read_tps, clean_tps, output_tps, last_seen_at, updated_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		ON CONFLICT (tenant_id, agent_id, task_id)
		DO UPDATE SET task_code = EXCLUDED.task_code,
		              source_type = EXCLUDED.source_type,
		              status = EXCLUDED.status,
		              shard_count = EXCLUDED.shard_count,
		              config_version = EXCLUDED.config_version,
		              read_tps = EXCLUDED.read_tps,
		              clean_tps = EXCLUDED.clean_tps,
		              output_tps = EXCLUDED.output_tps,
		              last_seen_at = EXCLUDED.last_seen_at,
		              updated_at = EXCLUDED.updated_at`
}

func buildComputeAgentShardStatusUpsertSQL() string {
	return `
		INSERT INTO public.sys_compute_agent_shard_status
			(tenant_id, task_id, shard_key, agent_id, status, config_version, checkpoint, last_seen_at, updated_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (tenant_id, task_id, shard_key)
		DO UPDATE SET agent_id = EXCLUDED.agent_id,
		              status = EXCLUDED.status,
		              config_version = EXCLUDED.config_version,
		              checkpoint = EXCLUDED.checkpoint,
		              last_seen_at = EXCLUDED.last_seen_at,
		              updated_at = EXCLUDED.updated_at`
}

func buildComputeAgentFieldProfileUpsertSQL() string {
	return `
		INSERT INTO public.sys_compute_agent_field_profile
			(tenant_id, task_id, field_path, field_type, type_stats, sample_values, count, null_count, agent_ids, first_seen_at, last_seen_at, updated_at)
		VALUES
			($1, $2, $3, $4, CAST($5 AS jsonb), CAST($6 AS jsonb), $7, $8, CAST($9 AS jsonb), $10, $11, $11)
		ON CONFLICT (tenant_id, task_id, field_path)
		DO UPDATE SET field_type = EXCLUDED.field_type,
		              type_stats = EXCLUDED.type_stats,
		              sample_values = EXCLUDED.sample_values,
		              count = EXCLUDED.count,
		              null_count = EXCLUDED.null_count,
		              agent_ids = EXCLUDED.agent_ids,
		              last_seen_at = EXCLUDED.last_seen_at,
		              updated_at = EXCLUDED.updated_at`
}

func persistComputeAgentHello(ctx context.Context, payload dataIntegrationAgentHelloPayload, dispatchAllowed bool) error {
	now := time.Now()
	dispatchStatus := "disabled"
	if dispatchAllowed {
		dispatchStatus = "enabled"
	}
	capabilitiesJSON := encodeRuleAny(normalizeDataIntegrationAgentStrings(payload.Capabilities))
	if _, err := g.DB().Ctx(ctx).Exec(ctx,
		buildComputeAgentUpsertSQL(),
		payload.AgentId,
		payload.Hostname,
		payload.Version,
		capabilitiesJSON,
		dispatchStatus,
		payload.Slots.Total,
		payload.Slots.Available,
		now,
	); err != nil {
		return err
	}
	cacheComputeAgentStatus(ctx, v1.DataIntegrationAgentItem{
		AgentId:         payload.AgentId,
		Hostname:        payload.Hostname,
		Version:         payload.Version,
		Capabilities:    normalizeDataIntegrationAgentStrings(payload.Capabilities),
		DispatchAllowed: dispatchAllowed,
		Online:          true,
		TotalSlots:      payload.Slots.Total,
		AvailableSlots:  payload.Slots.Available,
		LastSeenAt:      now.Format(time.RFC3339),
	})
	return nil
}

func persistComputeAgentHeartbeat(ctx context.Context, payload dataIntegrationAgentHeartbeatPayload) error {
	now := time.Now()
	rawPayload := encodeRuleAny(payload)
	if _, err := g.DB().Ctx(ctx).Exec(ctx,
		buildComputeAgentHeartbeatUpsertSQL(),
		payload.AgentId,
		payload.Slots.Total,
		payload.Slots.Available,
		rawPayload,
		now,
	); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx, buildComputeAgentHeartbeatTouchSQL(), payload.AgentId, payload.Slots.Total, payload.Slots.Available, now)
	return err
}

func persistComputeAgentRegistration(ctx context.Context, req *v1.DataIntegrationAgentEnrollReq, res *v1.DataIntegrationAgentEnrollRes) error {
	now := time.Now()
	dispatchStatus := "disabled"
	if res.DispatchAllowed {
		dispatchStatus = "enabled"
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		buildComputeAgentRegistrationUpsertSQL(),
		res.AgentId,
		req.Hostname,
		encodeRuleAny(normalizeDataIntegrationAgentStrings(req.Capabilities)),
		res.Fingerprint,
		res.CertificatePem,
		dispatchStatus,
		now,
	)
	return err
}

func persistComputeAgentShardLeases(ctx context.Context, leases []DataIntegrationAgentShardLease) error {
	now := time.Now()
	for _, lease := range leases {
		if lease.TenantId == "" || lease.AgentId == "" || lease.TaskId == 0 || lease.ShardKey == "" {
			continue
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			buildComputeAgentShardStatusUpsertSQL(),
			lease.TenantId,
			lease.TaskId,
			lease.ShardKey,
			lease.AgentId,
			"assigned",
			lease.ConfigVersion,
			"",
			now,
		); err != nil {
			return err
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			buildComputeAgentTaskStatusUpsertSQL(),
			lease.TenantId,
			lease.AgentId,
			lease.TaskId,
			"",
			"",
			"assigned",
			0,
			lease.ConfigVersion,
			0,
			0,
			0,
			now,
		); err != nil {
			return err
		}
	}
	return nil
}

func persistComputeAgentMetricsReport(ctx context.Context, report DataIntegrationAgentMetricsReport) error {
	now := time.Now()
	for _, metric := range report.Tasks {
		if metric.TenantId == "" || metric.TaskId == 0 {
			continue
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			buildComputeAgentTaskStatusUpsertSQL(),
			metric.TenantId,
			report.AgentId,
			metric.TaskId,
			metric.TaskCode,
			metric.SourceType,
			normalizeDataIntegrationAgentStatus(metric.Status, "running"),
			0,
			metric.ConfigVersion,
			metric.ReadTps,
			metric.CleanTps,
			metric.OutputTps,
			now,
		); err != nil {
			return err
		}
	}
	for _, metric := range report.Shards {
		if metric.TenantId == "" || metric.TaskId == 0 || metric.ShardKey == "" {
			continue
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			buildComputeAgentShardStatusUpsertSQL(),
			metric.TenantId,
			metric.TaskId,
			metric.ShardKey,
			report.AgentId,
			normalizeDataIntegrationAgentStatus(metric.Status, "running"),
			metric.ConfigVersion,
			metric.Checkpoint,
			now,
		); err != nil {
			return err
		}
	}
	return nil
}

func persistComputeAgentFieldProfiles(ctx context.Context, profiles []DataIntegrationAgentFieldProfile) error {
	now := time.Now()
	for _, profile := range profiles {
		if profile.TenantId == "" || profile.TaskId == 0 || profile.FieldPath == "" {
			continue
		}
		firstSeenAt := profile.FirstSeenAt
		if firstSeenAt.IsZero() {
			firstSeenAt = now
		}
		lastSeenAt := profile.LastSeenAt
		if lastSeenAt.IsZero() {
			lastSeenAt = now
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			buildComputeAgentFieldProfileUpsertSQL(),
			profile.TenantId,
			profile.TaskId,
			profile.FieldPath,
			profile.FieldType,
			encodeRuleAny(profile.TypeStats),
			encodeRuleAny(profile.SampleValues),
			profile.Count,
			profile.NullCount,
			encodeRuleAny(profile.AgentIds),
			firstSeenAt,
			lastSeenAt,
		); err != nil {
			return err
		}
	}
	return nil
}

func listPersistedComputeAgents(ctx context.Context) ([]v1.DataIntegrationAgentItem, error) {
	type agentRow struct {
		AgentId         string    `json:"agent_id"`
		Hostname        string    `json:"hostname"`
		Version         string    `json:"version"`
		Capabilities    string    `json:"capabilities"`
		DispatchAllowed bool      `json:"dispatch_allowed"`
		Online          bool      `json:"online"`
		TotalSlots      int       `json:"total_slots"`
		AvailableSlots  int       `json:"available_slots"`
		LastSeenAt      time.Time `json:"last_seen_at"`
	}
	var rows []agentRow
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT agent_id, hostname, version, capabilities::text AS capabilities,
		       dispatch_status = 'enabled' AS dispatch_allowed,
		       online_status = 'online' AND last_seen_at >= NOW() - INTERVAL '2 minutes' AS online,
		       total_slots, available_slots, last_seen_at
		  FROM public.sys_compute_agent
		 ORDER BY agent_id ASC
	`).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationAgentItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.DataIntegrationAgentItem{
			AgentId:         row.AgentId,
			Hostname:        row.Hostname,
			Version:         row.Version,
			Capabilities:    parseJSONStrings(row.Capabilities),
			DispatchAllowed: row.DispatchAllowed,
			Online:          row.Online,
			TotalSlots:      row.TotalSlots,
			AvailableSlots:  row.AvailableSlots,
			LastSeenAt:      formatDataIntegrationAgentTime(row.LastSeenAt),
		})
	}
	return items, nil
}

func listPersistedComputeAgentFields(ctx context.Context, tenantId string, taskId int64) ([]v1.DataIntegrationAgentFieldItem, error) {
	type fieldRow struct {
		TaskId       int64     `json:"task_id"`
		FieldPath    string    `json:"field_path"`
		FieldType    string    `json:"field_type"`
		TypeStats    string    `json:"type_stats"`
		SampleValues string    `json:"sample_values"`
		Count        int64     `json:"count"`
		NullCount    int64     `json:"null_count"`
		AgentIds     string    `json:"agent_ids"`
		FirstSeenAt  time.Time `json:"first_seen_at"`
		LastSeenAt   time.Time `json:"last_seen_at"`
	}
	var rows []fieldRow
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT task_id, field_path, field_type, type_stats::text AS type_stats,
		       sample_values::text AS sample_values, count, null_count,
		       agent_ids::text AS agent_ids, first_seen_at, last_seen_at
		  FROM public.sys_compute_agent_field_profile
		 WHERE tenant_id = $1 AND task_id = $2
		 ORDER BY field_path ASC
	`, tenantId, taskId).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationAgentFieldItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.DataIntegrationAgentFieldItem{
			TaskId:       row.TaskId,
			FieldPath:    row.FieldPath,
			FieldType:    row.FieldType,
			TypeStats:    parseJSONInt64Map(row.TypeStats),
			SampleValues: parseJSONStrings(row.SampleValues),
			Count:        row.Count,
			NullCount:    row.NullCount,
			AgentIds:     parseJSONStrings(row.AgentIds),
			FirstSeenAt:  formatDataIntegrationAgentTime(row.FirstSeenAt),
			LastSeenAt:   formatDataIntegrationAgentTime(row.LastSeenAt),
		})
	}
	return items, nil
}

func listPersistedComputeAgentTasks(ctx context.Context, tenantId, agentId string, taskId int64) ([]v1.DataIntegrationAgentTaskItem, error) {
	where := "tenant_id = $1"
	args := []any{tenantId}
	argIdx := 2
	if agentId != "" {
		where += fmt.Sprintf(" AND agent_id = $%d", argIdx)
		args = append(args, agentId)
		argIdx++
	}
	if taskId > 0 {
		where += fmt.Sprintf(" AND task_id = $%d", argIdx)
		args = append(args, taskId)
	}
	var rows []DataIntegrationAgentTaskStatus
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(`
		SELECT tenant_id, agent_id, task_id, task_code, source_type, status, shard_count,
		       config_version, read_tps, clean_tps, output_tps, last_seen_at
		  FROM public.sys_compute_agent_task_status
		 WHERE %s
		 ORDER BY agent_id ASC, task_id ASC
	`, where), args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationAgentTaskItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.DataIntegrationAgentTaskItem{
			TenantId:      row.TenantId,
			AgentId:       row.AgentId,
			TaskId:        row.TaskId,
			TaskCode:      row.TaskCode,
			SourceType:    row.SourceType,
			Status:        row.Status,
			ShardCount:    row.ShardCount,
			ConfigVersion: row.ConfigVersion,
			ReadTps:       row.ReadTps,
			CleanTps:      row.CleanTps,
			OutputTps:     row.OutputTps,
			LastSeenAt:    formatDataIntegrationAgentTime(row.LastSeenAt),
		})
	}
	return items, nil
}

func listPersistedComputeAgentShards(ctx context.Context, tenantId, agentId string, taskId int64) ([]v1.DataIntegrationAgentShardItem, error) {
	where := "tenant_id = $1"
	args := []any{tenantId}
	argIdx := 2
	if agentId != "" {
		where += fmt.Sprintf(" AND agent_id = $%d", argIdx)
		args = append(args, agentId)
		argIdx++
	}
	if taskId > 0 {
		where += fmt.Sprintf(" AND task_id = $%d", argIdx)
		args = append(args, taskId)
	}
	var rows []DataIntegrationAgentShardStatus
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(`
		SELECT tenant_id, agent_id, task_id, shard_key, status, config_version, checkpoint, last_seen_at
		  FROM public.sys_compute_agent_shard_status
		 WHERE %s
		 ORDER BY task_id ASC, shard_key ASC
	`, where), args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationAgentShardItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.DataIntegrationAgentShardItem{
			TenantId:      row.TenantId,
			AgentId:       row.AgentId,
			TaskId:        row.TaskId,
			ShardKey:      row.ShardKey,
			Status:        row.Status,
			ConfigVersion: row.ConfigVersion,
			Checkpoint:    row.Checkpoint,
			LastSeenAt:    formatDataIntegrationAgentTime(row.LastSeenAt),
		})
	}
	return items, nil
}

func cacheComputeAgentStatus(ctx context.Context, item v1.DataIntegrationAgentItem) {
	data, err := json.Marshal(item)
	if err != nil {
		return
	}
	key := "compute:agent:status:" + item.AgentId
	if _, err := g.Redis().Set(ctx, key, string(data)); err != nil {
		g.Log().Debugf(ctx, "写入 agent Redis 缓存失败: %v", err)
		return
	}
	_, _ = g.Redis().Expire(ctx, key, 180)
}

func parseJSONStrings(raw string) []string {
	var result []string
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return []string{}
	}
	if result == nil {
		return []string{}
	}
	return result
}

func parseJSONInt64Map(raw string) map[string]int64 {
	var result map[string]int64
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return map[string]int64{}
	}
	if result == nil {
		return map[string]int64{}
	}
	return result
}

func loadDataIntegrationAgentAccessConfig(ctx context.Context) dataIntegrationAgentAccessConfig {
	config := dataIntegrationAgentAccessConfig{ClockSkewSeconds: 300}
	if err := g.Cfg().MustGet(ctx, "rule.agentAuth").Scan(&config); err != nil {
		g.Log().Warningf(ctx, "读取 agent 认证配置失败: %v", err)
	}
	if config.ClockSkewSeconds <= 0 {
		config.ClockSkewSeconds = 300
	}
	if config.RegistryPath == "" {
		config.RegistryPath = "./manifest/config/agent_registry.json"
	}
	if config.CA.CertPath == "" {
		config.CA.CertPath = "./manifest/config/agent_ca.crt"
	}
	if config.CA.KeyPath == "" {
		config.CA.KeyPath = "./manifest/config/agent_ca.key"
	}
	if config.CA.CommonName == "" {
		config.CA.CommonName = "vogo-agent-ca"
	}
	return config
}

func verifyDataIntegrationAgentAuth(req dataIntegrationAgentAuthRequest, config dataIntegrationAgentAccessConfig, now time.Time, consumeNonce func(key string, expiresAt time.Time) bool) (dataIntegrationAgentAccessGrant, error) {
	if strings.TrimSpace(req.AgentId) == "" {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent id 不能为空")
	}
	if len(req.PeerCertificates) > 0 {
		return verifyDataIntegrationAgentCertificate(req, config, req.PeerCertificates[0], now)
	}
	if config.RequireMTLS {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 必须使用 mTLS 客户端证书")
	}
	if strings.TrimSpace(req.Timestamp) == "" || strings.TrimSpace(req.Nonce) == "" || strings.TrimSpace(req.Signature) == "" || strings.TrimSpace(req.CertificateFingerprint) == "" {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 证书签名参数不完整")
	}
	entry, err := dataIntegrationAgentRegistryEntryByAgent(config.RegistryPath, req.AgentId)
	if err != nil {
		return dataIntegrationAgentAccessGrant{}, err
	}
	if entry.Disabled || !strings.EqualFold(entry.CertificateFingerprint, req.CertificateFingerprint) {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 不在白名单中或已停用")
	}
	if !dataIntegrationAgentIpAllowed(req.ClientIp, entry.AllowedIpCidrs) {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 来源 IP 不在白名单中")
	}
	timestamp, err := strconv.ParseInt(req.Timestamp, 10, 64)
	if err != nil {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 时间戳无效")
	}
	skewSeconds := config.ClockSkewSeconds
	if skewSeconds <= 0 {
		skewSeconds = 300
	}
	delta := now.Unix() - timestamp
	if delta < 0 {
		delta = -delta
	}
	if delta > int64(skewSeconds) {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 签名已过期")
	}
	cert, err := parseDataIntegrationAgentCertificatePEM(entry.CertificatePem)
	if err != nil {
		return dataIntegrationAgentAccessGrant{}, err
	}
	if err := verifyDataIntegrationAgentCertificateSignature(cert, req); err != nil {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 签名不匹配")
	}
	nonceKey := req.AgentId + ":" + req.Nonce
	if consumeNonce != nil && !consumeNonce(nonceKey, now.Add(time.Duration(skewSeconds)*time.Second)) {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent nonce 已使用")
	}
	return dataIntegrationAgentGrantFromRegistryEntry(entry), nil
}

func findDataIntegrationAgentAccessItem(config dataIntegrationAgentAccessConfig, agentId string) (dataIntegrationAgentAccessItem, bool) {
	for _, item := range config.Agents {
		if strings.TrimSpace(item.AgentId) == agentId {
			item.AgentId = strings.TrimSpace(item.AgentId)
			item.Secret = strings.TrimSpace(item.Secret)
			item.PreviousSecrets = normalizeDataIntegrationAgentStrings(item.PreviousSecrets)
			item.Capabilities = normalizeDataIntegrationAgentStrings(item.Capabilities)
			item.AllowedIpCidrs = normalizeDataIntegrationAgentStrings(item.AllowedIpCidrs)
			return item, true
		}
	}
	return dataIntegrationAgentAccessItem{}, false
}

func verifyDataIntegrationAgentCertificate(req dataIntegrationAgentAuthRequest, config dataIntegrationAgentAccessConfig, cert *x509.Certificate, now time.Time) (dataIntegrationAgentAccessGrant, error) {
	entry, err := dataIntegrationAgentRegistryEntryByAgent(config.RegistryPath, req.AgentId)
	if err != nil {
		return dataIntegrationAgentAccessGrant{}, err
	}
	if entry.Disabled {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 已停用")
	}
	if cert.Subject.CommonName != req.AgentId {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 证书身份不匹配")
	}
	if !strings.EqualFold(entry.CertificateFingerprint, dataIntegrationAgentCertificateFingerprint(cert)) {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 证书未注册")
	}
	if now.After(cert.NotAfter) || now.Before(cert.NotBefore) {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 证书不在有效期")
	}
	if !dataIntegrationAgentIpAllowed(req.ClientIp, entry.AllowedIpCidrs) {
		return dataIntegrationAgentAccessGrant{}, fmt.Errorf("agent 来源 IP 不在白名单中")
	}
	return dataIntegrationAgentGrantFromRegistryEntry(entry), nil
}

func verifyDataIntegrationAgentCertificateSignature(cert *x509.Certificate, req dataIntegrationAgentAuthRequest) error {
	signature := strings.TrimPrefix(req.Signature, "rsa-sha256=")
	rawSignature, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return err
	}
	publicKey, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return fmt.Errorf("agent 证书不是 RSA 公钥")
	}
	digest := dataIntegrationAgentCanonicalDigest(req.AgentId, req.Timestamp, req.Nonce, req.Path)
	return rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, digest[:], rawSignature)
}

func signDataIntegrationAgentCertificateRequest(privateKey *rsa.PrivateKey, agentId, timestamp, nonce, path string) string {
	digest := dataIntegrationAgentCanonicalDigest(agentId, timestamp, nonce, path)
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return ""
	}
	return "rsa-sha256=" + base64.StdEncoding.EncodeToString(signature)
}

func dataIntegrationAgentCanonicalDigest(agentId, timestamp, nonce, path string) [sha256.Size]byte {
	canonical := strings.Join([]string{agentId, timestamp, nonce, path}, "\n")
	return sha256.Sum256([]byte(canonical))
}

func dataIntegrationAgentGrantFromRegistryEntry(entry dataIntegrationAgentRegistryEntry) dataIntegrationAgentAccessGrant {
	return dataIntegrationAgentAccessGrant{
		AgentId:       entry.AgentId,
		AllowDispatch: entry.AllowDispatch && !entry.Disabled,
		Capabilities:  normalizeDataIntegrationAgentStrings(entry.Capabilities),
	}
}

func dataIntegrationAgentRegistryEntryByAgent(path, agentId string) (dataIntegrationAgentRegistryEntry, error) {
	registry, err := loadDataIntegrationAgentRegistry(path)
	if err != nil {
		return dataIntegrationAgentRegistryEntry{}, err
	}
	entry, ok := registry.Find(agentId)
	if !ok {
		return dataIntegrationAgentRegistryEntry{}, fmt.Errorf("agent 不在白名单中或已停用")
	}
	return entry, nil
}

func loadDataIntegrationAgentRegistry(path string) (dataIntegrationAgentRegistry, error) {
	var registry dataIntegrationAgentRegistry
	if strings.TrimSpace(path) == "" {
		return registry, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return registry, nil
		}
		return registry, err
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		return registry, nil
	}
	if err := json.Unmarshal(content, &registry); err != nil {
		return registry, err
	}
	return registry, nil
}

func saveDataIntegrationAgentRegistry(path string, registry dataIntegrationAgentRegistry) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("agent registryPath 不能为空")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	content, err := json.MarshalIndent(registry, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o600)
}

func (r *dataIntegrationAgentRegistry) Upsert(entry dataIntegrationAgentRegistryEntry) {
	for index := range r.Agents {
		if r.Agents[index].AgentId == entry.AgentId {
			r.Agents[index] = entry
			return
		}
	}
	r.Agents = append(r.Agents, entry)
}

func (r dataIntegrationAgentRegistry) Find(agentId string) (dataIntegrationAgentRegistryEntry, bool) {
	for _, entry := range r.Agents {
		if entry.AgentId == agentId {
			return entry, true
		}
	}
	return dataIntegrationAgentRegistryEntry{}, false
}

func parseDataIntegrationAgentCertificatePEM(content string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(content))
	if block == nil {
		return nil, fmt.Errorf("agent 证书 PEM 无效")
	}
	return x509.ParseCertificate(block.Bytes)
}

func dataIntegrationAgentCertificateFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func dataIntegrationAgentIpAllowed(clientIp string, allowedCidrs []string) bool {
	allowedCidrs = normalizeDataIntegrationAgentStrings(allowedCidrs)
	if len(allowedCidrs) == 0 {
		return true
	}
	ip := net.ParseIP(strings.TrimSpace(clientIp))
	if ip == nil {
		return false
	}
	for _, item := range allowedCidrs {
		if strings.Contains(item, "/") {
			_, network, err := net.ParseCIDR(item)
			if err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if allowedIp := net.ParseIP(item); allowedIp != nil && allowedIp.Equal(ip) {
			return true
		}
	}
	return false
}

func authorizeDataIntegrationAgentHello(payload dataIntegrationAgentHelloPayload, grant dataIntegrationAgentAccessGrant) (dataIntegrationAgentHelloPayload, bool, error) {
	if payload.AgentId == "" {
		return dataIntegrationAgentHelloPayload{}, false, fmt.Errorf("agent hello 缺少 agentId")
	}
	if payload.AgentId != grant.AgentId {
		return dataIntegrationAgentHelloPayload{}, false, fmt.Errorf("agent hello 与认证身份不一致")
	}
	payload.Capabilities = intersectDataIntegrationAgentStrings(payload.Capabilities, grant.Capabilities)
	dispatchAllowed := grant.AllowDispatch && len(payload.Capabilities) > 0 && payload.Slots.Available > 0
	return payload, dispatchAllowed, nil
}

func intersectDataIntegrationAgentStrings(left, right []string) []string {
	allowed := make(map[string]struct{}, len(right))
	for _, item := range normalizeDataIntegrationAgentStrings(right) {
		allowed[item] = struct{}{}
	}
	result := make([]string, 0, len(left))
	seen := map[string]struct{}{}
	for _, item := range normalizeDataIntegrationAgentStrings(left) {
		if _, ok := allowed[item]; !ok {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	return result
}

func normalizeDataIntegrationAgentStrings(items []string) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}
	return result
}

func dataIntegrationAgentPeerCertificates(r *ghttp.Request) []*x509.Certificate {
	if r != nil && r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		return r.TLS.PeerCertificates
	}
	return nil
}

func (s *sDataIntegrationAgent) ServeWebSocket(r *ghttp.Request) {
	ctx := r.Context()
	accessConfig := loadDataIntegrationAgentAccessConfig(ctx)
	grant, err := verifyDataIntegrationAgentAuth(dataIntegrationAgentAuthRequest{
		AgentId:                strings.TrimSpace(r.GetHeader("X-Agent-Id")),
		Timestamp:              strings.TrimSpace(r.GetHeader("X-Agent-Timestamp")),
		Nonce:                  strings.TrimSpace(r.GetHeader("X-Agent-Nonce")),
		Path:                   r.URL.Path,
		Signature:              strings.TrimSpace(r.GetHeader("X-Agent-Signature")),
		CertificateFingerprint: strings.TrimSpace(r.GetHeader("X-Agent-Certificate-Fingerprint")),
		ClientIp:               r.GetClientIp(),
		PeerCertificates:       dataIntegrationAgentPeerCertificates(r),
	}, accessConfig, time.Now(), s.consumeAuthNonce)
	if err != nil {
		g.Log().Warningf(ctx, "agent websocket 认证失败: %v", err)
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
	s.serveConn(ctx, ws, grant)
}

func (s *sDataIntegrationAgent) serveConn(ctx context.Context, ws *ghttp.WebSocket, grant dataIntegrationAgentAccessGrant) {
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
		response, err := s.handleEnvelope(ctx, envelope, grant)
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
				if _, dispatchAllowed, err := authorizeDataIntegrationAgentHello(payload, grant); err == nil && dispatchAllowed {
					s.registerConn(payload.AgentId, ws)
					s.PushActiveTasks(ctx)
				}
			}
		}
	}
}

func (s *sDataIntegrationAgent) handleEnvelope(ctx context.Context, envelope dataIntegrationAgentEnvelope, grant dataIntegrationAgentAccessGrant) (dataIntegrationAgentEnvelope, error) {
	switch envelope.Type {
	case dataIntegrationAgentMessageHello:
		var payload dataIntegrationAgentHelloPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		accepted, dispatchAllowed, err := authorizeDataIntegrationAgentHello(payload, grant)
		if err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordAuthorizedAgentHello(accepted, dispatchAllowed)
		if err := persistComputeAgentHello(ctx, accepted, dispatchAllowed); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		return dataIntegrationAgentEnvelope{
			Type:      dataIntegrationAgentMessageHelloAck,
			RequestId: envelope.RequestId,
			SentAt:    time.Now(),
			Payload: mustDataIntegrationAgentPayload(map[string]any{
				"accepted":        true,
				"dispatchAllowed": dispatchAllowed,
				"capabilities":    accepted.Capabilities,
				"protocolVersion": dataIntegrationAgentProtocolVersion,
			}),
		}, nil
	case dataIntegrationAgentMessageHeartbeat:
		var payload dataIntegrationAgentHeartbeatPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordHeartbeat(payload)
		if err := persistComputeAgentHeartbeat(ctx, payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		return dataIntegrationAgentEnvelope{Type: dataIntegrationAgentMessageHeartbeatAck, RequestId: envelope.RequestId, SentAt: time.Now()}, nil
	case dataIntegrationAgentMessageFieldsReport:
		var payload DataIntegrationAgentFieldReport
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
		s.runtime.RecordFieldReport(payload)
		if err := persistComputeAgentFieldProfiles(ctx, s.runtime.FieldProfiles(payload.TenantId, payload.TaskId)); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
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
		if err := persistComputeAgentMetricsReport(ctx, payload); err != nil {
			return dataIntegrationAgentEnvelope{}, err
		}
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
