package service

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/segmentio/kafka-go"

	"vogo/utility"
)

const (
	ruleQueueMaxRetries     = 3
	ruleSourceDefaultBatch  = 100
	ruleSourceDefaultBytes  = 1024 * 1024 * 5
	ruleSourceDefaultWindow = 5 * time.Second
)

type ruleDataSourceRow struct {
	Id         int64  `json:"id"`
	TenantId   string `json:"tenant_id"`
	TaskId     int64  `json:"task_id"`
	TaskCode   string `json:"task_code"`
	Code       string `json:"code"`
	SourceType string `json:"source_type"`
	EventType  string `json:"event_type"`
	Config     string `json:"config"`
	TaskConfig string `json:"task_config"`
}

func (s *sRule) ProcessDataSources(ctx context.Context) error {
	scopes, err := Tenant().listTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context) error {
			return s.processDataSourcesForTenant(ctx, scope.Id)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) processDataSourcesForTenant(ctx context.Context, tenantId string) error {
	var sources []ruleDataSourceRow
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT s.id, t.tenant_id, t.id AS task_id, t.code AS task_code,
		       s.code, s.source_type, t.event_type, s.config::text AS config, t.config::text AS task_config
		  FROM sys_rule_ingest_task t
		  INNER JOIN sys_rule_data_source s ON s.id=t.source_id AND s.tenant_id=t.tenant_id AND s.status=1 AND s.deleted_at IS NULL
		 WHERE t.tenant_id=$1 AND t.status=1 AND t.deleted_at IS NULL
		   AND s.source_type IN ('s3','log','manual')
		 ORDER BY t.id ASC`, tenantId).Scan(&sources); err != nil {
		return err
	}
	for _, source := range sources {
		if err := s.processDataSource(ctx, source); err != nil {
			g.Log().Errorf(ctx, "规则数据源 [%s] 拉取失败: %v", source.Code, err)
		}
	}
	return nil
}

func (s *sRule) processDataSource(ctx context.Context, source ruleDataSourceRow) error {
	sourceConfig, err := decryptRuleEndpointConfig(parseRuleConfig(source.Config), ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	taskConfig, err := decryptRuleEndpointConfig(parseRuleConfig(source.TaskConfig), ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	config := mergeRuleConnectorConfig(sourceConfig, taskConfig)
	switch source.SourceType {
	case "kafka":
		return s.processKafkaDataSource(ctx, source, config)
	case "s3":
		return s.processS3DataSource(ctx, source, config)
	case "log":
		return s.processLogDataSource(ctx, source, config)
	case "manual":
		return nil
	default:
		return fmt.Errorf("不支持的数据源类型: %s", source.SourceType)
	}
}

func mergeRuleConnectorConfig(base map[string]any, override map[string]any) map[string]any {
	result := map[string]any{}
	for key, value := range base {
		result[key] = value
	}
	for key, value := range override {
		result[key] = value
	}
	return result
}

func (s *sRule) processKafkaDataSource(ctx context.Context, source ruleDataSourceRow, config map[string]any) error {
	brokers := ruleConfigStringSlice(config, "brokers")
	topic := ruleConfigString(config, "topic")
	if len(brokers) == 0 || topic == "" {
		return fmt.Errorf("Kafka 数据源需要配置 brokers 和 topic")
	}
	groupId := ruleConfigString(config, "groupId")
	if groupId == "" {
		groupId = "vogo-rule-" + source.TenantId + "-" + source.Code
	}
	timeout := ruleConfigDuration(config, "pollTimeoutSeconds", ruleSourceDefaultWindow)
	maxMessages := int(toInt64(config["maxMessages"]))
	if maxMessages <= 0 {
		maxMessages = ruleSourceDefaultBatch
	}
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  brokers,
		GroupID:  groupId,
		Topic:    topic,
		MinBytes: 1,
		MaxBytes: ruleSourceDefaultBytes,
	})
	defer reader.Close()

	pollCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for i := 0; i < maxMessages; i++ {
		msg, err := reader.ReadMessage(pollCtx)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}
		payloads, err := parseRuleDataPayloads(msg.Value)
		if err != nil {
			return err
		}
		if err := s.publishDataSourcePayloads(ctx, source, payloads); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) processLogDataSource(ctx context.Context, source ruleDataSourceRow, config map[string]any) error {
	path := ruleConfigString(config, "path")
	if path == "" {
		path = ruleConfigString(config, "file")
	}
	if path == "" {
		return fmt.Errorf("日志数据源需要配置 path")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	offset := toInt64(ruleConfigCheckpoint(config)["offset"])
	if offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return err
		}
	}
	maxBytes := toInt64(config["maxBytes"])
	if maxBytes <= 0 {
		maxBytes = ruleSourceDefaultBytes
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	payloads, err := parseRuleDataPayloads(raw)
	if err != nil {
		return err
	}
	if err := s.publishDataSourcePayloads(ctx, source, payloads); err != nil {
		return err
	}
	newOffset, _ := file.Seek(0, io.SeekCurrent)
	checkpoint := ruleConfigCheckpoint(config)
	checkpoint["offset"] = newOffset
	config["_checkpoint"] = checkpoint
	return s.updateRuleDataSourceConfig(ctx, source, config)
}

func (s *sRule) processS3DataSource(ctx context.Context, source ruleDataSourceRow, config map[string]any) error {
	endpoint := strings.TrimRight(ruleConfigString(config, "endpoint"), "/")
	bucket := ruleConfigString(config, "bucket")
	region := ruleConfigString(config, "region")
	accessKey := ruleConfigString(config, "accessKey")
	secretKey := ruleConfigString(config, "secretKey")
	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return fmt.Errorf("S3 数据源需要配置 endpoint、bucket、accessKey、secretKey")
	}
	keys, err := listRuleS3ObjectKeys(ctx, endpoint, bucket, region, accessKey, secretKey, config)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	for _, key := range keys {
		raw, err := getRuleS3Object(ctx, endpoint, bucket, key, region, accessKey, secretKey)
		if err != nil {
			return err
		}
		payloads, err := parseRuleDataPayloads(raw)
		if err != nil {
			return err
		}
		if err := s.publishDataSourcePayloads(ctx, source, payloads); err != nil {
			return err
		}
	}
	checkpoint := ruleConfigCheckpoint(config)
	checkpoint["lastKey"] = keys[len(keys)-1]
	config["_checkpoint"] = checkpoint
	return s.updateRuleDataSourceConfig(ctx, source, config)
}

type ruleS3ListResult struct {
	Contents []struct {
		Key string `xml:"Key"`
	} `xml:"Contents"`
}

func listRuleS3ObjectKeys(ctx context.Context, endpoint, bucket, region, accessKey, secretKey string, config map[string]any) ([]string, error) {
	prefix := ruleConfigString(config, "prefix")
	checkpoint := ruleConfigCheckpoint(config)
	startAfter := strings.TrimSpace(fmt.Sprint(checkpoint["lastKey"]))
	maxKeys := toInt64(config["maxObjects"])
	if maxKeys <= 0 {
		maxKeys = ruleSourceDefaultBatch
	}
	target, err := url.Parse(fmt.Sprintf("%s/%s", endpoint, bucket))
	if err != nil {
		return nil, err
	}
	query := target.Query()
	query.Set("list-type", "2")
	query.Set("max-keys", fmt.Sprintf("%d", maxKeys))
	if prefix != "" {
		query.Set("prefix", prefix)
	}
	if startAfter != "" {
		query.Set("start-after", startAfter)
	}
	target.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	signS3Request(req, nil, region, accessKey, secretKey, time.Now().UTC())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("S3 列表读取失败: %s %s", resp.Status, string(raw))
	}
	var result ruleS3ListResult
	if err := xml.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(result.Contents))
	for _, item := range result.Contents {
		if strings.TrimSpace(item.Key) != "" {
			keys = append(keys, item.Key)
		}
	}
	return keys, nil
}

func getRuleS3Object(ctx context.Context, endpoint, bucket, key, region, accessKey, secretKey string) ([]byte, error) {
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	signS3Request(req, nil, region, accessKey, secretKey, time.Now().UTC())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("S3 对象读取失败: %s %s", resp.Status, string(raw))
	}
	return io.ReadAll(io.LimitReader(resp.Body, ruleSourceDefaultBytes))
}

func (s *sRule) publishDataSourcePayloads(ctx context.Context, source ruleDataSourceRow, payloads []map[string]any) error {
	for _, payload := range payloads {
		enriched := copyRulePayload(payload)
		enriched["tenantId"] = source.TenantId
		enriched["sourceCode"] = source.Code
		enriched["sourceType"] = source.SourceType
		enriched["eventType"] = source.EventType
		if source.TaskId > 0 {
			enriched["ingestTaskId"] = source.TaskId
			enriched["ingestTaskCode"] = source.TaskCode
		}
		eventId := utility.GenID()
		enriched["eventId"] = eventId
		if err := s.PublishEvent(ctx, RuleEvent{TenantId: source.TenantId, EventType: source.EventType, Payload: enriched}); err != nil {
			return err
		}
		if err := s.recordRuleIngestLog(ctx, eventId, source, enriched, "queued", "", "", nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) recordRuleIngestLog(ctx context.Context, id int64, source ruleDataSourceRow, payload map[string]any, status, decision, errorText string, ruleIds []int64) error {
	if ruleIds == nil {
		ruleIds = []int64{}
	}
	payloadJSON := encodeRuleConfig(payload)
	ruleIdsBytes, _ := json.Marshal(ruleIds)
	_, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_rule_ingest_log
		    (id, tenant_id, source_id, source_code, event_type, payload, decision, matched_rule_ids, status, error, created_at)
		VALUES ($1,$2,$3,$4,$5,CAST($6 AS jsonb),$7,CAST($8 AS jsonb),$9,$10,NOW())`,
		id, source.TenantId, source.Id, source.Code, source.EventType, payloadJSON, decision, string(ruleIdsBytes), status, errorText,
	)
	return err
}

