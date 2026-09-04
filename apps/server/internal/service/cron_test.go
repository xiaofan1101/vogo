package service

import (
	"context"
	"testing"
)

func TestClearCronLogsRejectsEmptyIDs(t *testing.T) {
	if err := Cron().ClearLogs(context.Background(), nil); err == nil {
		t.Fatal("empty task log IDs must not clear all tenant logs")
	}
}
