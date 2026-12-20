package inbox

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
)

// inboxStreamHeartbeat 是收件箱推送的心跳间隔，每次心跳都复核一次会话。
const inboxStreamHeartbeat = 25 * time.Second

// serveInboxStream 持续推送收件箱变化，直到客户端断开或心跳复核发现会话失效（返回该错误，连接随之结束）。
func serveInboxStream(ctx context.Context, r *ghttp.Request, events <-chan struct{}, interval time.Duration, validate func(context.Context) error) error {
	r.Response.Header().Set("Content-Type", "text/event-stream")
	r.Response.Header().Set("Cache-Control", "no-cache")
	r.Response.Header().Set("Connection", "keep-alive")
	r.Response.Header().Set("X-Accel-Buffering", "no")
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	r.Response.Write("event: ready\ndata: {}\n\n")
	r.Response.Flush()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-events:
			r.Response.Write("event: inbox\ndata: {}\n\n")
			r.Response.Flush()
		case <-heartbeat.C:
			if err := validate(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			r.Response.Write(": heartbeat\n\n")
			r.Response.Flush()
		}
	}
}
