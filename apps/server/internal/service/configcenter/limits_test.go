package configcenter

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"vogo/internal/model"
)

// 灰度规则按规范化后的 JSON 字节数限制：重复项先去掉再计算，真正超出的规则在进入发布事务前被拒绝。
func TestGrayRuleIsLimitedAfterNormalization(t *testing.T) {
	ips := make([]string, 0, 400)
	for i := 0; i < 400; i++ {
		ips = append(ips, fmt.Sprintf("10.0.%d.%d", i/250, i%250))
	}
	_, _, err := ConfigCenter().Publish(context.Background(), model.ConfigCenterPublishInput{
		NamespaceId: 1, Title: "gray", ReleaseType: "gray", GrayRule: model.ConfigCenterGrayRule{IPs: ips},
	})
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("灰度规则不能超过 %d KiB", configGrayRuleMaxBytes>>10)) {
		t.Fatalf("a gray rule over %d bytes must be rejected, got %v", configGrayRuleMaxBytes, err)
	}

	repeated := make([]string, 0, 1000)
	for i := 0; i < 1000; i++ {
		repeated = append(repeated, " 10.0.0.1 ")
	}
	rule, err := normalizeGrayRule(model.ConfigCenterGrayRule{IPs: repeated, Labels: map[string][]string{" region ": {"b", "a", "b", ""}}})
	if err != nil {
		t.Fatalf("duplicates must be removed before the size check: %v", err)
	}
	if strings.Join(rule.IPs, ",") != "10.0.0.1" || strings.Join(rule.Labels["region"], ",") != "a,b" {
		t.Fatalf("unexpected normalized rule %+v", rule)
	}
}

// 发布标题、发布说明和审批意见在进入事务前按字符数检查。
func TestReleaseTextLimitsAreCheckedBeforeTheTransaction(t *testing.T) {
	ctx := context.Background()
	longComment := strings.Repeat("说", configReleaseCommentMaxChars+1)
	cases := map[string]error{
		"发布标题": func() error {
			_, _, err := ConfigCenter().Publish(ctx, model.ConfigCenterPublishInput{NamespaceId: 1, Title: strings.Repeat("标", configReleaseTitleMaxChars+1)})
			return err
		}(),
		"发布说明": func() error {
			_, _, err := ConfigCenter().Rollback(ctx, model.ConfigCenterRollbackInput{ReleaseId: 1, Comment: longComment})
			return err
		}(),
		"审批意见": ConfigCenter().Review(ctx, model.ConfigCenterReviewInput{ReleaseId: 1, Comment: longComment}),
	}
	for field, err := range cases {
		if err == nil || !strings.Contains(err.Error(), field+"不能超过") {
			t.Errorf("an overlong %s must be rejected, got %v", field, err)
		}
	}
}
