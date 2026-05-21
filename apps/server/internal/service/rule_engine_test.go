package service

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/gogf/gf/v2/test/gtest"

	v1 "vogo/api/admin/v1"
)

func TestRuleConditionCELDecisionVariables(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		matched, err := evaluateRuleExpression(`tenantId == "default" && riskScore >= 80 && path.startsWith("/api/v1/admin")`, map[string]any{
			"tenantId":  "default",
			"riskScore": int64(90),
			"path":      "/api/v1/admin/member/list",
		})

		t.AssertNil(err)
		t.Assert(matched, true)
	})
}

func TestRuleJsonbWriteSQLUsesCastExpression(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		pattern := regexp.MustCompile(`\$\d+::jsonb`)
		for _, filename := range []string{"rule.go", "rule_connectors.go", "security.go"} {
			content, err := os.ReadFile(filename)
			t.AssertNil(err)
			t.Assert(pattern.FindString(string(content)), "")
		}
	})
}

func TestRuleEndpointConfigLoaderDoesNotEmbedLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("rule.go")
		t.AssertNil(err)
		pattern := regexp.MustCompile(`(?s)func \(s \*sRule\) loadRuleEndpointConfig.*?func encodeRuleAny`)
		body := pattern.FindString(string(content))
		t.AssertNE(body, "")
		t.Assert(strings.Contains(body, "LIMIT 1"), false)
	})
}

func TestRuleEndpointConfigLoaderNormalizesNoRows(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		err := normalizeRuleEndpointConfigLoadError(sql.ErrNoRows, "数据输入")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "数据输入不存在或已删除"), true)

		wrapped := normalizeRuleEndpointConfigLoadError(fmt.Errorf("scan: %w", sql.ErrNoRows), "数据输出")
		t.AssertNE(wrapped, nil)
		t.Assert(strings.Contains(wrapped.Error(), "数据输出不存在或已删除"), true)
	})
}

func TestRuleIngestRunnerRefreshNowUsesServerContextImmediately(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type contextKey string
		key := contextKey("owner")
		var (
			calls       int
			receivedCtx context.Context
		)
		runner := &sRuleIngestRunner{
			baseCtx: context.WithValue(context.Background(), key, "server"),
			refreshFunc: func(ctx context.Context) {
				calls++
				receivedCtx = ctx
			},
			running: make(map[int64]ruleIngestRunnerTask),
			started: true,
		}

		runner.RefreshNow(context.WithValue(context.Background(), key, "request"))

		t.Assert(calls, 1)
		t.Assert(receivedCtx.Value(key), "server")
	})
}

func TestRuleIngestRunnerRefreshNowIgnoresStoppedRunner(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		calls := 0
		runner := &sRuleIngestRunner{
			refreshFunc: func(context.Context) {
				calls++
			},
			running: make(map[int64]ruleIngestRunnerTask),
		}

		runner.RefreshNow(context.Background())

		t.Assert(calls, 0)
	})
}

func TestRuleIngestTaskBulkRequestsSupportSelectedAndFilteredAll(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, requestType := range []reflect.Type{
			reflect.TypeOf(v1.RuleIngestTaskListReq{}),
			reflect.TypeOf(v1.RuleIngestTaskDeleteReq{}),
			reflect.TypeOf(v1.RuleIngestTaskStatusReq{}),
		} {
			for _, field := range []string{"SourceId", "Topic", "GroupId", "Broker", "Username", "Bucket", "Prefix", "Path"} {
				_, ok := requestType.FieldByName(field)
				t.Assert(ok, true)
			}
		}
	})
}

func TestRuleIngestTaskCleanAndDispatchFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, target := range []any{v1.RuleIngestTaskItem{}, v1.RuleIngestTaskEditReq{}} {
			typ := reflect.TypeOf(target)
			for _, field := range []string{"CleanEnabled", "CleanConfig", "CleanErrorPolicy", "DispatchConfig"} {
				_, ok := typ.FieldByName(field)
				t.Assert(ok, true)
			}
		}
	})
}

