package jobcenter

import (
	"context"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"
	"strconv"
	"strings"
	"vogo/internal/fieldpolicy"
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
}
