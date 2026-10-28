package monitor

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"
)

// 定时任务表单的长度限制与数据库列一致，超长时提示具体字段，而不是写库失败返回系统内部错误。
func TestCronEditRejectsValuesLongerThanTheColumns(t *testing.T) {
	ctx := context.Background()
	long := func(n int) string { return strings.Repeat("字", n) }
	valid := CronEditReq{Name: "任务", GroupName: "default", InvokeTarget: "demo", CronExpression: "0 * * * * *", MisfirePolicy: 1, Status: 1}
	for name, mutate := range map[string]func(*CronEditReq){
		"name":            func(r *CronEditReq) { r.Name = long(129) },
		"group name":      func(r *CronEditReq) { r.GroupName = long(65) },
		"invoke target":   func(r *CronEditReq) { r.InvokeTarget = long(513) },
		"cron expression": func(r *CronEditReq) { r.CronExpression = long(65) },
	} {
		req := valid
		mutate(&req)
		if err := gvalid.New().Data(req).Run(ctx); err == nil {
			t.Errorf("%s longer than its column must be rejected", name)
		}
	}
	atLimit := CronEditReq{Name: long(128), GroupName: long(64), InvokeTarget: long(512), CronExpression: long(64), MisfirePolicy: 1, Status: 1}
	if err := gvalid.New().Data(atLimit).Run(ctx); err != nil {
		t.Errorf("values at the column limit must be accepted, got %v", err)
	}
}
