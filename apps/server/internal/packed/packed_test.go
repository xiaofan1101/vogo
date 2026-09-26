package packed

import (
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gres"
)

func TestEmbeddedProductFrontends(t *testing.T) {
	if os.Getenv("VOGO_VERIFY_PACKED_FRONTEND") != "1" {
		t.Skip("set VOGO_VERIFY_PACKED_FRONTEND=1 while the release resource is packed")
	}
	for _, product := range []struct{ name, base string }{{"admin", "/admin/"}, {"portal", "/"}} {
		t.Run(product.name, func(t *testing.T) {
			root := "resource/public/" + product.name
			indexPath := root + "/index.html"
			html := gres.GetContent(indexPath)
			if len(html) == 0 {
				t.Fatalf("GoFrame resource %q is missing or empty", indexPath)
			}
			assets := 0
			for _, match := range regexp.MustCompile(`(?:src|href)="([^"]+)"`).FindAllSubmatch(html, -1) {
				link, err := url.Parse(string(match[1]))
				if err != nil || link.IsAbs() || link.Host != "" || !strings.HasPrefix(link.Path, product.base) {
					continue
				}
				asset := path.Join(root, strings.TrimPrefix(link.Path, product.base))
				if len(gres.GetContent(asset)) == 0 {
					t.Fatalf("HTML references missing packed asset %q", asset)
				}
				assets++
			}
			if assets == 0 {
				t.Fatal("built entrypoint must reference product assets")
			}
		})
	}
}
