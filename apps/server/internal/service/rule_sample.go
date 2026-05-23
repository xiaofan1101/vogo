package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	v1 "vogo/api/admin/strategy"
	"vogo/internal/consts"
)

const (
	ruleIngestSampleDefaultLimit   = 50
	ruleIngestSampleDefaultTimeout = 10 * time.Second
)

func (s *sRule) CleanTaskSample(ctx context.Context, req *v1.DataIntegrationCleanTaskSampleReq) (*v1.DataIntegrationCleanTaskSampleRes, error) {
	if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_source", "ds", req.SourceId); err != nil {
		return nil, err
	}
	source, err := s.loadDataIntegrationSourceMeta(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	if err := validateDataIntegrationCleanTaskConfig(source.EndpointType, req.Config); err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), err.Error())
	}
	sourceConfig, err := s.loadRuleEndpointConfig(ctx, "sys_data_integration_source", req.SourceId, tenantIdFromContext(ctx))
	if err != nil {
		return nil, normalizeRuleEndpointConfigLoadError(err, "数据输入")
	}
	decryptedSourceConfig, err := decryptRuleEndpointConfig(sourceConfig, ruleConfigAesKey(ctx))
	if err != nil {
		return nil, err
	}
	config := mergeRuleConnectorConfig(decryptedSourceConfig, req.Config)
	limit := req.Limit
	if limit <= 0 {
		limit = ruleIngestSampleDefaultLimit
	}
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = ruleIngestSampleDefaultTimeout
	}
	cleanConfig := req.CleanConfig
	if cleanConfig == nil {
		cleanConfig = map[string]any{}
	}
	payloads, err := s.sampleRuleIngestPayloads(ctx, source.EndpointType, config, cleanConfig, limit, timeout)
	if err != nil {
		return nil, err
	}
	profiles := profileRuleIngestSampleFields(payloads, rulePayloadParseDepth(cleanConfig))
	if req.Id > 0 {
		DataIntegrationAgent().runtime.RecordFieldReport(ruleFieldProfilesToReport(tenantIdFromContext(ctx), req.Id, "server-sample", profiles))
	}
	items := ruleFieldProfilesToItems(profiles)
	return &v1.DataIntegrationCleanTaskSampleRes{Items: items, Total: len(items)}, nil
}

func (s *sRule) sampleRuleIngestPayloads(ctx context.Context, sourceType string, config map[string]any, cleanConfig map[string]any, limit int, timeout time.Duration) ([]map[string]any, error) {
	switch sourceType {
	case "kafka":
		return s.sampleKafkaPayloads(ctx, config, cleanConfig, limit, timeout)
	case "s3":
		return s.sampleS3Payloads(ctx, config, cleanConfig, limit)
	case "log":
		return s.sampleLogPayloads(ctx, config, cleanConfig, limit)
	case "manual", "http":
		return nil, fmt.Errorf("%s 数据输入暂不支持主动采样", strings.ToUpper(sourceType))
	default:
		return nil, fmt.Errorf("数据输入类型无效")
	}
}

func (s *sRule) sampleKafkaPayloads(ctx context.Context, config map[string]any, cleanConfig map[string]any, limit int, timeout time.Duration) ([]map[string]any, error) {
	brokers := ruleConfigStringSlice(config, "brokers")
	topic := ruleConfigString(config, "topic")
	if len(brokers) == 0 || topic == "" {
		return nil, fmt.Errorf("Kafka 采样需要配置 brokers 和 topic")
	}
	kafkaConfig, err := buildRuleKafkaConfig(config)
	if err != nil {
		return nil, err
	}
	kafkaConfig.Consumer.Return.Errors = true
	consumer, err := sarama.NewConsumer(brokers, kafkaConfig)
	if err != nil {
		return nil, err
	}
	defer consumer.Close()
	partitions, err := consumer.Partitions(topic)
	if err != nil {
		return nil, err
	}
	sort.Slice(partitions, func(i, j int) bool { return partitions[i] < partitions[j] })
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	payloads := make([]map[string]any, 0, limit)
	for _, partition := range partitions {
		if len(payloads) >= limit {
			break
		}
		offset := ruleKafkaSampleStartOffset(config, partition)
		partitionConsumer, err := consumer.ConsumePartition(topic, partition, offset)
		if err != nil {
			return nil, err
		}
		for len(payloads) < limit {
			select {
			case <-ctx.Done():
				partitionConsumer.Close()
				return payloads, ctx.Err()
			case <-deadline.C:
				partitionConsumer.Close()
				return payloads, nil
			case err := <-partitionConsumer.Errors():
				partitionConsumer.Close()
				return payloads, err
			case msg := <-partitionConsumer.Messages():
				if msg == nil {
					partitionConsumer.Close()
					goto nextPartition
				}
				parsed, err := parseRuleDataPayloadsWithConfig(msg.Value, config, cleanConfig)
				if err != nil {
					partitionConsumer.Close()
					return nil, err
				}
				payloads = appendRuleSamplePayloads(payloads, parsed, limit)
			}
		}
		partitionConsumer.Close()
	nextPartition:
	}
	return payloads, nil
}

