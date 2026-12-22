package repocheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestPostgresNamespaceIsNotPassedToGoFrameModelSchema(t *testing.T) {
	forbiddenCall := regexp.MustCompile(`\.\s*Schema\(`)

	err := filepath.WalkDir("../..", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if forbiddenCall.Match(content) {
			t.Errorf("%s uses GoFrame Model.Schema; PostgreSQL namespaces must use schema-qualified tables instead", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
