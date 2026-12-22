package packed

import (
	"bytes"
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
	for _, dir := range []string{"manifest", "config", "deploy"} {
		if gres.Contains(dir) || len(gres.ScanDirFile(dir, "*", true)) > 0 {
			t.Fatalf("Server 配置目录 %q 不得进入资源包", dir)
		}
	}
	for _, file := range gres.ScanDirFile("resource", "*", true) {
		if marker := os.Getenv("VOGO_TEST_EXCLUDED_MARKER"); marker != "" && bytes.Contains(file.Content(), []byte(marker)) {
			t.Fatal("unexpected configuration marker in decoded resource")
		}
		name := strings.TrimPrefix(file.Name(), "/")
		if !strings.HasPrefix(name, "resource/public/admin/") && !strings.HasPrefix(name, "resource/public/portal/") {
			t.Fatalf("非前端资源 %q 不得进入资源包", name)
		}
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