func (s *sRule) sampleS3Payloads(ctx context.Context, config map[string]any, cleanConfig map[string]any, limit int) ([]map[string]any, error) {
	endpoint := strings.TrimRight(ruleConfigString(config, "endpoint"), "/")
	bucket := ruleConfigString(config, "bucket")
	region := ruleConfigString(config, "region")
	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" || bucket == "" {
		return nil, fmt.Errorf("S3 采样需要配置 endpoint、bucket")
	}
	credentials, hasCredentials, err := resolveRuleS3Credentials(ctx, config)
	if err != nil {
		return nil, err
	}
	keys, err := listRuleS3ObjectKeys(ctx, endpoint, bucket, region, credentials, hasCredentials, config)
	if err != nil {
		return nil, err
	}
	payloads := make([]map[string]any, 0, limit)
	for _, key := range keys {
		if len(payloads) >= limit {
			break
		}
		raw, err := getRuleS3Object(ctx, endpoint, bucket, key, region, credentials, hasCredentials)
		if err != nil {
			return nil, err
		}
		parsed, err := parseRuleDataPayloadsWithConfig(raw, config, cleanConfig)
		if err != nil {
			return nil, err
		}
		payloads = appendRuleSamplePayloads(payloads, parsed, limit)
	}
	return payloads, nil
}

func (s *sRule) sampleLogPayloads(ctx context.Context, config map[string]any, cleanConfig map[string]any, limit int) ([]map[string]any, error) {
	path := ruleConfigString(config, "path")
	if path == "" {
		path = ruleConfigString(config, "file")
	}
	if path == "" {
		return nil, fmt.Errorf("日志采样需要配置 path")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if offset := toInt64(config["sampleOffset"]); offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return nil, err
		}
	}
	maxBytes := toInt64(config["sampleMaxBytes"])
	if maxBytes <= 0 {
		maxBytes = ruleSourceDefaultBytes
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	parsed, err := parseRuleDataPayloadsWithConfig(raw, config, cleanConfig)
	if err != nil {
		return nil, err
	}
	return appendRuleSamplePayloads(nil, parsed, limit), nil
}

func appendRuleSamplePayloads(target []map[string]any, items []map[string]any, limit int) []map[string]any {
	for _, item := range items {
		if len(target) >= limit {
			break
		}
		target = append(target, item)
	}
	return target
}

func ruleKafkaSampleStartOffset(config map[string]any, partition int32) int64 {
	mode := strings.ToLower(strings.TrimSpace(ruleConfigString(config, "sampleMode")))
	if mode == "" {
		mode = "earliest"
	}
	switch mode {
	case "latest":
		return sarama.OffsetNewest
	case "specific", "offset":
		return ruleKafkaPartitionStartOffset(config, partition)
	default:
		return sarama.OffsetOldest
	}
}

func profileRuleIngestSampleFields(payloads []map[string]any, maxDepth int) []DataIntegrationAgentFieldProfile {
	profiles := map[string]*DataIntegrationAgentFieldProfile{}
	for _, payload := range payloads {
		collectRuleIngestSampleFields("", payload, 0, maxDepth, profiles)
	}
	result := make([]DataIntegrationAgentFieldProfile, 0, len(profiles))
	for _, profile := range profiles {
		profile.FieldType = dataIntegrationAgentMergedFieldType(profile.TypeStats)
		result = append(result, *profile)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].FieldPath < result[j].FieldPath
	})
	return result
}

func collectRuleIngestSampleFields(prefix string, value any, depth int, maxDepth int, profiles map[string]*DataIntegrationAgentFieldProfile) {
	if prefix != "" && maxDepth > 0 && depth >= maxDepth {
		appendRuleIngestSampleField(prefix, value, profiles)
		return
	}
	if object, ok := value.(map[string]any); ok {
		keys := make([]string, 0, len(object))
		for key := range object {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			collectRuleIngestSampleFields(path, object[key], depth+1, maxDepth, profiles)
		}
		return
	}
	appendRuleIngestSampleField(prefix, value, profiles)
}

func appendRuleIngestSampleField(path string, value any, profiles map[string]*DataIntegrationAgentFieldProfile) {
	if strings.TrimSpace(path) == "" {
		return
	}
	fieldType := ruleSampleFieldType(value)
	profile := profiles[path]
	if profile == nil {
		profile = &DataIntegrationAgentFieldProfile{
			FieldPath: path,
			FieldType: fieldType,
			TypeStats: map[string]int64{},
		}
		profiles[path] = profile
	}
	profile.TypeStats[fieldType]++
	profile.Count++
	if value == nil {
		profile.NullCount++
	}
	profile.SampleValues = appendLimitedSample(profile.SampleValues, maskDataIntegrationAgentSample(path, fmt.Sprint(value)), 5)
}

func ruleSampleFieldType(value any) string {
	switch value.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float32, float64, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "string"
	}
}

func ruleFieldProfilesToReport(tenantId string, taskId int64, agentId string, profiles []DataIntegrationAgentFieldProfile) DataIntegrationAgentFieldReport {
	fields := make([]DataIntegrationAgentFieldSample, 0, len(profiles))
	for _, profile := range profiles {
		sample := ""
		if len(profile.SampleValues) > 0 {
			sample = profile.SampleValues[0]
		}
		fields = append(fields, DataIntegrationAgentFieldSample{
			Path:      profile.FieldPath,
			Type:      profile.FieldType,
			Sample:    sample,
			Hash:      DataIntegrationAgentFieldHash(profile.FieldPath, profile.FieldType),
			Count:     profile.Count,
			NullCount: profile.NullCount,
		})
	}
	return DataIntegrationAgentFieldReport{TenantId: tenantId, TaskId: taskId, AgentId: agentId, Fields: fields}
}

func ruleFieldProfilesToItems(profiles []DataIntegrationAgentFieldProfile) []v1.DataIntegrationAgentFieldItem {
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
		})
	}
	return items
}