func TestRuleCleanPipelineTransformsPayload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		result, err := applyRuleCleanPipeline(map[string]any{
			"name":   "  alice  ",
			"raw":    `{"score":90}`,
			"secret": "token",
			"user":   map[string]any{"id": "42"},
		}, map[string]any{
			"steps": []any{
				map[string]any{"type": "rename", "from": "user.id", "to": "userId"},
				map[string]any{"type": "to_int", "field": "userId"},
				map[string]any{"type": "trim", "field": "name"},
				map[string]any{"type": "parse_json", "field": "raw"},
				map[string]any{"type": "mask", "field": "secret"},
				map[string]any{"type": "set_event_type", "value": "security.event"},
			},
		})

		t.AssertNil(err)
		t.Assert(result.Dropped, false)
		t.Assert(result.Payload["name"], "alice")
		t.Assert(result.Payload["userId"], int64(42))
		t.Assert(result.Payload["secret"], "***")
		t.Assert(result.Payload["eventType"], "security.event")
		raw, ok := result.Payload["raw"].(map[string]any)
		t.Assert(ok, true)
		t.Assert(raw["score"], float64(90))
	})
}

func TestRuleCleanPipelineCanDropPayload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		result, err := applyRuleCleanPipeline(map[string]any{"drop": true}, map[string]any{
			"steps": []any{map[string]any{"type": "drop_if", "condition": `data["drop"] == true`}},
		})

		t.AssertNil(err)
		t.Assert(result.Dropped, true)
	})
}

func TestRuleCleanPayloadBypassesConfigWhenDisabled(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		result, err := prepareRuleIngestCleanPayload(map[string]any{
			"name": "  alice  ",
		}, false, map[string]any{
			"steps": []any{
				map[string]any{"type": "trim", "field": "name"},
				map[string]any{"type": "regex_replace", "field": "name", "pattern": "["},
			},
		})

		t.AssertNil(err)
		t.Assert(result.Dropped, false)
		t.Assert(result.Payload["name"], "  alice  ")
	})
}

func TestRuleDispatchConfigDefaultsToRuleEngineAndSupportsMultipleTargets(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		defaults := normalizeRuleDispatchConfig(nil)
		targets := ruleDispatchTargetsFromConfig(defaults)
		t.Assert(len(targets), 1)
		t.Assert(targets[0].Type, ruleDispatchTargetRuleEngine)
		configField, ok := reflect.TypeOf(ruleDispatchTarget{}).FieldByName("Config")
		t.Assert(ok, true)
		t.Assert(configField.Type.Kind(), reflect.Map)
		t.AssertNil(validateRuleDispatchConfig(map[string]any{
			"targets": []any{
				map[string]any{"type": "rule_engine", "enabled": true},
				map[string]any{"type": "output_sink", "sinkCode": "to-s3", "config": map[string]any{"bucket": "task-bucket"}},
				map[string]any{"type": "output_sink", "sinkCode": "debug-log"},
			},
		}))
	})
}

func TestRuleConnectorApiIDsSerializeAsStrings(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		assertJSONStringTag := func(target any, fieldName string) {
			field, ok := reflect.TypeOf(target).FieldByName(fieldName)
			t.Assert(ok, true)
			t.Assert(strings.Contains(string(field.Tag.Get("json")), ",string"), true)
		}

		assertJSONStringTag(v1.RuleDataSourceItem{}, "Id")
		assertJSONStringTag(v1.RuleDataSourceEditRes{}, "Id")
		assertJSONStringTag(v1.RuleIngestTaskItem{}, "Id")
		assertJSONStringTag(v1.RuleIngestTaskItem{}, "SourceId")
		assertJSONStringTag(v1.RuleIngestTaskEditRes{}, "Id")
		assertJSONStringTag(v1.RuleOutputSinkItem{}, "Id")
		assertJSONStringTag(v1.RuleOutputSinkEditRes{}, "Id")
		assertJSONStringTag(v1.RuleOutputRouteItem{}, "Id")
		assertJSONStringTag(v1.RuleOutputRouteItem{}, "SinkId")
		assertJSONStringTag(v1.RuleOutputRouteEditRes{}, "Id")
	})
}

func TestRuleConditionCELSupportsGenericPayload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		payload := map[string]any{"source": "cron", "duration": int64(1200)}
		matched, err := evaluateRuleExpression(`payload["source"] == "cron" && data["duration"] >= 1000`, map[string]any{
			"data":    payload,
			"payload": payload,
		})

		t.AssertNil(err)
		t.Assert(matched, true)
	})
}

func TestRuleConditionCELRejectsInvalidExpression(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, err := evaluateRuleExpression(`tenantId ==`, map[string]any{"tenantId": "default"})
		t.AssertNE(err, nil)
	})
}

