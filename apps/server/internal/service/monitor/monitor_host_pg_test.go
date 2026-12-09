package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

// 宿主机采样是全站的：一次采集只往全局表 public.monitor_host_sample 写一条样本，不按租户逐个采集、逐个写。
// 防的是按租户扇出，租户越多同一台服务器同一时刻的样本就越多，趋势图按实例汇总时被重复计算。
func TestHostSamplesAreGlobalAndCollectedOncePerRunPostgres(t *testing.T) {
	// 除平台租户外再建两个启用的租户：按租户扇出时会写出三条。
	pgtest.NewTenant(t)
	pgtest.NewTenant(t)
	since := time.Now().UTC().Truncate(time.Microsecond)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.monitor_host_sample WHERE sampled_at >= $1", since); err != nil {
			t.Errorf("cleanup host samples: %v", err)
		}
	})

	if err := Monitor().CollectHostSamples(context.Background()); err != nil {
		t.Fatal(err)
	}
	samples, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM public.monitor_host_sample WHERE sampled_at >= $1", since)
	if err != nil {
		t.Fatal(err)
	}
	if samples.Int() != 1 {
		t.Fatalf("one collection run wrote %d host samples, want exactly one global sample", samples.Int())
	}
}
