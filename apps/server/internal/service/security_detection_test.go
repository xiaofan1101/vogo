package service

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSecurityClassifiesRequestAttackPatterns(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cases := []struct {
			name       string
			input      SecuritySignal
			attackType string
			riskLevel  string
		}{
			{
				name: "sql injection",
				input: SecuritySignal{
					Path:        "/api/v1/admin/member/list?id=1 UNION SELECT password FROM admin_user",
					RequestBody: "name=' OR 1=1 --",
				},
				attackType: "sql_injection_probe",
				riskLevel:  "high",
			},
			{
				name: "xss",
				input: SecuritySignal{
					Path:        "/api/v1/admin/cms/article/edit",
					RequestBody: "<script>alert(1)</script>",
				},
				attackType: "xss_probe",
				riskLevel:  "medium",
			},
			{
				name: "path traversal",
				input: SecuritySignal{
					Path: "/api/v1/admin/attachment/sign-url?path=../../etc/passwd",
				},
				attackType: "path_traversal_probe",
				riskLevel:  "high",
			},
		}

		for _, tc := range cases {
			event, ok := classifySecuritySignal(tc.input)
			t.Assert(ok, true)
			t.Assert(event.AttackType, tc.attackType)
			t.Assert(event.RiskLevel, tc.riskLevel)
		}
	})
}

func TestSecurityBlockedIpDecision(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		decision := buildSecurityDenyDecision("10.1.2.3", "blocked by rule")
		t.Assert(decision.Decision, RuleDecisionDeny)
		t.Assert(decision.Reason, "blocked by rule")
		t.Assert(decision.Context["ip"], "10.1.2.3")
	})
}

func TestSecurityRuleInputIncludesClassifierContext(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		input, classified := buildSecurityRuleInput(SecuritySignal{
			TenantId:    "default",
			SignalType:  "security.request",
			SourceIp:    "10.1.2.3",
			Path:        "/api/v1/admin/member/list?id=1 UNION SELECT password FROM admin_user",
			Method:      "GET",
			UserAgent:   "curl",
			RequestBody: "name=' OR 1=1 --",
		})

		t.Assert(classified, true)
		t.Assert(input.TenantId, "default")
		t.Assert(input.EventType, "security.request")
		t.Assert(input.IP, "10.1.2.3")
		t.Assert(input.RiskScore, int64(90))
		t.Assert(input.Context["attackType"], "sql_injection_probe")
		t.Assert(input.Context["riskLevel"], "high")
	})
}

func TestActiveIpBlockQueryDoesNotEmbedLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := strings.ToLower(activeIpBlockQuery())

		t.Assert(strings.Contains(query, "limit"), false)
	})
}

func TestActiveAccountLockQueryUsesSequentialPlaceholders(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := strings.ToLower(activeAccountLockQuery())

		t.Assert(strings.Contains(query, "limit"), false)
		t.Assert(strings.Count(query, "$2"), 1)
		t.Assert(strings.Count(query, "$3"), 1)
		t.Assert(strings.Count(query, "$4"), 1)
		t.Assert(strings.Count(query, "$5"), 1)
	})
}

func TestSecuritySignalWindowCountQueryUsesSequentialPlaceholders(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := securitySignalWindowCountQuery()

		t.Assert(strings.Count(query, "$3"), 1)
		t.Assert(strings.Count(query, "$4"), 1)
		t.Assert(strings.Count(query, "$5"), 1)
		t.Assert(strings.Count(query, "$6"), 1)
		t.Assert(strings.Count(query, "$7"), 1)
		t.Assert(strings.Count(query, "$8"), 1)
		t.Assert(strings.Count(query, "$9"), 1)
	})
}

func TestNormalizeSecurityLookupErrorTreatsNoRowsAsMiss(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(normalizeSecurityLookupError(nil))
		t.AssertNil(normalizeSecurityLookupError(sql.ErrNoRows))
		t.AssertNil(normalizeSecurityLookupError(fmt.Errorf("scan failed: %w", sql.ErrNoRows)))

		err := errors.New("database unavailable")
		t.Assert(normalizeSecurityLookupError(err), err)
	})
}
