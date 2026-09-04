package monitor

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

func TestCronLogClearRequiresSelectedIDs(t *testing.T) {
	if err := g.Validator().Data(CronLogClearReq{}).Run(context.Background()); err == nil {
		t.Fatal("empty task log IDs must be rejected")
	}
}