func (s *sRule) updateRuleDataSourceConfig(ctx context.Context, source ruleDataSourceRow, config map[string]any) error {
	if source.TaskId > 0 {
		taskConfig, err := decryptRuleEndpointConfig(parseRuleConfig(source.TaskConfig), ruleConfigAesKey(ctx))
		if err != nil {
			return err
		}
		taskConfig["_checkpoint"] = ruleConfigCheckpoint(config)
		return s.updateRuleIngestTaskConfig(ctx, source, taskConfig)
	}
	encrypted, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_rule_data_source SET config=CAST($1 AS jsonb), updated_at=NOW() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NULL`,
		encodeRuleConfig(encrypted), source.Id, source.TenantId,
	)
	return err
}

func (s *sRule) updateRuleIngestTaskConfig(ctx context.Context, source ruleDataSourceRow, config map[string]any) error {
	encrypted, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_rule_ingest_task SET config=CAST($1 AS jsonb), updated_at=NOW() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NULL`,
		encodeRuleConfig(encrypted), source.TaskId, source.TenantId,
	)
	return err
}

func ruleConfigCheckpoint(config map[string]any) map[string]any {
	if config == nil {
		return map[string]any{}
	}
	if checkpoint, ok := config["_checkpoint"].(map[string]any); ok {
		return checkpoint
	}
	return map[string]any{}
}