func TestRuleActionWhitelistRejectsUnknownAction(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isAllowedRuleAction("security.block_ip"), true)
		t.Assert(isAllowedRuleAction("output.send"), true)
		t.Assert(isAllowedRuleAction("system.exec_shell"), false)
		t.Assert(isAllowedRuleAction("webhook.call"), true)
	})
}

func TestRuleActionDefinitionsIncludeRiskControlMetadata(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		definition, ok := findRuleActionDefinition("security.block_ip")

		t.Assert(ok, true)
		t.Assert(definition.Group, "security")
		t.Assert(definition.ParamSchema["ip"], "string")
		t.Assert(definition.ParamSchema["expiresMinutes"], "int")
	})
}

func TestRuleConditionCELSupportsDynamicEventFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		fields := []v1.RuleFieldItem{
			{Name: "orderAmount", Type: "number", Title: "订单金额"},
			{Name: "vip", Type: "bool", Title: "是否 VIP"},
			{Name: "country", Type: "string", Title: "国家"},
		}

		matched, err := evaluateRuleExpressionWithFields(`orderAmount >= 1000 && vip && country == "CN"`, map[string]any{
			"orderAmount": 1200.5,
			"vip":         true,
			"country":     "CN",
		}, fields)

		t.AssertNil(err)
		t.Assert(matched, true)
	})
}

func TestRuleConditionCELSupportsIpCidrFunction(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		matched, err := evaluateRuleExpression(`ipInCidr(sourceIp, "192.168.1.0/24")`, map[string]any{
			"sourceIp": "192.168.1.23",
		})

		t.AssertNil(err)
		t.Assert(matched, true)
	})
}

func TestRuleConditionCELSupportsJsonPathEventFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		fields := []v1.RuleFieldItem{
			{Name: "orderAmount", Type: "int", Title: "订单金额", JsonPath: "$.order.amount"},
			{Name: "buyerCountry", Type: "string", Title: "买家国家", JsonPath: "$.buyer.country"},
		}
		payload := map[string]any{
			"buyer": map[string]any{"country": "CN"},
			"order": map[string]any{"amount": 1200},
		}

		matched, err := evaluateRuleExpressionWithFields(`orderAmount >= 1000 && buyerCountry == "CN"`, map[string]any{
			"payload": payload,
		}, fields)

		t.AssertNil(err)
		t.Assert(matched, true)
	})
}

func TestRuleBaseFieldsUseEventModelNaming(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, field := range baseRuleFields {
			if field.Name == "eventType" {
				t.Assert(field.Title, "事件模型")
				return
			}
		}
		t.Fatal("eventType field not found")
	})
}

func TestRuleActionDefinitionCanBeConfigured(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		definition := v1.RuleActionDefinition{
			ActionType:   "fraud.notify_review",
			ExecutorType: "output.send",
			Group:        "fraud",
			Title:        "发送风控审核告警",
			ParamSchema:  map[string]string{"sinkCode": "string", "message": "string"},
			Status:       1,
		}

		t.Assert(ruleActionDefinitionEnabled(definition), true)
		t.Assert(ruleActionExecutorAllowed(definition), true)
	})
}

func TestRuleTenantScopeMatching(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(ruleAppliesToTenant("platform", "default", "tenant-a"), true)
		t.Assert(ruleAppliesToTenant("tenant", "tenant-a", "tenant-a"), true)
		t.Assert(ruleAppliesToTenant("tenant", "tenant-a", "tenant-b"), false)
	})
}

func TestRuleEndpointTypeValidation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, sourceType := range []string{"http", "kafka", "s3", "log", "manual"} {
			t.Assert(isAllowedRuleDataSourceType(sourceType), true)
		}
		t.Assert(isAllowedRuleDataSourceType("shell"), false)

		for _, sinkType := range []string{"http", "kafka", "feishu", "lark", "log", "s3", "elasticsearch", "opensearch", "splunk"} {
			t.Assert(isAllowedRuleOutputSinkType(sinkType), true)
		}
		t.Assert(isAllowedRuleOutputSinkType("smtp"), false)
	})
}

