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

// 发布包只带所选环境的那一份 Server 配置：打进去的 manifest/config/config.yaml 必须和这份文件逐字节相同，
// manifest 下也不能有别的文件（例如其他环境的配置）。
func TestEmbeddedServerConfig(t *testing.T) {
	source := os.Getenv("VOGO_VERIFY_PACKED_CONFIG")
	if source == "" {
		t.Skip("set VOGO_VERIFY_PACKED_CONFIG to the environment config while the release resource is packed")
	}
	want, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	const packedConfig = "manifest/config/config.yaml"
	if got := gres.GetContent(packedConfig); len(got) == 0 || string(got) != string(want) {
		t.Fatalf("packed %s must equal %s", packedConfig, source)
	}
	for _, file := range gres.ScanDir("manifest", "*", true) {
		if name := strings.TrimPrefix(file.Name(), "/"); !file.FileInfo().IsDir() && name != packedConfig {
			t.Errorf("unexpected packed manifest file %q", name)
		}
	}
}
