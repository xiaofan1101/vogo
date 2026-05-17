//go:build ignore

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"vogo/hack/contract"
)

func main() {
	root, err := findServerRoot()
	must(err)
	must(contract.WriteGenerated(root))
}

func findServerRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "internal", "cmd", "cmd.go")); err == nil {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("未找到 apps/server 项目根目录")
		}
		dir = parent
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
