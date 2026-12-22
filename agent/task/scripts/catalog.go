// Package scripts 是编译进 Task Agent 程序的内置脚本：Python 脚本（scripts/python，用 embed 编进程序）和
// Go 脚本（scripts/gotask，在 init 里登记的函数）。Agent 只运行这里的脚本，不从磁盘或网络加载任何代码；
// Server 只能按名称和参数启动它们（见 docs/vogo/design/2026-12-12-agent-builtin-scripts.md）。
package scripts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"sync"

	"vogo-agent-scriptspec"
)

// 脚本说明和参数校验与 Server 共用（vogo-agent-scriptspec）。
const (
	TypePython   = scriptspec.TypePython
	TypeGo       = scriptspec.TypeGo
	ParamString  = scriptspec.ParamString
	ParamInteger = scriptspec.ParamInteger
	ParamNumber  = scriptspec.ParamNumber
	ParamBoolean = scriptspec.ParamBoolean
)

type (
	Spec  = scriptspec.Spec
	Param = scriptspec.Param
)

// ValidateParams 按脚本说明校验参数，见 scriptspec.ValidateParams。
var ValidateParams = scriptspec.ValidateParams

// GoInput 是交给 Go 脚本的一次执行：参数已按脚本说明校验；WorkDir 跑完会删除，StateDir 跨次保留。
// 脚本的输出写到 Stdout、Stderr，Agent 会遮掉其中的加密参数值后再记日志。
type GoInput struct {
	Params     map[string]any
	WorkDir    string
	StateDir   string
	ShardIndex int
	ShardTotal int
	Stdout     io.Writer
	Stderr     io.Writer
}

// GoFunc 是一个 Go 脚本。返回错误表示执行失败。
type GoFunc func(ctx context.Context, input GoInput) error

type goScript struct {
	spec Spec
	run  GoFunc
}

var (
	mu        sync.RWMutex
	goScripts = map[string]goScript{}
)

// RegisterGo 登记一个 Go 脚本，在 scripts/gotask 的 init 里调用。说明不合法或重名时直接 panic：这是写代码时的错误，
// 构建出的程序不能带着它运行。
func RegisterGo(spec Spec, run GoFunc) {
	spec.Type = TypeGo
	spec.Digest = ""
	if run == nil {
		panic(fmt.Sprintf("Go script %q has no function", spec.Name))
	}
	if err := scriptspec.ValidateSpec(spec); err != nil {
		panic(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if _, exists := goScripts[spec.Name]; exists {
		panic(fmt.Sprintf("Go script %q is registered twice", spec.Name))
	}
	goScripts[spec.Name] = goScript{spec: spec, run: run}
}

// Go 返回登记的 Go 脚本。
func Go(name string) (GoFunc, Spec, bool) {
	mu.RLock()
	defer mu.RUnlock()
	script, ok := goScripts[name]
	return script.run, script.spec, ok
}

// Python 返回编进程序的 Python 脚本源码和说明。
func Python(name string) ([]byte, Spec, bool) {
	loadPython()
	script, ok := pythonScripts[name]
	if !ok {
		return nil, Spec{}, false
	}
	return append([]byte(nil), script.source...), script.spec, true
}

// Catalog 返回全部内置脚本的说明，按类型、名称排序；Agent 注册时报给 Server。
func Catalog() []Spec {
	loadPython()
	mu.RLock()
	defer mu.RUnlock()
	result := make([]Spec, 0, len(pythonScripts)+len(goScripts))
	for _, script := range pythonScripts {
		result = append(result, script.spec)
	}
	for _, script := range goScripts {
		result = append(result, script.spec)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Type != result[j].Type {
			return result[i].Type < result[j].Type
		}
		return result[i].Name < result[j].Name
	})
	return result
}

// Lookup 按类型和名称取脚本说明。
func Lookup(scriptType, name string) (Spec, bool) {
	switch scriptType {
	case TypePython:
		_, spec, ok := Python(name)
		return spec, ok
	case TypeGo:
		_, spec, ok := Go(name)
		return spec, ok
	default:
		return Spec{}, false
	}
}

func digest(source []byte) string {
	sum := sha256.Sum256(source)
	return hex.EncodeToString(sum[:])
}
