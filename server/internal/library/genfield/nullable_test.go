package genfield

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/library/fieldpolicy"
)

func TestNullableUpdateDistinguishesExplicitNullAndOmittedFields(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindHandler("POST:/edit", func(r *ghttp.Request) {
		ctx := r.GetCtx()
		if r.Header.Get("X-Read-Only") == "yes" {
			ctx = fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:user.realName:readonly"}), "system:user")
		}
		switch UpdateNullable[string](ctx, "system:user", "realName", nil) {
		case gdb.Raw("NULL"):
			r.Response.Write("clear")
		case nil:
			r.Response.Write("omit")
		default:
			r.Response.Write("unexpected")
		}
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	client := http.Client{Timeout: 5 * time.Second}
	for _, c := range []struct{ body, readOnly, want string }{
		{`{}`, "", "omit"}, {`{"realName":null}`, "", "clear"}, {`{"realName":null}`, "yes", "omit"},
	} {
		req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/edit", server.GetListenedPort()), strings.NewReader(c.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Read-Only", c.readOnly)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || string(body) != c.want {
			t.Errorf("%+v: %s %v", c, body, err)
		}
	}
}
