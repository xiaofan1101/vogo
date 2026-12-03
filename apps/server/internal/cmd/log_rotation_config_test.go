package cmd

import (
	"path/filepath"
	"sort"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/util/gconv"
)

// loggerConfigNode 是配置里一个 glog 配置节点：顶层 logger、logger.<名称>（g.Log(名称)），
// 以及任意位置名为 logger 的节点（server.logger、database.logger 等框架组件的 logger）。
type loggerConfigNode struct {
	path   string
	config map[string]any
}

// collectLoggerNodes 找出所有 logger 配置节点。server.logPath 这类只给目录的写法，轮转配置来自同级的 logger 节点，
// 同级没有 logger 节点时返回一个空节点，让检查报出缺少轮转。
func collectLoggerNodes(prefix string, node map[string]any, nodes *[]loggerConfigNode) {
	for key, value := range node {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		child, isMap := value.(map[string]any)
		switch {
		case key == "logger" && isMap:
			*nodes = append(*nodes, loggerConfigNode{path: path, config: child})
			if prefix == "" {
				for name, named := range child {
					if namedConfig, ok := named.(map[string]any); ok {
						*nodes = append(*nodes, loggerConfigNode{path: path + "." + name, config: namedConfig})
					}
				}
			}
		case key == "logPath" && gconv.String(value) != "":
			logger, _ := node["logger"].(map[string]any)
			*nodes = append(*nodes, loggerConfigNode{path: path, config: mergeLogPath(logger, gconv.String(value))})
		case isMap:
			collectLoggerNodes(path, child, nodes)
		}
	}
}

func mergeLogPath(logger map[string]any, logPath string) map[string]any {
	merged := map[string]any{"path": logPath}
	for key, value := range logger {
		merged[key] = value
	}
	return merged
}

// 开发配置和两套部署模板里，每个写文件（path 非空）的 logger 都必须开启轮转：按大小或按时间切分、
// 限制备份数量和保留时长、压缩备份。按 glog 实际解析配置后的结果判断，写错单位（例如 30x）也会失败。
func TestLoggersWritingFilesRotate(t *testing.T) {
	sources := map[string][]byte{"manifest/config/config.yaml": nil}
	for _, name := range deployConfigTemplates {
		sources["deploy/"+name] = readDeployFile(t, name)
	}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var (
			config *gjson.Json
			err    error
		)
		if sources[name] == nil {
			config, err = gjson.Load(filepath.Join("..", "..", "manifest", "config", "config.yaml"))
		} else {
			config, err = gjson.LoadContent(sources[name])
		}
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		var nodes []loggerConfigNode
		collectLoggerNodes("", config.Map(), &nodes)
		fileLoggers := 0
		for _, node := range nodes {
			if gconv.String(node.config["path"]) == "" {
				continue
			}
			fileLoggers++
			assertLoggerRotates(t, name+" "+node.path, node.config)
		}
		// 开发配置写 ./logs，物理机模板写 /var/log/vogo；Docker 模板只输出到标准输出。
		if name != "deploy/config.example.yaml" && fileLoggers == 0 {
			t.Errorf("%s 应当至少有一个写文件的 logger", name)
		}
	}
}

func assertLoggerRotates(t *testing.T, label string, node map[string]any) {
	t.Helper()
	config := make(map[string]any, len(node))
	for key, value := range node {
		config[key] = value
	}
	// glog 设置目录时会创建它；换成临时目录，只检查解析后的轮转参数。
	config["path"] = t.TempDir()
	logger := glog.New()
	if err := logger.SetConfigWithMap(config); err != nil {
		t.Fatalf("%s: glog 无法解析配置: %v", label, err)
	}
	parsed := logger.GetConfig()
	if parsed.RotateSize <= 0 && parsed.RotateExpire <= 0 {
		t.Errorf("%s 写文件但没有开启轮转（rotateSize 或 rotateExpire）", label)
	}
	if parsed.RotateBackupLimit <= 0 || parsed.RotateBackupExpire <= 0 {
		t.Errorf("%s 必须同时限制备份数量 rotateBackupLimit 和保留时长 rotateBackupExpire，当前 %d、%s",
			label, parsed.RotateBackupLimit, parsed.RotateBackupExpire)
	}
	if parsed.RotateBackupCompress <= 0 {
		t.Errorf("%s 必须压缩轮转出的备份（rotateBackupCompress）", label)
	}
	if parsed.RotateCheckInterval <= 0 {
		t.Errorf("%s 的 rotateCheckInterval 必须大于 0", label)
	}
}
