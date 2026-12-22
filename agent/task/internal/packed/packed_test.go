package packed

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gres"
)

func TestEmbeddedAgentTemplate(t *testing.T) {
	stage := os.Getenv("VOGO_VERIFY_PACKED_AGENT")
	if stage == "" {
		t.Skip("run as part of the Agent release build")
	}
	expected := map[string]bool{"manifest/config/config.yaml": true, "resource/certs/server-ca.crt": true}
	for _, dir := range []string{"manifest", "resource"} {
		for _, file := range gres.ScanDirFile(dir, "*", true) {
			if marker := os.Getenv("VOGO_TEST_EXCLUDED_MARKER"); marker != "" && bytes.Contains(file.Content(), []byte(marker)) {
				t.Fatal("unexpected configuration marker in decoded resource")
			}
			name := strings.TrimPrefix(file.Name(), "/")
			if !expected[name] {
				t.Fatal("unexpected file in shared Agent resources")
			}
			content, err := os.ReadFile(filepath.Join(stage, name))
			if err != nil || len(content) == 0 || !bytes.Equal(content, file.Content()) {
				t.Fatal("embedded resources differ from the validated shared inputs")
			}
			delete(expected, name)
		}
	}
	if len(expected) > 0 {
		t.Fatal("missing public Agent resources")
	}
}
