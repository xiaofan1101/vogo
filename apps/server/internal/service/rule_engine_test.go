package service

import (
	"os"
	"regexp"
	"strings"
	"testing"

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

		for _, sinkType := range []string{"http", "kafka", "feishu", "lark", "log"} {
			t.Assert(isAllowedRuleOutputSinkType(sinkType), true)
		}
		t.Assert(isAllowedRuleOutputSinkType("smtp"), false)
	})
}

func TestRuleConnectionAndIngestTaskValidationAreSeparated(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateDataSourceConfig("kafka", map[string]any{"brokers": []string{"127.0.0.1:9092"}}))
		t.AssertNil(validateDataSourceConfig("s3", map[string]any{
			"accessKey": "ak",
			"endpoint":  "https://s3.example.com",
			"region":    "us-east-1",
			"secretKey": "sk",
		}))

		t.AssertNil(validateRuleIngestTaskConfig("kafka", map[string]any{"groupId": "vogo-risk", "topic": "risk-events"}))
		t.AssertNE(validateRuleIngestTaskConfig("kafka", map[string]any{"groupId": "vogo-risk"}), nil)
		t.AssertNil(validateRuleIngestTaskConfig("s3", map[string]any{"bucket": "logs", "prefix": "risk/"}))
		t.AssertNE(validateRuleIngestTaskConfig("s3", map[string]any{"prefix": "risk/"}), nil)
	})
}

func TestRuleOutputSourceAndRouteValidationAreSeparated(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateOutputSinkConfig("kafka", map[string]any{"brokers": []string{"127.0.0.1:9092"}}))
		t.AssertNil(validateRuleOutputRouteConfig("kafka", map[string]any{"topic": "risk-alerts"}))
		t.AssertNE(validateRuleOutputRouteConfig("kafka", map[string]any{}), nil)
		t.AssertNil(validateRuleOutputRouteConfig("feishu", map[string]any{"messageTemplate": "规则告警：{{message}}"}))
	})
}

func TestRuleHttpOutputRouteResolvesBaseUrlAndPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		config := mergeRuleOutputRouteConfig("http", map[string]any{"baseUrl": "https://example.com/"}, map[string]any{"path": "/alerts"})

		t.Assert(config["url"], "https://example.com/alerts")
	})
}

func TestRuleIngestTaskSignatureChangesWhenTaskConfigChanges(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		task := ruleDataSourceRow{TenantId: "default", SourceType: "kafka", EventType: "risk.event", Code: "prod-kafka", Config: `{"brokers":["127.0.0.1:9092"]}`, TaskConfig: `{"topic":"a"}`}
		next := task
		next.TaskConfig = `{"topic":"b"}`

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
				"secretKey": "s3-secret",
			},
		}

		encrypted, err := encryptRuleEndpointConfig(config, key)
		t.AssertNil(err)
		t.AssertNE(encrypted["token"], "source-token")
		t.Assert(strings.HasPrefix(encrypted["token"].(string), paymentConfigEncryptedPrefix), true)
		t.Assert(encrypted["public"], "visible")

		decrypted, err := decryptRuleEndpointConfig(encrypted, key)
		t.AssertNil(err)
		t.Assert(decrypted["token"], "source-token")
		t.Assert(decrypted["public"], "visible")
		t.Assert(decrypted["headers"].(map[string]any)["Authorization"], "Bearer secret")
		t.Assert(decrypted["s3"].(map[string]any)["secretKey"], "s3-secret")

		masked := maskRuleEndpointConfig(encrypted)
		t.Assert(masked["token"], ruleSecretMask)
		t.Assert(masked["public"], "visible")
		t.Assert(masked["headers"].(map[string]any)["Authorization"], ruleSecretMask)
		t.Assert(masked["headers"].(map[string]any)["X-Trace"], "keep")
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
