package sqlrecord

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// DirEnv 指定采集文件写到哪个目录；不设就不采集。
const DirEnv = "VOGO_SQLPERF_RECORD_DIR"

const (
	modulePrefix   = "vogo/internal/"
	maxStackFrames = 512 // 经过 GoFrame 中间件的调用栈很深，太短会丢掉最外层的入口和测试函数
	maxArgLength   = 2048
	// testHelperPrefix 下是测试辅助包（夹具、测试库）：它们发的语句和测试文件里发的一样算测试语句。
	testHelperPrefix = "vogo/internal/test/"
)

// 这些包里的帧不算业务函数：驱动包装、生成的 dao/model、测试辅助包。
var nonBusinessPrefixes = []string{
	"vogo/internal/library/pgmodel.",
	"vogo/internal/library/sqlobserve.",
	"vogo/internal/dao",
	"vogo/internal/model/",
	testHelperPrefix,
}

var (
	closureSuffix  = regexp.MustCompile(`(\.func\d+|\.gowrap\d+)+(\.\d+)*$`)
	genericSuffix  = regexp.MustCompile(`\[[^\]]*\]`)
	testFuncSuffix = regexp.MustCompile(`\.(Test[A-Za-z0-9_]*)`)
)

// Recorder 在内存里按形状去重，测试进程结束时写一个文件。
type Recorder struct {
	dir    string
	mu     sync.Mutex
	shapes map[string]*Shape
}

func NewRecorder(dir string) *Recorder {
	return &Recorder{dir: dir, shapes: make(map[string]*Shape)}
}

// Observe 记下一条语句。签名和 sqlobserve.Observer 相同。采集出错（例如参数的 String 方法 panic）只丢这一条，不影响测试。
func (r *Recorder) Observe(_ context.Context, sql string, args []any) {
	defer func() { _ = recover() }()
	key := Normalize(sql)
	if isTransactionControl(key) {
		return
	}
	caller, entry, test := stackOrigin()
	r.mu.Lock()
	defer r.mu.Unlock()
	shape := r.shapes[key]
	if shape == nil {
		shape = &Shape{Key: key, SQL: sql}
		r.shapes[key] = shape
	}
	if len(shape.Samples) < maxSamples {
		shape.Samples = append(shape.Samples, convertArgs(args))
	}
	delta := &Shape{Tests: countOf(test)}
	if caller == "" {
		delta.FixtureCount = 1
	} else {
		delta.AppCount = 1
		delta.Callers = countOf(caller)
		delta.Entries = countOf(entry)
	}
	shape.Merge(delta)
}

// Flush 把采集结果写成 dir/<测试程序名>-<进程号>.json。
func (r *Recorder) Flush() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.shapes) == 0 {
		return nil
	}
	list := make([]*Shape, 0, len(r.shapes))
	for _, shape := range r.shapes {
		list = append(list, shape)
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(r.dir, 0o755); err != nil {
		return err
	}
	name := fmt.Sprintf("%s-%d.json", strings.TrimSuffix(filepath.Base(os.Args[0]), ".test"), os.Getpid())
	return os.WriteFile(filepath.Join(r.dir, name), data, 0o644)
}