func TestRuleConnectionAndIngestTaskValidationAreSeparated(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateDataSourceConfig("kafka", map[string]any{"brokers": []string{"127.0.0.1:9092"}}))
		t.AssertNil(validateDataSourceConfig("s3", map[string]any{
			"endpoint":       "https://s3.example.com",
			"region":         "us-east-1",
			"credentialMode": "role",
		}))
		t.AssertNE(validateDataSourceConfig("s3", map[string]any{"region": "us-east-1"}), nil)

		t.AssertNil(validateRuleIngestTaskConfig("kafka", map[string]any{"groupId": "vogo-risk", "topic": "risk-events"}))
		t.AssertNE(validateRuleIngestTaskConfig("kafka", map[string]any{"groupId": "vogo-risk"}), nil)
		t.AssertNil(validateRuleIngestTaskConfig("s3", map[string]any{"bucket": "logs", "prefix": "risk/"}))
		t.AssertNE(validateRuleIngestTaskConfig("s3", map[string]any{"prefix": "risk/"}), nil)
	})
}

func TestRuleDataSourceDoesNotOwnEventType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, itemHasEventType := reflect.TypeOf(v1.RuleDataSourceItem{}).FieldByName("EventType")
		_, editHasEventType := reflect.TypeOf(v1.RuleDataSourceEditReq{}).FieldByName("EventType")

		t.Assert(itemHasEventType, false)
		t.Assert(editHasEventType, false)
		t.Assert(ruleEventTypeFromPayload(map[string]any{"eventType": "order.paid"}, ""), "order.paid")
		t.Assert(ruleEventTypeFromPayload(map[string]any{}, ""), "custom.event")
	})
}

func TestRuleKafkaAuthModes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, mode := range []string{"none", "plain", "scram-sha-256", "scram-sha-512", "oauthbearer"} {
			config := map[string]any{
				"authMode": mode,
				"brokers":  []string{"127.0.0.1:9092"},
				"password": "pass",
				"token":    "oauth-token",
				"username": "user",
			}
			t.AssertNil(validateDataSourceConfig("kafka", config))
			kafkaConfig, err := buildRuleKafkaConfig(config)
			t.AssertNil(err)
			if mode == "none" {
				t.Assert(kafkaConfig.Net.SASL.Enable, false)
			} else {
				t.Assert(kafkaConfig.Net.SASL.Enable, true)
			}
		}

		t.AssertNE(validateDataSourceConfig("kafka", map[string]any{
			"authMode": "plain",
			"brokers":  []string{"127.0.0.1:9092"},
		}), nil)
		t.AssertNE(validateDataSourceConfig("kafka", map[string]any{
			"authMode": "oauthbearer",
			"brokers":  []string{"127.0.0.1:9092"},
		}), nil)
		t.AssertNE(validateDataSourceConfig("kafka", map[string]any{
			"authMode": "kerberos",
			"brokers":  []string{"127.0.0.1:9092"},
		}), nil)

		kafkaConfig, err := buildRuleKafkaConfig(map[string]any{
			"authMode":           "scram-sha-512",
			"brokers":            []string{"127.0.0.1:9092"},
			"insecureSkipVerify": true,
			"password":           "pass",
			"maxBytes":           2_097_152,
			"maxWaitSeconds":     2,
			"minBytes":           64,
			"tls":                true,
			"username":           "user",
		})
		t.AssertNil(err)
		t.Assert(kafkaConfig.Net.TLS.Enable, true)
		t.Assert(kafkaConfig.Net.TLS.Config.InsecureSkipVerify, true)
		t.Assert(kafkaConfig.Net.SASL.Mechanism, sarama.SASLTypeSCRAMSHA512)
		t.AssertNE(kafkaConfig.Net.SASL.SCRAMClientGeneratorFunc, nil)
		t.Assert(kafkaConfig.Consumer.Fetch.Min, int32(64))
		t.Assert(kafkaConfig.Consumer.Fetch.Default, int32(2_097_152))
		t.Assert(kafkaConfig.Consumer.MaxWaitTime, 2*time.Second)

		plainConfig, err := buildRuleKafkaConfig(map[string]any{
			"authMode": "plain",
			"brokers":  []string{"127.0.0.1:9092"},
			"password": "pass",
			"username": "user",
		})
		t.AssertNil(err)
		t.Assert(plainConfig.Net.SASL.Mechanism, sarama.SASLTypePlaintext)

		oauthConfig, err := buildRuleKafkaConfig(map[string]any{
			"authMode": "oauthbearer",
			"brokers":  []string{"127.0.0.1:9092"},
			"token":    "oauth-token",
		})
		t.AssertNil(err)
		t.Assert(oauthConfig.Net.SASL.Mechanism, sarama.SASLTypeOAuth)
		t.AssertNE(oauthConfig.Net.SASL.TokenProvider, nil)
	})
}