func nextRuleQueueStatus(errorText string, retryCount int, maxRetries int) (string, int) {
	nextRetry := retryCount + 1
	if strings.TrimSpace(errorText) == "" {
		return "success", nextRetry
	}
	if maxRetries <= 0 {
		maxRetries = ruleQueueMaxRetries
	}
	if nextRetry >= maxRetries {
		return "failed", nextRetry
	}
	return "pending", nextRetry
}

func ruleConfigDuration(config map[string]any, key string, fallback time.Duration) time.Duration {
	seconds := toInt64(config[key])
	if seconds <= 0 {
		return fallback
	}
	return time.Duration(seconds) * time.Second
}

func ruleConfigStringSlice(config map[string]any, key string) []string {
	value := config[key]
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			text := strings.TrimSpace(fmt.Sprint(item))
			if text != "" {
				result = append(result, text)
			}
		}
		return result
	case string:
		parts := strings.Split(typed, ",")
		result := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part != "" {
				result = append(result, part)
			}
		}
		return result
	default:
		return nil
	}
}

func sendKafkaOutput(ctx context.Context, config map[string]any, payload map[string]any) error {
	brokers := ruleConfigStringSlice(config, "brokers")
	topic := ruleConfigString(config, "topic")
	if len(brokers) == 0 || topic == "" {
		return fmt.Errorf("Kafka 输出源需要配置 brokers 和 topic")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	writer := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.LeastBytes{},
		WriteTimeout: ruleConfigDuration(config, "timeoutSeconds", 5*time.Second),
	}
	defer writer.Close()
	return writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(fmt.Sprint(payload["eventType"])),
		Value: raw,
		Time:  time.Now(),
	})
}

func sendLogOutput(ctx context.Context, config map[string]any, payload map[string]any) error {
	raw, _ := json.Marshal(payload)
	level := strings.ToLower(ruleConfigString(config, "level"))
	switch level {
	case "debug":
		g.Log().Debug(ctx, string(raw))
	case "error":
		g.Log().Error(ctx, string(raw))
	case "info":
		g.Log().Info(ctx, string(raw))
	default:
		g.Log().Warning(ctx, string(raw))
	}
	return nil
}
