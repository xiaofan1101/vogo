package health

import (
	"context"
	"testing"
)

func TestCheck(t *testing.T) {
	res, err := Health.Check(context.Background(), nil)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if res == nil || res.Status != "ok" {
		t.Fatalf("Check() response = %#v", res)
	}
}
