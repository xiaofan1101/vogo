package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	xdgscram "github.com/xdg-go/scram"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

const (
	ruleQueueMaxRetries     = 3
	ruleSourceDefaultBatch  = 100
	ruleSourceDefaultBytes  = 1024 * 1024 * 5
	ruleSourceDefaultWindow = 5 * time.Second
	ruleS3CredentialTimeout = 2 * time.Second
)

type dataIntegrationSourceRow struct {
	Id               int64  `json:"id"`
	TenantId         string `json:"tenant_id"`
	TaskId           int64  `json:"task_id"`
	TaskCode         string `json:"task_code"`
	Code             string `json:"code"`
	SourceType       string `json:"source_type"`
	EventType        string `json:"event_type"`
	Config           string `json:"config"`
	TaskConfig       string `json:"task_config"`
	CleanEnabled     bool   `json:"clean_enabled"`
	CleanConfig      string `json:"clean_config"`
	CleanErrorPolicy string `json:"clean_error_policy"`
	DispatchConfig   string `json:"dispatch_config"`
}

type ruleS3Credentials struct {
	AccessKey    string
	SecretKey    string
	SessionToken string
}

type ruleS3MetadataCredentials struct {
	AccessKeyId     string `json:"AccessKeyId"`
	SecretAccessKey string `json:"SecretAccessKey"`
	Token           string `json:"Token"`
}

type ruleKafkaAccessTokenProvider struct {
	token string
}

type ruleSaramaSCRAMClient struct {
	conversation  *xdgscram.ClientConversation
	hashGenerator xdgscram.HashGeneratorFcn
}

func (p ruleKafkaAccessTokenProvider) Token() (*sarama.AccessToken, error) {
	if strings.TrimSpace(p.token) == "" {
		return nil, fmt.Errorf("Kafka oauthbearer 认证需要配置 token")
	}
	return &sarama.AccessToken{Token: p.token}, nil
}

func (c *ruleSaramaSCRAMClient) Begin(userName, password, authzID string) error {
	client, err := c.hashGenerator.NewClient(userName, password, authzID)
	if err != nil {
		return err
	}
	c.conversation = client.NewConversation()
	return nil
}

func (c *ruleSaramaSCRAMClient) Step(challenge string) (string, error) {
	if c.conversation == nil {
		return "", fmt.Errorf("SCRAM 会话未初始化")
	}
	return c.conversation.Step(challenge)
}

func (c *ruleSaramaSCRAMClient) Done() bool {
	return c.conversation != nil && c.conversation.Done()
}

type ruleKafkaConsumerGroupHandler struct {
	service *sRule
	source  dataIntegrationSourceRow
	config  map[string]any
}

func (h *ruleKafkaConsumerGroupHandler) Setup(session sarama.ConsumerGroupSession) error {
	return h.setupSpecificOffsets(session)
}

func (h *ruleKafkaConsumerGroupHandler) setupSpecificOffsets(session sarama.ConsumerGroupSession) error {
	if normalizeRuleKafkaStartMode(h.config) == "specific" {
		for topic, partitions := range session.Claims() {
			for _, partition := range partitions {
				session.ResetOffset(topic, partition, ruleKafkaPartitionStartOffset(h.config, partition), "")
			}
		}
	}
	return nil
}

func (h *ruleKafkaConsumerGroupHandler) Cleanup(sarama.ConsumerGroupSession) error {
	return nil
}

func (h *ruleKafkaConsumerGroupHandler) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for {
		select {
		case <-session.Context().Done():
			return nil
		case msg, ok := <-claim.Messages():
			if !ok {
				return nil
			}
			payloads, err := parseRuleDataPayloadsWithConfig(msg.Value, h.config, parseRuleConfig(h.source.CleanConfig))
			if err != nil {
				g.Log().Errorf(session.Context(), "Kafka 消息解析失败 [%s/%d/%d]: %v", msg.Topic, msg.Partition, msg.Offset, err)
				return err
			}
			err = Tenant().WithTenantContext(session.Context(), h.source.TenantId, func(ctx context.Context) error {
				return h.service.publishDataIntegrationPayloads(ctx, h.source, payloads)
			})
			if err != nil {
				return err
			}
			session.MarkMessage(msg, "")
		}
	}
}

