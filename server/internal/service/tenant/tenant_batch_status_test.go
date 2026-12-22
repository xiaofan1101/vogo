package tenant

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/model/entity"
)

func TestTenantBatchTransition(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for _, tc := range []struct {
		from, to int
		offset   int64
		valid    bool
	}{
		{1, 2, 1, true}, {2, 1, 1, true}, {1, 1, 1, false}, {2, 2, 1, false}, {3, 1, 1, false}, {4, 2, 1, false}, {1, 3, 1, false}, {2, 1, 0, false}, {1, 2, -1, false},
	} {
		row := entity.Tenant{Status: tc.from, ExpireAt: gtime.New(now.Add(time.Duration(tc.offset) * time.Second))}
		if got := canBatchSetStatus(row, tc.to, now); got != tc.valid {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}