func TestRuleS3CredentialsAreOptionalAndSupportSessionToken(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, ok := ruleS3CredentialsFromConfig(map[string]any{"endpoint": "https://s3.example.com"})
		t.Assert(ok, false)

		credentials, ok := ruleS3CredentialsFromConfig(map[string]any{
			"accessKey":    "ak",
			"secretKey":    "sk",
			"sessionToken": "session",
		})
		t.Assert(ok, true)
		t.Assert(credentials.AccessKey, "ak")
		t.Assert(credentials.SecretKey, "sk")
		t.Assert(credentials.SessionToken, "session")

		req, err := http.NewRequest(http.MethodGet, "https://s3.example.com/logs/a.json", nil)
		t.AssertNil(err)
		signS3RequestWithToken(req, nil, "us-east-1", "ak", "sk", "session", time.Unix(1_700_000_000, 0).UTC())
		t.Assert(req.Header.Get("X-Amz-Security-Token"), "session")
		t.Assert(strings.Contains(req.Header.Get("Authorization"), "x-amz-security-token"), true)
	})
}

func TestRuleOutputSourceAndRouteValidationAreSeparated(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateOutputSinkConfig("kafka", map[string]any{"brokers": []string{"127.0.0.1:9092"}}))
		t.AssertNil(validateRuleOutputRouteConfig("kafka", map[string]any{"topic": "risk-alerts"}))
		t.AssertNE(validateRuleOutputRouteConfig("kafka", map[string]any{}), nil)
		t.AssertNil(validateRuleOutputRouteConfig("feishu", map[string]any{"messageTemplate": "规则告警：{{message}}"}))
		t.AssertNil(validateOutputSinkConfig("s3", map[string]any{"endpoint": "https://s3.example.com", "region": "us-east-1", "credentialMode": "role"}))
		t.AssertNil(validateRuleOutputRouteConfig("s3", map[string]any{"bucket": "cleaned", "keyTemplate": "{{eventId}}.json"}))
		t.AssertNil(validateOutputSinkConfig("elasticsearch", map[string]any{"baseUrl": "https://es.example.com"}))
		t.AssertNil(validateRuleOutputRouteConfig("elasticsearch", map[string]any{"index": "risk-events"}))
		t.AssertNil(validateOutputSinkConfig("opensearch", map[string]any{"baseUrl": "https://os.example.com"}))
		t.AssertNil(validateRuleOutputRouteConfig("opensearch", map[string]any{"index": "risk-events"}))
		t.AssertNil(validateOutputSinkConfig("splunk", map[string]any{"hecUrl": "https://splunk.example.com:8088/services/collector/event", "token": "hec-token"}))
		t.AssertNil(validateRuleOutputRouteConfig("splunk", map[string]any{"index": "security", "sourcetype": "_json"}))
	})
}

func TestRuleHttpOutputRouteResolvesBaseUrlAndPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		config := mergeRuleOutputRouteConfig("http", map[string]any{"baseUrl": "https://example.com/"}, map[string]any{"path": "/alerts"})

		t.Assert(config["url"], "https://example.com/alerts")
	})
}

func TestRuleOutputRouteOverrideConfigWinsOverRouteDefault(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		config := mergeRuleOutputRouteConfig(
			"kafka",
			map[string]any{"brokers": []string{"127.0.0.1:9092"}},
			map[string]any{"topic": "route-topic", "keyTemplate": "{{eventType}}"},
			map[string]any{"topic": "task-topic", "keyTemplate": "{{sourceCode}}"},
		)

		t.Assert(config["topic"], "task-topic")
		t.Assert(config["keyTemplate"], "{{sourceCode}}")
	})
}

func TestRuleIngestTaskSignatureChangesWhenTaskConfigChanges(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		task := ruleDataSourceRow{TenantId: "default", SourceType: "kafka", EventType: "risk.event", Code: "prod-kafka", Config: `{"brokers":["127.0.0.1:9092"]}`, TaskConfig: `{"topic":"a"}`}
		next := task
		next.TaskConfig = `{"topic":"b"}`

		t.AssertNE(ruleIngestTaskSignature(task), ruleIngestTaskSignature(next))

		next = task
		next.CleanConfig = `{"steps":[{"type":"trim","field":"name"}]}`
		t.AssertNE(ruleIngestTaskSignature(task), ruleIngestTaskSignature(next))

		next = task
		next.DispatchConfig = `{"targets":[{"type":"output_sink","sinkCode":"to-s3","config":{"bucket":"cleaned"}}]}`
		t.AssertNE(ruleIngestTaskSignature(task), ruleIngestTaskSignature(next))
	})
}

