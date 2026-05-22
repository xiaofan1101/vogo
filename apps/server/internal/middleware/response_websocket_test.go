package middleware

import (
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"
)

func TestResponseHandlerSkipsWebSocketUpgrade(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		req := &ghttp.Request{
			Request: &http.Request{
				Header: http.Header{"Upgrade": []string{"websocket"}},
			},
		}

		t.Assert(isWebSocketUpgrade(req), true)
	})
}
