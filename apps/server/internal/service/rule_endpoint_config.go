package service

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
)

const ruleSecretMask = "******"

func ruleConfigAesKey(ctx context.Context) string {
	key := strings.TrimSpace(g.Cfg().MustGet(ctx, "rule.configAesKey", "").String())
	if key != "" {
		return key
	}
	return strings.TrimSpace(g.Cfg().MustGet(ctx, "payment.configAesKey", "").String())
}

func ruleConfigKeyError() error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "策略引擎 AES Key 未配置")
}

func encryptRuleEndpointConfig(config map[string]any, key string) (map[string]any, error) {
	if key == "" {
		return nil, ruleConfigKeyError()
	}
	return transformRuleEndpointConfig(config, func(path []string, value string) (any, error) {
		if value == "" || value == ruleSecretMask || strings.HasPrefix(value, paymentConfigEncryptedPrefix) || !ruleConfigPathIsSecret(path) {
			return value, nil
		}
		return encryptPaymentConfigValue(value, key)
	})
}

func decryptRuleEndpointConfig(config map[string]any, key string) (map[string]any, error) {
	if key == "" {
		return nil, ruleConfigKeyError()
	}
	return transformRuleEndpointConfig(config, func(path []string, value string) (any, error) {
		if value == "" || !strings.HasPrefix(value, paymentConfigEncryptedPrefix) {
			return value, nil
		}
		return decryptPaymentConfigValue(value, key)
	})
}

func maskRuleEndpointConfig(config map[string]any) map[string]any {
	result, _ := transformRuleEndpointConfig(config, func(path []string, value string) (any, error) {
		if value != "" && ruleConfigPathIsSecret(path) {
			return ruleSecretMask, nil
		}
		return value, nil
	})
	return result
}

func mergeMaskedRuleEndpointConfig(current, incoming map[string]any) map[string]any {
	result := make(map[string]any, len(incoming))
	for key, value := range incoming {
		path := []string{key}
		result[key] = mergeMaskedRuleValue(path, ruleConfigValueAt(current, path), value)
	}
	return result
}

func mergeMaskedRuleValue(path []string, current any, incoming any) any {
	switch typed := incoming.(type) {
	case map[string]any:
		currentMap, _ := current.(map[string]any)
		next := make(map[string]any, len(typed))
		for key, value := range typed {
			nextPath := append(append([]string{}, path...), key)
			next[key] = mergeMaskedRuleValue(nextPath, ruleConfigValueAt(currentMap, []string{key}), value)
		}
		return next
	case string:
		if typed == ruleSecretMask && ruleConfigPathIsSecret(path) {
			if currentString, ok := current.(string); ok {
				return currentString
			}
		}
		return typed
	default:
		return incoming
	}
}

func ruleConfigValueAt(config map[string]any, path []string) any {
	if len(path) == 0 || config == nil {
		return nil
	}
	value, ok := config[path[0]]
	if !ok || len(path) == 1 {
		return value
	}
	next, _ := value.(map[string]any)
	return ruleConfigValueAt(next, path[1:])
}

func transformRuleEndpointConfig(config map[string]any, transform func(path []string, value string) (any, error)) (map[string]any, error) {
	if config == nil {
		return map[string]any{}, nil
	}
	result := make(map[string]any, len(config))
	for key, value := range config {
		transformed, err := transformRuleEndpointValue([]string{key}, value, transform)
		if err != nil {
			return nil, err
		}
		result[key] = transformed
	}
	return result, nil
}

func transformRuleEndpointValue(path []string, value any, transform func(path []string, value string) (any, error)) (any, error) {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			nextPath := append(append([]string{}, path...), key)
			transformed, err := transformRuleEndpointValue(nextPath, item, transform)
			if err != nil {
				return nil, err
			}
			result[key] = transformed
		}
		return result, nil
	case []any:
		result := make([]any, 0, len(typed))
		for i, item := range typed {
			transformed, err := transformRuleEndpointValue(path, item, transform)
			if err != nil {
				return nil, err
			}
			result = append(result, transformed)
			_ = i
		}
		return result, nil
	case string:
		return transform(path, typed)
	default:
		return value, nil
	}
}

func ruleConfigPathIsSecret(path []string) bool {
	if len(path) == 0 {
		return false
	}
	last := strings.ToLower(path[len(path)-1])
	parent := ""
	if len(path) > 1 {
		parent = strings.ToLower(path[len(path)-2])
	}
	if parent == "headers" && (last == "authorization" || last == "proxy-authorization" || strings.HasPrefix(last, "x-api-key")) {
		return true
	}
	return strings.Contains(last, "secret") ||
		strings.Contains(last, "token") ||
		strings.Contains(last, "password") ||
		strings.Contains(last, "privatekey") ||
		strings.Contains(last, "private_key") ||
		strings.Contains(last, "clientkey") ||
		strings.Contains(last, "client_key") ||
		strings.Contains(last, "accesskey") ||
		strings.Contains(last, "access_key") ||
		strings.Contains(last, "apikey") ||
		strings.Contains(last, "api_key") ||
		last == "authorization" ||
		last == "webhook"
}
