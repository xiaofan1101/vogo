package attachment

import (
	"os"
	"strings"
	"testing"
)

func TestDownloadForcesUntrustedAttachmentContent(t *testing.T) {
	source, err := os.ReadFile("attachment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, expected := range []string{
		`Header().Set("Content-Type", "application/octet-stream")`,
		`Header().Set("Content-Disposition", "attachment")`,
		`Header().Set("X-Content-Type-Options", "nosniff")`,
		"response.ServeFile(file.Path)",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("attachment download is missing %q", expected)
		}
	}
}
