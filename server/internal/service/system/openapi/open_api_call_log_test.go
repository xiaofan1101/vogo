package openapi

import (
	"context"
	"testing"
	"time"
)

// 停服时缓冲里的记录要写完，写库用的上下文不能是已经取消的那个：否则最后一批、正在写的那批都会丢。
func TestCallLogWriterWritesTheBufferOnShutdown(t *testing.T) {
	const records = callLogBatchSize + 7
	written := 0
	var writer *CallLogWriter
	writer = newCallLogWriter(records, func(ctx context.Context, batch []CallRecord) error {
		writer.stop() // 写这一批的时候停服
		if err := ctx.Err(); err != nil {
			t.Errorf("a batch was written with a cancelled context: %v", err)
		}
		written += len(batch)
		return nil
	})
	for range records {
		if !writer.Record(CallRecord{TenantId: "t", ApiCode: OpenAPIJobTrigger}) {
			t.Fatal("the buffer must have room for every record")
		}
	}
	writer.Start(context.Background())
	writer.Shutdown(context.Background())
	if written != records {
		t.Errorf("written = %d, want all %d buffered records", written, records)
	}
}

// 没有启动写入协程的进程（只跑子命令、启动中途失败）停服时不等待。
func TestCallLogWriterShutdownWithoutStartReturns(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		newCallLogWriter(1, writeCallBatch).Shutdown(context.Background())
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Shutdown blocked although the writer never started")
	}
}
