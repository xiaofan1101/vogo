package config

import (
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

func TestClientQueryJSONValidationUsesClientSafeCode(t *testing.T) {
	if _, err := parseClientLabels("{"); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("invalid labels must use parameter error code, got %v", err)
	}
	if _, err := parseClientNotifications("{"); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("invalid notifications must use parameter error code, got %v", err)
	}
}