func (s *sRule) ProcessDataIntegrationSources(ctx context.Context) error {
	scopes, err := Tenant().listTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context) error {
			return s.processDataIntegrationSourcesForTenant(ctx, scope.Id)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) processDataIntegrationSourcesForTenant(ctx context.Context, tenantId string) error {
	var sources []dataIntegrationSourceRow
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT s.id, t.tenant_id, t.id AS task_id, t.code AS task_code,
		       s.code, s.source_type, t.event_type, s.config::text AS config, t.config::text AS task_config,
		       t.clean_enabled, t.clean_config::text AS clean_config, t.clean_error_policy, t.dispatch_config::text AS dispatch_config
		  FROM sys_data_integration_clean_task t
		  INNER JOIN sys_data_integration_source s ON s.id=t.source_id AND s.tenant_id=t.tenant_id AND s.status=1 AND s.deleted_at IS NULL
		 WHERE t.tenant_id=$1 AND t.status=1 AND t.deleted_at IS NULL
		   AND s.source_type IN ('s3','log','manual')
		 ORDER BY t.id ASC`, tenantId).Scan(&sources); err != nil {
		return err
	}
	for _, source := range sources {
		if err := s.processDataIntegrationSource(ctx, source); err != nil {
			g.Log().Errorf(ctx, "数据集成数据源 [%s] 拉取失败: %v", source.Code, err)
		}
	}
	return nil
}

func (s *sRule) processDataIntegrationSource(ctx context.Context, source dataIntegrationSourceRow) error {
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
		return s.processKafkaDataIntegrationSource(ctx, source, config)
	case "s3":
		return s.processS3DataIntegrationSource(ctx, source, config)
	case "log":
		return s.processLogDataIntegrationSource(ctx, source, config)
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

func (s *sRule) processKafkaDataIntegrationSource(ctx context.Context, source dataIntegrationSourceRow, config map[string]any) error {
	brokers := ruleConfigStringSlice(config, "brokers")
	topic := ruleConfigString(config, "topic")
	if len(brokers) == 0 || topic == "" {
		return fmt.Errorf("Kafka 数据源需要配置 brokers 和 topic")
	}
	kafkaConfig, err := buildRuleKafkaConfig(config)
	if err != nil {
		return err
	}
	groupId := ruleKafkaConsumerGroupId(source, config)
	consumerGroup, err := sarama.NewConsumerGroup(brokers, groupId, kafkaConfig)
	if err != nil {
		return err
	}
	defer consumerGroup.Close()

	handler := &ruleKafkaConsumerGroupHandler{service: s, source: source, config: config}
	for ctx.Err() == nil {
		if err := consumerGroup.Consume(ctx, []string{topic}, handler); err != nil {
			return err
		}
	}
	return nil
}

func buildRuleKafkaConfig(config map[string]any) (*sarama.Config, error) {
	kafkaConfig := sarama.NewConfig()
	kafkaConfig.Net.DialTimeout = ruleConfigDuration(config, "dialTimeoutSeconds", 10*time.Second)
	kafkaConfig.Net.ReadTimeout = ruleConfigDuration(config, "readTimeoutSeconds", 30*time.Second)
	kafkaConfig.Net.WriteTimeout = ruleConfigDuration(config, "writeTimeoutSeconds", 30*time.Second)
	kafkaConfig.Producer.Return.Successes = true
	kafkaConfig.Producer.Timeout = ruleConfigDuration(config, "timeoutSeconds", 5*time.Second)
	kafkaConfig.Consumer.Fetch.Min = ruleKafkaConfigInt32(config, "minBytes", 1)
	kafkaConfig.Consumer.Fetch.Default = ruleKafkaConfigInt32(config, "maxBytes", ruleSourceDefaultBytes)
	kafkaConfig.Consumer.Fetch.Max = ruleKafkaConfigInt32(config, "maxBytes", ruleSourceDefaultBytes)
	kafkaConfig.Consumer.MaxWaitTime = ruleConfigDuration(config, "maxWaitSeconds", ruleSourceDefaultWindow)
	kafkaConfig.Consumer.Offsets.Initial = ruleKafkaInitialOffset(config)

	tlsConfig, err := buildRuleKafkaTLSConfig(config)
	if err != nil {
		return nil, err
	}
	if tlsConfig != nil {
		kafkaConfig.Net.TLS.Enable = true
		kafkaConfig.Net.TLS.Config = tlsConfig
	}
	if err := applyRuleKafkaSASLConfig(kafkaConfig, config); err != nil {
		return nil, err
	}
	if err := kafkaConfig.Validate(); err != nil {
		return nil, err
	}
	return kafkaConfig, nil
}

func ruleKafkaConsumerGroupId(source dataIntegrationSourceRow, config map[string]any) string {
	if groupId := ruleConfigString(config, "groupId"); groupId != "" {
		return groupId
	}
	slug := strings.TrimSpace(source.TaskCode)
	if slug == "" && source.TaskId > 0 {
		slug = fmt.Sprint(source.TaskId)
	}
	if slug == "" {
		slug = strings.TrimSpace(source.Code)
	}
	if slug == "" {
		slug = "task"
	}
	return "vogo-rule-" + source.TenantId + "-" + slug
}

func buildRuleKafkaTLSConfig(config map[string]any) (*tls.Config, error) {
	securityProtocol := strings.ToLower(ruleConfigString(config, "securityProtocol"))
	caCert := ruleKafkaConfigString(config, "caCert", "caPem", "caCertificate")
	clientCert := ruleKafkaConfigString(config, "clientCert", "clientCertificate")
	clientKey := ruleKafkaConfigString(config, "clientKey", "clientKeyPem")
	enabled := ruleConfigBool(config, "tls") ||
		strings.Contains(securityProtocol, "ssl") ||
		caCert != "" ||
		clientCert != "" ||
		clientKey != ""
	if !enabled {
		return nil, nil
	}
	tlsConfig := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: ruleConfigBool(config, "insecureSkipVerify"),
	}
	if caCert != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(caCert)) {
			return nil, fmt.Errorf("Kafka TLS CA 证书格式无效")
		}
		tlsConfig.RootCAs = pool
	}
	if clientCert != "" || clientKey != "" {
		if clientCert == "" || clientKey == "" {
			return nil, fmt.Errorf("Kafka mTLS 需要同时配置客户端证书和私钥")
		}
		cert, err := tls.X509KeyPair([]byte(clientCert), []byte(clientKey))
		if err != nil {
			return nil, fmt.Errorf("Kafka mTLS 客户端证书或私钥无效: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}
	return tlsConfig, nil
}

func applyRuleKafkaSASLConfig(kafkaConfig *sarama.Config, config map[string]any) error {
	mode := ruleKafkaAuthMode(config)
	if mode == "" || mode == "none" {
		return nil
	}
	kafkaConfig.Net.SASL.Enable = true
	if mode == "oauthbearer" {
		token := ruleKafkaConfigString(config, "token", "oauthToken", "bearerToken")
		if token == "" {
			return fmt.Errorf("Kafka oauthbearer 认证需要配置 token")
		}
		kafkaConfig.Net.SASL.Mechanism = sarama.SASLTypeOAuth
		kafkaConfig.Net.SASL.TokenProvider = ruleKafkaAccessTokenProvider{token: token}
		return nil
	}
	username := ruleKafkaConfigString(config, "username", "saslUsername")
	password := ruleKafkaConfigString(config, "password", "saslPassword")
	if username == "" || password == "" {
		return fmt.Errorf("Kafka %s 认证需要配置 username、password", mode)
	}
	kafkaConfig.Net.SASL.User = username
	kafkaConfig.Net.SASL.Password = password
	switch mode {
	case "plain":
		kafkaConfig.Net.SASL.Mechanism = sarama.SASLTypePlaintext
	case "scram-sha-256":
		kafkaConfig.Net.SASL.Mechanism = sarama.SASLTypeSCRAMSHA256
		kafkaConfig.Net.SASL.SCRAMClientGeneratorFunc = ruleKafkaSCRAMClientGenerator(xdgscram.SHA256)
	case "scram-sha-512":
		kafkaConfig.Net.SASL.Mechanism = sarama.SASLTypeSCRAMSHA512
		kafkaConfig.Net.SASL.SCRAMClientGeneratorFunc = ruleKafkaSCRAMClientGenerator(xdgscram.SHA512)
	default:
		return fmt.Errorf("Kafka 认证模式无效: %s", mode)
	}
	return nil
}

func ruleKafkaSCRAMClientGenerator(hashGenerator xdgscram.HashGeneratorFcn) func() sarama.SCRAMClient {
	return func() sarama.SCRAMClient {
		return &ruleSaramaSCRAMClient{hashGenerator: hashGenerator}
	}
}

func ruleKafkaAuthMode(config map[string]any) string {
	mode := strings.ToLower(strings.TrimSpace(ruleKafkaConfigString(config, "authMode", "mechanism")))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(ruleKafkaConfigString(config, "saslMechanism")))
	}
	mode = strings.ReplaceAll(mode, "_", "-")
	switch mode {
	case "", "none", "no-auth", "anonymous":
		return "none"
	case "sasl/plain", "sasl-plain", "plain":
		return "plain"
	case "scram-sha256", "scram-sha-256", "sasl/scram-sha-256":
		return "scram-sha-256"
	case "scram-sha512", "scram-sha-512", "sasl/scram-sha-512":
		return "scram-sha-512"
	case "oauth", "oauth-bearer", "oauthbearer", "sasl/oauthbearer":
		return "oauthbearer"
	default:
		return mode
	}
}

func ruleKafkaConfigString(config map[string]any, keys ...string) string {
	for _, key := range keys {
		if value := ruleConfigString(config, key); value != "" {
			return value
		}
	}
	nested, _ := config["sasl"].(map[string]any)
	for _, key := range keys {
		if value := ruleConfigString(nested, key); value != "" {
			return value
		}
	}
	return ""
}

func ruleKafkaConfigInt32(config map[string]any, key string, fallback int32) int32 {
	value := toInt64(config[key])
	if value <= 0 {
		return fallback
	}
	if value > int64(1<<31-1) {
		return 1<<31 - 1
	}
	return int32(value)
}

func ruleKafkaInitialOffset(config map[string]any) int64 {
	switch normalizeRuleKafkaStartMode(config) {
	case "earliest":
		return sarama.OffsetOldest
	case "specific":
		return ruleKafkaStartOffset(config)
	default:
		return sarama.OffsetNewest
	}
}

func normalizeRuleKafkaStartMode(config map[string]any) string {
	mode := strings.ToLower(strings.TrimSpace(ruleConfigString(config, "startMode")))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(ruleConfigString(config, "initialOffset")))
	}
	switch mode {
	case "earliest", "oldest", "beginning":
		return "earliest"
	case "specific", "offset":
		return "specific"
	default:
		return "latest"
	}
}

func ruleKafkaStartOffset(config map[string]any) int64 {
	offset := toInt64(config["startOffset"])
	if offset < 0 {
		return 0
	}
	return offset
}

func ruleKafkaPartitionStartOffset(config map[string]any, partition int32) int64 {
	if offsets, ok := config["startOffsets"].(map[string]any); ok {
		if value, exists := offsets[fmt.Sprint(partition)]; exists {
			offset := toInt64(value)
			if offset >= 0 {
				return offset
			}
		}
	}
	return ruleKafkaStartOffset(config)
}

func (s *sRule) processLogDataIntegrationSource(ctx context.Context, source dataIntegrationSourceRow, config map[string]any) error {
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
	payloads, err := parseRuleDataPayloadsWithConfig(raw, config, parseRuleConfig(source.CleanConfig))
	if err != nil {
		return err
	}
	if err := s.publishDataIntegrationPayloads(ctx, source, payloads); err != nil {
		return err
	}
	newOffset, _ := file.Seek(0, io.SeekCurrent)
	checkpoint := ruleConfigCheckpoint(config)
	checkpoint["offset"] = newOffset
	config["_checkpoint"] = checkpoint
	return s.updateDataIntegrationSourceConfig(ctx, source, config)
}

func (s *sRule) processS3DataIntegrationSource(ctx context.Context, source dataIntegrationSourceRow, config map[string]any) error {
	endpoint := strings.TrimRight(ruleConfigString(config, "endpoint"), "/")
	bucket := ruleConfigString(config, "bucket")
	region := ruleConfigString(config, "region")
	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" || bucket == "" {
		return fmt.Errorf("S3 数据源需要配置 endpoint、bucket")
	}
	credentials, hasCredentials, err := resolveRuleS3Credentials(ctx, config)
	if err != nil {
		return err
	}
	keys, err := listRuleS3ObjectKeys(ctx, endpoint, bucket, region, credentials, hasCredentials, config)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	for _, key := range keys {
		raw, err := getRuleS3Object(ctx, endpoint, bucket, key, region, credentials, hasCredentials)
		if err != nil {
			return err
		}
		payloads, err := parseRuleDataPayloadsWithConfig(raw, config, parseRuleConfig(source.CleanConfig))
		if err != nil {
			return err
		}
		if err := s.publishDataIntegrationPayloads(ctx, source, payloads); err != nil {
			return err
		}
	}
	checkpoint := ruleConfigCheckpoint(config)
	checkpoint["lastKey"] = keys[len(keys)-1]
	config["_checkpoint"] = checkpoint
	return s.updateDataIntegrationSourceConfig(ctx, source, config)
}

func ruleS3ConfigHasStaticCredentials(config map[string]any) bool {
	_, ok := ruleS3CredentialsFromConfig(config)
	return ok
}

func ruleS3CredentialsFromConfig(config map[string]any) (ruleS3Credentials, bool) {
	credentials := ruleS3Credentials{
		AccessKey:    strings.TrimSpace(ruleConfigString(config, "accessKey")),
		SecretKey:    strings.TrimSpace(ruleConfigString(config, "secretKey")),
		SessionToken: strings.TrimSpace(ruleConfigString(config, "sessionToken")),
	}
	return credentials, credentials.AccessKey != "" && credentials.SecretKey != ""
}

func resolveRuleS3Credentials(ctx context.Context, config map[string]any) (ruleS3Credentials, bool, error) {
	mode := strings.ToLower(strings.TrimSpace(ruleConfigString(config, "credentialMode")))
	if mode == "" {
		if ruleS3ConfigHasStaticCredentials(config) {
			mode = "static"
		} else {
			mode = "role"
		}
	}
	switch mode {
	case "static", "access-key", "aksk":
		credentials, ok := ruleS3CredentialsFromConfig(config)
		if !ok {
			return ruleS3Credentials{}, false, fmt.Errorf("S3 静态凭证需要配置 accessKey、secretKey")
		}
		return credentials, true, nil
	case "anonymous", "none", "public":
		return ruleS3Credentials{}, false, nil
	case "role", "iam", "default":
		if credentials, ok := ruleS3CredentialsFromConfig(config); ok {
			return credentials, true, nil
		}
		if credentials, ok := ruleS3CredentialsFromEnv(); ok {
			return credentials, true, nil
		}
		if credentials, ok, err := ruleS3CredentialsFromECS(ctx); err != nil || ok {
			return credentials, ok, err
		}
		if credentials, ok, err := ruleS3CredentialsFromEC2(ctx); err != nil || ok {
			return credentials, ok, err
		}
		return ruleS3Credentials{}, false, fmt.Errorf("未获取到 S3 云角色凭证")
	default:
		return ruleS3Credentials{}, false, fmt.Errorf("S3 凭证方式无效: %s", mode)
	}
}

func ruleS3CredentialsFromEnv() (ruleS3Credentials, bool) {
	credentials := ruleS3Credentials{
		AccessKey:    strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		SecretKey:    strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		SessionToken: strings.TrimSpace(os.Getenv("AWS_SESSION_TOKEN")),
	}
	return credentials, credentials.AccessKey != "" && credentials.SecretKey != ""
}

func ruleS3CredentialsFromECS(ctx context.Context) (ruleS3Credentials, bool, error) {
	target := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_FULL_URI"))
	if target == "" {
		relative := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"))
		if relative == "" {
			return ruleS3Credentials{}, false, nil
		}
		target = "http://169.254.170.2" + relative
	}
	headers := map[string]string{}
	if token := strings.TrimSpace(os.Getenv("AWS_CONTAINER_AUTHORIZATION_TOKEN")); token != "" {
		headers["Authorization"] = token
	}
	return fetchRuleS3Credentials(ctx, target, headers)
}

func ruleS3CredentialsFromEC2(ctx context.Context) (ruleS3Credentials, bool, error) {
	client := &http.Client{Timeout: ruleS3CredentialTimeout}
	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://169.254.169.254/latest/api/token", nil)
	if err != nil {
		return ruleS3Credentials{}, false, err
	}
	tokenReq.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")
	tokenResp, err := client.Do(tokenReq)
	if err != nil {
		return ruleS3Credentials{}, false, nil
	}
	defer tokenResp.Body.Close()
	if tokenResp.StatusCode < 200 || tokenResp.StatusCode >= 300 {
		return ruleS3Credentials{}, false, nil
	}
	tokenRaw, err := io.ReadAll(io.LimitReader(tokenResp.Body, 4096))
	if err != nil {
		return ruleS3Credentials{}, false, err
	}
	token := strings.TrimSpace(string(tokenRaw))
	if token == "" {
		return ruleS3Credentials{}, false, nil
	}

	roleReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://169.254.169.254/latest/meta-data/iam/security-credentials/", nil)
	if err != nil {
		return ruleS3Credentials{}, false, err
	}
	roleReq.Header.Set("X-aws-ec2-metadata-token", token)
	roleResp, err := client.Do(roleReq)
	if err != nil {
		return ruleS3Credentials{}, false, nil
	}
	defer roleResp.Body.Close()
	if roleResp.StatusCode < 200 || roleResp.StatusCode >= 300 {
		return ruleS3Credentials{}, false, nil
	}
	roleRaw, err := io.ReadAll(io.LimitReader(roleResp.Body, 4096))
	if err != nil {
		return ruleS3Credentials{}, false, err
	}
	roleName := strings.TrimSpace(strings.Split(string(roleRaw), "\n")[0])
	if roleName == "" {
		return ruleS3Credentials{}, false, nil
	}
	return fetchRuleS3Credentials(ctx, "http://169.254.169.254/latest/meta-data/iam/security-credentials/"+url.PathEscape(roleName), map[string]string{
		"X-aws-ec2-metadata-token": token,
	})
}

func fetchRuleS3Credentials(ctx context.Context, target string, headers map[string]string) (ruleS3Credentials, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return ruleS3Credentials{}, false, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := (&http.Client{Timeout: ruleS3CredentialTimeout}).Do(req)
	if err != nil {
		return ruleS3Credentials{}, false, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ruleS3Credentials{}, false, nil
	}
	var metadata ruleS3MetadataCredentials
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&metadata); err != nil {
		return ruleS3Credentials{}, false, err
	}
	credentials := ruleS3Credentials{
		AccessKey:    strings.TrimSpace(metadata.AccessKeyId),
		SecretKey:    strings.TrimSpace(metadata.SecretAccessKey),
		SessionToken: strings.TrimSpace(metadata.Token),
	}
	return credentials, credentials.AccessKey != "" && credentials.SecretKey != "", nil
}

type ruleS3ListResult struct {
	Contents []struct {
		Key string `xml:"Key"`
	} `xml:"Contents"`
}

func listRuleS3ObjectKeys(ctx context.Context, endpoint, bucket, region string, credentials ruleS3Credentials, hasCredentials bool, config map[string]any) ([]string, error) {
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
	if hasCredentials {
		signS3RequestWithToken(req, nil, region, credentials.AccessKey, credentials.SecretKey, credentials.SessionToken, time.Now().UTC())
	}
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

func getRuleS3Object(ctx context.Context, endpoint, bucket, key, region string, credentials ruleS3Credentials, hasCredentials bool) ([]byte, error) {
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	if hasCredentials {
		signS3RequestWithToken(req, nil, region, credentials.AccessKey, credentials.SecretKey, credentials.SessionToken, time.Now().UTC())
	}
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

func (s *sRule) publishDataIntegrationPayloads(ctx context.Context, source dataIntegrationSourceRow, payloads []map[string]any) error {
	cleanConfig := parseRuleConfig(source.CleanConfig)
	dispatchConfig := normalizeRuleDispatchConfig(parseRuleConfig(source.DispatchConfig))
	cleanErrorPolicy := normalizeRuleCleanErrorPolicy(source.CleanErrorPolicy)
	sampleRatio := ruleIngestOutputSampleRatio(parseRuleConfig(source.TaskConfig))
	for index, payload := range payloads {
		if !ruleSampleRatioAllows(index, sampleRatio) {
			continue
		}
		eventId := utility.GenID()
		cleaned, err := prepareRuleIngestCleanPayload(payload, source.CleanEnabled, cleanConfig)
		cleanedPayload := cleaned.Payload
		if err != nil {
			logSource := source
			logSource.EventType = ruleEventTypeFromPayload(payload, source.EventType)
			if cleanErrorPolicy == "keep_raw" {
				cleanedPayload = payload
			} else {
				if logErr := s.recordRuleIngestLog(ctx, eventId, logSource, payload, "clean_failed", "", err.Error(), nil); logErr != nil {
					return logErr
				}
				if cleanErrorPolicy == "stop_task" {
					return err
				}
				continue
			}
		} else if cleaned.Dropped {
			logSource := source
			logSource.EventType = ruleEventTypeFromPayload(cleaned.Payload, source.EventType)
			if err := s.recordRuleIngestLog(ctx, eventId, logSource, cleaned.Payload, "dropped", "", "", nil); err != nil {
				return err
			}
			continue
		}
		eventType := ruleEventTypeFromPayload(cleanedPayload, source.EventType)
		enriched := enrichRuleIngestPayload(source, cleanedPayload, eventType, eventId)
		status, dispatchError, err := s.dispatchIngestPayload(ctx, source, enriched, dispatchConfig)
		if err != nil && status == "failed" {
			return err
		}
		logSource := source
		logSource.EventType = eventType
		if err := s.recordRuleIngestLog(ctx, eventId, logSource, enriched, status, "", dispatchError, nil); err != nil {
			return err
		}
	}
	return nil
}

func ruleIngestOutputSampleRatio(config map[string]any) int {
	value, ok := config["sampleRatio"]
	if !ok {
		return 100
	}
	ratio := toInt64(value)
	if ratio <= 0 {
		return 0
	}
	if ratio > 100 {
		return 100
	}
	return int(ratio)
}

func ruleSampleRatioAllows(index int, ratio int) bool {
	if ratio <= 0 {
		return false
	}
	if ratio >= 100 {
		return true
	}
	return index%100 < ratio
}

func enrichRuleIngestPayload(source dataIntegrationSourceRow, payload map[string]any, eventType string, eventId int64) map[string]any {
	enriched := copyRulePayload(payload)
	enriched["tenantId"] = source.TenantId
	enriched["sourceCode"] = source.Code
	enriched["sourceType"] = source.SourceType
	enriched["eventType"] = eventType
	if source.TaskId > 0 {
		enriched["ingestTaskId"] = source.TaskId
		enriched["ingestTaskCode"] = source.TaskCode
	}
	enriched["eventId"] = eventId
	return enriched
}

func ruleEventTypeFromPayload(payload map[string]any, fallback string) string {
	for _, key := range []string{"eventType", "event_type"} {
		eventType := strings.TrimSpace(fmt.Sprint(payload[key]))
		if eventType != "" && eventType != "<nil>" {
			return eventType
		}
	}
	fallback = strings.TrimSpace(fallback)
	if fallback != "" {
		return fallback
	}
	return "custom.event"
}

func (s *sRule) recordRuleIngestLog(ctx context.Context, id int64, source dataIntegrationSourceRow, payload map[string]any, status, decision, errorText string, ruleIds []int64) error {
	if ruleIds == nil {
		ruleIds = []int64{}
	}
	payloadJSON := encodeRuleConfig(payload)
	ruleIdsBytes, _ := json.Marshal(ruleIds)
	_, err := dao.SysDataIntegrationCleanLog.Ctx(ctx).Data(do.SysDataIntegrationCleanLog{
		Id:             id,
		TenantId:       source.TenantId,
		SourceId:       source.Id,
		SourceCode:     source.Code,
		EventType:      source.EventType,
		Payload:        gjson.New(payloadJSON),
		Decision:       decision,
		MatchedRuleIds: gjson.New(string(ruleIdsBytes)),
		Status:         status,
		Error:          errorText,
	}).Insert()
	return err
}

func (s *sRule) updateDataIntegrationSourceConfig(ctx context.Context, source dataIntegrationSourceRow, config map[string]any) error {
	if source.TaskId > 0 {
		taskConfig, err := decryptRuleEndpointConfig(parseRuleConfig(source.TaskConfig), ruleConfigAesKey(ctx))
		if err != nil {
			return err
		}
		taskConfig["_checkpoint"] = ruleConfigCheckpoint(config)
		return s.updateDataIntegrationCleanTaskConfig(ctx, source, taskConfig)
	}
	encrypted, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	_, err = dao.SysDataIntegrationSource.Ctx(ctx).
		Where(do.SysDataIntegrationSource{Id: source.Id, TenantId: source.TenantId}).
		Data(do.SysDataIntegrationSource{Config: gjson.New(encodeRuleConfig(encrypted))}).
		Update()
	return err
}

func (s *sRule) updateDataIntegrationCleanTaskConfig(ctx context.Context, source dataIntegrationSourceRow, config map[string]any) error {
	encrypted, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	_, err = dao.SysDataIntegrationCleanTask.Ctx(ctx).
		Where(do.SysDataIntegrationCleanTask{Id: source.TaskId, TenantId: source.TenantId}).
		Data(do.SysDataIntegrationCleanTask{Config: gjson.New(encodeRuleConfig(encrypted))}).
		Update()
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
		return fmt.Errorf("Kafka sink 需要配置 brokers 和 topic")
	}
	kafkaConfig, err := buildRuleKafkaConfig(config)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	producer, err := sarama.NewSyncProducer(brokers, kafkaConfig)
	if err != nil {
		return err
	}
	defer producer.Close()
	_, _, err = producer.SendMessage(&sarama.ProducerMessage{
		Key:       sarama.StringEncoder(fmt.Sprint(payload["eventType"])),
		Timestamp: time.Now(),
		Topic:     topic,
		Value:     sarama.ByteEncoder(raw),
	})
	return err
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

func sendS3Output(ctx context.Context, config map[string]any, payload map[string]any) error {
	endpoint := strings.TrimRight(ruleConfigString(config, "endpoint"), "/")
	bucket := strings.TrimSpace(ruleConfigString(config, "bucket"))
	key := renderRuleOutputKey(config, payload)
	region := strings.TrimSpace(ruleConfigString(config, "region"))
	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" || bucket == "" || key == "" {
		return fmt.Errorf("S3 输出需要配置 endpoint、bucket、keyTemplate")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	credentials, hasCredentials, err := resolveRuleS3Credentials(ctx, config)
	if err != nil {
		return err
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if hasCredentials {
		signS3RequestWithToken(req, raw, region, credentials.AccessKey, credentials.SecretKey, credentials.SessionToken, time.Now().UTC())
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("S3 输出失败: %s %s", resp.Status, string(body))
	}
	return nil
}

func renderRuleOutputKey(config map[string]any, payload map[string]any) string {
	template := strings.TrimSpace(ruleConfigString(config, "keyTemplate"))
	if template == "" {
		prefix := strings.Trim(strings.TrimSpace(ruleConfigString(config, "prefix")), "/")
		template = "{{eventType}}/{{eventId}}.json"
		if prefix != "" {
			template = prefix + "/" + template
		}
	}
	replacements := map[string]string{
		"{{tenantId}}":   fmt.Sprint(payload["tenantId"]),
		"{{eventType}}":  fmt.Sprint(payload["eventType"]),
		"{{eventId}}":    fmt.Sprint(payload["eventId"]),
		"{{sourceCode}}": fmt.Sprint(payload["sourceCode"]),
	}
	for key, value := range replacements {
		template = strings.ReplaceAll(template, key, value)
	}
	return strings.TrimLeft(template, "/")
}

func sendSearchOutput(ctx context.Context, sinkType string, config map[string]any, payload map[string]any) error {
	baseURL := strings.TrimRight(ruleConfigString(config, "baseUrl"), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(ruleConfigString(config, "url"), "/")
	}
	index := strings.Trim(ruleConfigString(config, "index"), "/")
	if baseURL == "" || index == "" {
		return fmt.Errorf("%s sink 需要配置 baseUrl 和 index", strings.ToUpper(sinkType))
	}
	target := baseURL + "/" + index + "/_doc"
	return postJSON(ctx, target, config, payload)
}

func sendSplunkOutput(ctx context.Context, config map[string]any, payload map[string]any) error {
	target := ruleConfigString(config, "hecUrl")
	if target == "" {
		target = ruleConfigString(config, "url")
	}
	if target == "" || ruleConfigString(config, "token") == "" {
		return fmt.Errorf("Splunk 输出需要配置 HEC URL 和 token")
	}
	body := map[string]any{
		"event": payload,
	}
	for _, key := range []string{"index", "source", "sourcetype", "host"} {
		if value := ruleConfigString(config, key); value != "" {
			body[key] = value
		}
	}
	configWithHeaders := copyRulePayload(config)
	headers, _ := configWithHeaders["headers"].(map[string]any)
	if headers == nil {
		headers = map[string]any{}
		configWithHeaders["headers"] = headers
	}
	headers["Authorization"] = "Splunk " + ruleConfigString(config, "token")
	return postJSON(ctx, target, configWithHeaders, body)
}