func isTransactionControl(key string) bool {
	upper := strings.ToUpper(key)
	for _, prefix := range []string{"BEGIN", "START TRANSACTION", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

func countOf(name string) map[string]int {
	if name == "" {
		return nil
	}
	return map[string]int{name: 1}
}

// stackOrigin 找发出语句的业务函数（最内层）、功能入口（最外层）和所在测试。
func stackOrigin() (caller, entry, test string) {
	pcs := make([]uintptr, maxStackFrames)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	var list []runtime.Frame
	for {
		frame, more := frames.Next()
		list = append(list, frame)
		if !more {
			return originOf(list)
		}
	}
}

// originOf 从最内层往外看：最先遇到的本项目帧若在测试文件或测试辅助包里，这条语句是测试自己发的（比如测试写在
// 租户事务回调里的查询），不算业务语句，即使外层还有业务函数；否则它就是发出语句的业务函数。
func originOf(frames []runtime.Frame) (caller, entry, test string) {
	decided, fromTest := false, false
	for _, frame := range frames {
		switch {
		case strings.HasSuffix(frame.File, "_test.go"):
			if match := testFuncSuffix.FindStringSubmatch(frame.Function); match != nil {
				test = packageName(frame.Function) + "." + match[1]
			}
			if !decided {
				decided, fromTest = true, true
			}
		case strings.HasPrefix(frame.Function, testHelperPrefix):
			if !decided {
				decided, fromTest = true, true
			}
		case isBusinessFrame(frame.Function) && !fromTest:
			name := FunctionName(frame.Function)
			if !decided {
				decided, caller = true, name
			}
			if !isEntryWrapper(frame.Function) {
				entry = name
			}
		}
	}
	if entry == "" {
		entry = caller // 只由中间件发出的语句（例如操作日志），入口就是中间件自己
	}
	return caller, entry, test
}

// entryWrappers 是 HTTP 请求外面包的路由和中间件：功能入口取它们里面最外层的函数（控制器），不取包装本身。
// 中间件自己发的语句照样算业务语句。
var entryWrappers = []string{"vogo/internal/router", "vogo/internal/middleware."}

func isEntryWrapper(function string) bool {
	for _, prefix := range entryWrappers {
		if strings.HasPrefix(function, prefix) {
			return true
		}
	}
	return false
}

func isBusinessFrame(function string) bool {
	if !strings.HasPrefix(function, modulePrefix) {
		return false
	}
	for _, prefix := range nonBusinessPrefixes {
		if strings.HasPrefix(function, prefix) {
			return false
		}
	}
	return true
}

// FunctionName 把运行时的函数名归一成「包路径.类型.方法」：去掉闭包后缀、泛型参数和指针接收者的括号，
// 静态扫描源码得到的名字也用同样的写法，两边才能对上。
func FunctionName(function string) string {
	name := closureSuffix.ReplaceAllString(function, "")
	name = genericSuffix.ReplaceAllString(name, "")
	return strings.NewReplacer("(*", "", ")", "").Replace(name)
}

func packageName(function string) string {
	slash := strings.LastIndex(function, "/")
	dot := strings.Index(function[slash+1:], ".")
	if dot < 0 {
		return function
	}
	return function[:slash+1+dot]
}

func convertArgs(args []any) []Arg {
	out := make([]Arg, len(args))
	for i, arg := range args {
		out[i] = convertArg(arg)
	}
	return out
}

func convertArg(value any) Arg {
	switch v := value.(type) {
	case nil:
		return Arg{Kind: "null"}
	case string:
		return Arg{Kind: "str", Value: truncate(v)}
	case []byte:
		if utf8.Valid(v) {
			return Arg{Kind: "str", Value: truncate(string(v))}
		}
		return Arg{Kind: "bytes", Value: strconv.Itoa(len(v))}
	case bool:
		return Arg{Kind: "bool", Value: strconv.FormatBool(v)}
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return Arg{Kind: "int", Value: fmt.Sprint(v)}
	case float32, float64:
		return Arg{Kind: "float", Value: fmt.Sprint(v)}
	case time.Time:
		return Arg{Kind: "time", Value: v.Format(time.RFC3339Nano)}
	case interface{ Layout(layout string) string }: // gtime.Time
		return Arg{Kind: "time", Value: v.Layout(time.RFC3339Nano)}
	case fmt.Stringer:
		return Arg{Kind: "str", Value: truncate(v.String())}
	default:
		if raw, err := json.Marshal(v); err == nil {
			return Arg{Kind: "str", Value: truncate(string(raw))}
		}
		return Arg{Kind: "other", Value: truncate(fmt.Sprint(v))}
	}
}

func truncate(s string) string {
	if len(s) <= maxArgLength {
		return s
	}
	cut := maxArgLength
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
