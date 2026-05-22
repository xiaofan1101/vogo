package service

import (
	"context"
	"fmt"
	"strings"
)

const (
	ruleDispatchTargetRuleEngine   = "rule_engine"
	ruleDispatchTargetOutputSource = "output_source"
)

type ruleDispatchTarget struct {
	Type       string
	RouteCode  string
	OutputCode string
	Config     map[string]any
	Enabled    bool
}

func normalizeRuleDispatchConfig(config map[string]any) map[string]any {
	if config == nil {
		config = map[string]any{}
	}
	if len(ruleDispatchTargetsFromConfig(config)) == 0 {
		config["targets"] = []any{map[string]any{"type": ruleDispatchTargetRuleEngine, "enabled": true}}
	}
	if strings.TrimSpace(ruleConfigString(config, "failurePolicy")) == "" {
		config["failurePolicy"] = "continue"
	}
	if strings.TrimSpace(ruleConfigString(config, "mode")) == "" {
		config["mode"] = "parallel"
	}
	return config
}

func validateRuleDispatchConfig(config map[string]any) error {
	for _, target := range ruleDispatchTargetsFromConfig(config) {
		switch target.Type {
		case ruleDispatchTargetRuleEngine:
		case ruleDispatchTargetOutputSource:
			if target.OutputCode == "" {
				return fmt.Errorf("数据输出分发目标需要配置 outputCode")
			}
		default:
			return fmt.Errorf("分发目标类型无效: %s", target.Type)
		}
	}
	return nil
}

func ruleDispatchTargetsFromConfig(config map[string]any) []ruleDispatchTarget {
	targetMaps := ruleConfigMapSlice(config, "targets")
	targets := make([]ruleDispatchTarget, 0, len(targetMaps))
	for _, item := range targetMaps {
		enabled := true
		if _, ok := item["enabled"]; ok {
			enabled = ruleConfigBool(item, "enabled")
		}
		outputCode := strings.TrimSpace(ruleConfigString(item, "outputCode"))
		if outputCode == "" {
			outputCode = strings.TrimSpace(ruleConfigString(item, "sinkCode"))
		}
		target := ruleDispatchTarget{
			Type:       strings.ToLower(strings.TrimSpace(ruleConfigString(item, "type"))),
			RouteCode:  strings.TrimSpace(ruleConfigString(item, "routeCode")),
			OutputCode: outputCode,
			Config:     ruleConfigMap(item, "config"),
			Enabled:    enabled,
		}
		if target.Type == "" {
			target.Type = ruleDispatchTargetRuleEngine
		} else if target.Type == "output_sink" {
			target.Type = ruleDispatchTargetOutputSource
		}
		targets = append(targets, target)
	}
	return targets
}

func (s *sRule) dispatchIngestPayload(ctx context.Context, source dataIntegrationSourceRow, payload map[string]any, dispatchConfig map[string]any) (string, string, error) {
	targets := ruleDispatchTargetsFromConfig(normalizeRuleDispatchConfig(dispatchConfig))
	if len(targets) == 0 {
		targets = []ruleDispatchTarget{{Type: ruleDispatchTargetRuleEngine, Enabled: true}}
	}
	failurePolicy := strings.ToLower(strings.TrimSpace(ruleConfigString(dispatchConfig, "failurePolicy")))
	if failurePolicy == "" {
		failurePolicy = "continue"
	}

	status := "dispatched"
	errors := make([]string, 0)
	successCount := 0
	for _, target := range targets {
		if !target.Enabled {
			continue
		}
		if err := s.dispatchIngestPayloadToTarget(ctx, source, payload, target); err != nil {
			errors = append(errors, err.Error())
			if failurePolicy == "stop" || failurePolicy == "fail_fast" {
				return "failed", strings.Join(errors, "; "), err
			}
			continue
		}
		successCount++
	}
	if len(errors) > 0 {
		status = "partial_failed"
	}
	if successCount == 0 && len(errors) > 0 {
		status = "failed"
	}
	return status, strings.Join(errors, "; "), nil
}

func (s *sRule) dispatchIngestPayloadToTarget(ctx context.Context, source dataIntegrationSourceRow, payload map[string]any, target ruleDispatchTarget) error {
	switch target.Type {
	case ruleDispatchTargetRuleEngine:
		return s.PublishEvent(ctx, RuleEvent{
			TenantId:  source.TenantId,
			EventType: fmt.Sprint(payload["eventType"]),
			Payload:   payload,
		})
	case ruleDispatchTargetOutputSource:
		return s.sendDataIntegrationOutputSourceWithConfig(ctx, source.TenantId, target.OutputCode, payload, target.Config)
	default:
		return fmt.Errorf("分发目标类型无效: %s", target.Type)
	}
}
