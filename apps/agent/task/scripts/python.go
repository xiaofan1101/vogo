package scripts

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"sync"

	"vogo-agent-scriptspec"
)

// pythonFiles 是 scripts/python 下的脚本源码和同名的脚本说明（<名称>.py、<名称>.json），编译进程序。
//
//go:embed python
var pythonFiles embed.FS

type pythonScript struct {
	spec   Spec
	source []byte
}

var (
	pythonOnce    sync.Once
	pythonScripts map[string]pythonScript
)

// loadPython 读出编进程序的 Python 脚本。说明缺失、不合法或与脚本不成对时 panic：这是写代码时的错误，
// 测试会覆盖，构建出的程序不能带着它运行。
func loadPython() {
	pythonOnce.Do(func() {
		scripts, err := readPython()
		if err != nil {
			panic(err)
		}
		pythonScripts = scripts
	})
}

func readPython() (map[string]pythonScript, error) {
	entries, err := pythonFiles.ReadDir("python")
	if err != nil {
		return nil, err
	}
	sources := map[string][]byte{}
	specs := map[string][]byte{}
	for _, entry := range entries {
		if entry.IsDir() {
			return nil, fmt.Errorf("scripts/python must not contain directories: %s", entry.Name())
		}
		name := entry.Name()
		content, err := pythonFiles.ReadFile(path.Join("python", name))
		if err != nil {
			return nil, err
		}
		switch {
		case strings.HasSuffix(name, ".py"):
			sources[strings.TrimSuffix(name, ".py")] = content
		case strings.HasSuffix(name, ".json"):
			specs[strings.TrimSuffix(name, ".json")] = content
		default:
			return nil, fmt.Errorf("scripts/python only holds .py scripts and their .json descriptions: %s", name)
		}
	}
	result := make(map[string]pythonScript, len(sources))
	for name, source := range sources {
		raw, ok := specs[name]
		if !ok {
			return nil, fmt.Errorf("Python script %q has no description %s.json", name, name)
		}
		var spec Spec
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&spec); err != nil {
			return nil, fmt.Errorf("Python script %q description is invalid: %w", name, err)
		}
		if spec.Name != name {
			return nil, fmt.Errorf("Python script %q description names %q", name, spec.Name)
		}
		spec.Type, spec.Digest = TypePython, digest(source)
		if err := scriptspec.ValidateSpec(spec); err != nil {
			return nil, err
		}
		result[name] = pythonScript{spec: spec, source: source}
	}
	for name := range specs {
		if _, ok := sources[name]; !ok {
			return nil, fmt.Errorf("description %s.json has no Python script", name)
		}
	}
	return result, nil
}
