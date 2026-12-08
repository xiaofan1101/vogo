package jobcenter

import (
	"context"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"
	"strconv"
	"strings"
	"vogo/internal/library/fieldpolicy"
)

func init() {
	fieldpolicy.RegisterRecordReader("job-center:job", func(ctx context.Context, tx gdb.TX, id string) (map[string]any, error) {
		value, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return nil, fieldpolicy.Denied()
		}
		output, err := JobCenter().JobDetail(ctx, value)
		if err != nil {
			return nil, err
		}
		result := map[string]any{}
		for key, value := range gconv.Map(output.JobSaveInput) {
			if key != "" {
				result[strings.ToLower(key[:1])+key[1:]] = value
			}
		}
		result["triggerType"] = output.ScheduleType
		return result, nil
	})
	// 字段守卫比对任务和告警规则的字段前，先做与写入时相同的数据范围检查（任务按归属部门，执行按执行快照，告警规则按所属任务）。
	fieldpolicy.RegisterRecordAccess("job-center:job", fieldpolicy.Int64RecordAccess(func(ctx context.Context, _ gdb.TX, id int64) error {
		_, err := ensureJobAccess(ctx, tenantIdFromContext(ctx), id)
		return err
	}))
	fieldpolicy.RegisterRecordAccess("job-center:execution", fieldpolicy.Int64RecordAccess(func(ctx context.Context, _ gdb.TX, id int64) error {
		_, err := JobCenter().executionWithAccess(ctx, id)
		return err
	}))
	fieldpolicy.RegisterRecordAccess("job-center:alert", fieldpolicy.Int64RecordAccess(func(ctx context.Context, _ gdb.TX, id int64) error {
		_, err := ensureAlertRuleAccess(ctx, id)
		return err
	}))
}
