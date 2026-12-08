package bizfixture

import (
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

func UseRetiredFileConfig(t *testing.T) {
	t.Helper()
	adapter, err := gcfg.NewAdapterContent(`{"tenant":{"mode":"saas"},"upload":{"driver":"retired-driver","s3":{"bucket":"upload-bucket","secretKey":"test-only"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}