func TestRuleOutputSinkFeishuSignature(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sign := signFeishuBot("1700000000", "test-secret")

		t.AssertNE(sign, "")
		t.Assert(sign, "mbm4Y4oluIPQ00qlBIhX8vAZ0EKv3nw0LuTb91jPL84=")
	})
}

func TestRuleEndpointConfigEncryptsDecryptsAndMasksSecrets(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		key := "12345678901234567890123456789012"
		config := map[string]any{
			"token":  "source-token",
			"public": "visible",
			"headers": map[string]any{
				"Authorization": "Bearer secret",
				"X-Trace":       "keep",
			},
			"s3": map[string]any{
				"accessKey":    "s3-ak",
				"clientKey":    "client-key",
				"secretKey":    "s3-secret",
				"sessionToken": "s3-session",
			},
		}

		encrypted, err := encryptRuleEndpointConfig(config, key)
		t.AssertNil(err)
		t.AssertNE(encrypted["token"], "source-token")
		t.Assert(strings.HasPrefix(encrypted["token"].(string), paymentConfigEncryptedPrefix), true)
		t.Assert(encrypted["public"], "visible")
		t.AssertNE(encrypted["s3"].(map[string]any)["accessKey"], "s3-ak")
		t.Assert(strings.HasPrefix(encrypted["s3"].(map[string]any)["accessKey"].(string), paymentConfigEncryptedPrefix), true)
		t.AssertNE(encrypted["s3"].(map[string]any)["clientKey"], "client-key")

		decrypted, err := decryptRuleEndpointConfig(encrypted, key)
		t.AssertNil(err)
		t.Assert(decrypted["token"], "source-token")
		t.Assert(decrypted["public"], "visible")
		t.Assert(decrypted["headers"].(map[string]any)["Authorization"], "Bearer secret")
		t.Assert(decrypted["s3"].(map[string]any)["accessKey"], "s3-ak")
		t.Assert(decrypted["s3"].(map[string]any)["clientKey"], "client-key")
		t.Assert(decrypted["s3"].(map[string]any)["secretKey"], "s3-secret")
		t.Assert(decrypted["s3"].(map[string]any)["sessionToken"], "s3-session")

		masked := maskRuleEndpointConfig(encrypted)
		t.Assert(masked["token"], ruleSecretMask)
		t.Assert(masked["public"], "visible")
		t.Assert(masked["headers"].(map[string]any)["Authorization"], ruleSecretMask)
		t.Assert(masked["headers"].(map[string]any)["X-Trace"], "keep")
		t.Assert(masked["s3"].(map[string]any)["accessKey"], ruleSecretMask)
		t.Assert(masked["s3"].(map[string]any)["clientKey"], ruleSecretMask)
	})
}

func TestRuleDataPayloadParserSupportsObjectArrayAndJsonLines(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		objectPayloads, err := parseRuleDataPayloads([]byte(`{"amount":100}`))
		t.AssertNil(err)
		t.Assert(len(objectPayloads), 1)
		t.Assert(objectPayloads[0]["amount"], float64(100))

		arrayPayloads, err := parseRuleDataPayloads([]byte(`[{"amount":100},{"amount":200}]`))
		t.AssertNil(err)
		t.Assert(len(arrayPayloads), 2)
		t.Assert(arrayPayloads[1]["amount"], float64(200))

		linePayloads, err := parseRuleDataPayloads([]byte("{\"amount\":100}\n{\"amount\":200}\n"))
		t.AssertNil(err)
		t.Assert(len(linePayloads), 2)
		t.Assert(linePayloads[1]["amount"], float64(200))
	})
}

func TestRuleQueueStatusRetriesBeforeDeadLetter(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		status, nextRetry := nextRuleQueueStatus("boom", 0, 3)
		t.Assert(status, "pending")
		t.Assert(nextRetry, 1)

		status, nextRetry = nextRuleQueueStatus("boom", 2, 3)
		t.Assert(status, "failed")
		t.Assert(nextRetry, 3)

		status, nextRetry = nextRuleQueueStatus("", 2, 3)
		t.Assert(status, "success")
		t.Assert(nextRetry, 3)
	})
}
