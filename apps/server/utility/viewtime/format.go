package viewtime

import (
	"time"

	"github.com/gogf/gf/v2/os/gtime"
)

func Format(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Time.UTC().Format(time.RFC3339)
}
