// Command prepare-template writes the only two public inputs to gf pack.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"vogo-task-agent/internal/config"
)

func main() {
	if len(os.Args) != 4 {
		fail("expected base config, public CA and staging directory")
	}
	base, err := os.ReadFile(os.Args[1])
	if err != nil {
		fail("cannot read Agent base configuration")
	}
	ca, err := os.ReadFile(os.Args[2])
	if err != nil {
		fail("cannot read Server root CA")
	}
	shared, root, err := config.PrepareTemplate(base, ca)
	if err != nil {
		fail(err.Error())
	}
	stage, err := filepath.Abs(os.Args[3])
	if err != nil {
		fail("cannot resolve staging directory")
	}
	// go -C 在 Agent 模块根下解析映射。测试和各平台编译只使用同一份临时生成文件。
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {
		"internal/packed/zz_build_pack_data.go": filepath.Join(stage, "zz_build_pack_data.go"),
	}})
	if err != nil {
		fail("cannot prepare Agent build overlay")
	}
	for path, data := range map[string][]byte{
		"manifest/config/config.yaml":  shared,
		"resource/certs/server-ca.crt": root,
		"overlay.json":                 overlay,
	} {
		target := filepath.Join(stage, path)
		if os.MkdirAll(filepath.Dir(target), 0700) != nil || os.WriteFile(target, data, 0600) != nil {
			fail("cannot stage shared Agent resources")
		}
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
