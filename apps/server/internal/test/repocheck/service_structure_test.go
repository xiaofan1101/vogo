package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestGoFrameStructureDoesNotUseLogicLayer(t *testing.T) {
	serviceDir := currentTestDir(t)
	logicDir := filepath.Clean(filepath.Join(serviceDir, "..", "logic"))
	if _, err := os.Stat(logicDir); os.IsNotExist(err) {
		return
	} else if err != nil {
		t.Fatal(err)
	}
	t.Fatalf("禁止使用 internal/logic 分层，请迁移到 controller/service: %s", logicDir)
}

func TestServicesDoNotDependOnApiOrHttpContracts(t *testing.T) {
	serviceDir := currentTestDir(t)
	err := filepath.WalkDir(serviceDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filePath, nil, 0)
		if err != nil {
			return err
		}
		for _, item := range parsed.Imports {
			path, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				return err
			}
			if path == "vogo/api/admin" || path == "vogo/api/api" || strings.HasPrefix(path, "vogo/api/admin/") || strings.HasPrefix(path, "vogo/api/api/") {
				t.Errorf("service/%s 不能直接依赖 api Req/Res，controller 应负责转换: %s", relativeServicePath(serviceDir, filePath), path)
			}
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "RequestFromCtx" {
				return true
			}
			if ident, ok := selector.X.(*ast.Ident); ok && (ident.Name == "g" || ident.Name == "ghttp") {
				t.Errorf("service/%s 不能直接读取 HTTP Request，应使用 bizctx 或由 controller 传入", relativeServicePath(serviceDir, filePath))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func relativeServicePath(serviceDir, filePath string) string {
	path, err := filepath.Rel(serviceDir, filePath)
	if err != nil {
		return filePath
	}
	return path
}

// currentTestDir 返回 internal/service 的绝对路径。
func currentTestDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "service"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// startupLayers 是启动链路的包及其先后：cmd 负责启动编排并调 router 注册路由，router 再调子包 api、admin 注册公开接口和后台接口。
var startupLayers = map[string]int{"vogo/internal/cmd": 0, "vogo/internal/router": 1, "vogo/internal/router/api": 2, "vogo/internal/router/admin": 2}

func TestServicesHaveModuleOwnershipAndNoRootFacade(t *testing.T) {
	serviceDir := currentTestDir(t)
	entries, err := os.ReadDir(serviceDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			t.Errorf("service 根目录不得保留业务实现或旧入口转发: %s", entry.Name())
		}
	}
	internalDir := filepath.Dir(serviceDir)
	err = filepath.WalkDir(internalDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(internalDir, path)
		if err != nil {
			return err
		}
		component := strings.Split(filepath.ToSlash(relative), "/")[0]
		foundation := component == "library"
		for _, spec := range file.Imports {
			dependency, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if dependency == "vogo/internal/service" {
				t.Errorf("%s 仍依赖旧根 Service", relative)
			}
			if foundation && strings.HasPrefix(dependency, "vogo/internal/service/") {
				t.Errorf("library 组件 %s 不能反向依赖业务 Service %s", relative, dependency)
			}
			// 启动链路单向依赖 cmd → router → router/api、router/admin；业务、控制器、中间件等都不能引用这些包。
			if layer, ok := startupLayers[dependency]; ok {
				if own, isStartup := startupLayers["vogo/internal/"+component]; !isStartup || own >= layer {
					t.Errorf("%s 不能引用启动链路包 %s（只允许 cmd → router → router/api、router/admin）", relative, dependency)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// service/system 按子域分成子包（见 docs/vogo/development/backend-service-boundaries.md），根目录只放跨子包的契约测试和集成测试；
// 手写的业务代码放回根目录会重新长成一个大包。代码生成器按模块名写出的 generated_*.go 带 vogo:generated 标记，不在此限。
func TestSystemRootKeepsOnlyCrossPackageTests(t *testing.T) {
	systemDir := filepath.Join(currentTestDir(t), "system")
	entries, err := os.ReadDir(systemDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(systemDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(name, "generated_") && strings.Contains(string(source), "vogo:generated") {
			continue
		}
		t.Errorf("service/system 根目录不放业务代码，%s 应放进对应子包（找不到合适的子包时先提出新建子包）", name)
	}
}

// utility 只放通用工具（规则见 docs/vogo/development/backend.md）：根目录不放代码；子包除标准库和第三方库外，
// 只能依赖 inputerror、consts 和其他工具包，不能依赖数据层、业务 Service 或其他 internal 包。
func TestUtilityHoldsOnlyGeneralTools(t *testing.T) {
	utilityDir := filepath.Join(filepath.Dir(filepath.Dir(currentTestDir(t))), "utility")
	entries, err := os.ReadDir(utilityDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".go" {
			t.Errorf("utility 根目录不放代码，%s 应放进对应的工具子包", entry.Name())
		}
	}
	allowed := map[string]bool{"vogo/internal/library/inputerror": true, "vogo/internal/consts": true}
	err = filepath.WalkDir(utilityDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(utilityDir, path)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			dependency, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(dependency, "vogo/") || strings.HasPrefix(dependency, "vogo/utility/") || allowed[dependency] {
				continue
			}
			t.Errorf("工具包 utility/%s 不能依赖 %s；需要它的代码不算通用工具，应放进 internal 下对应的包", filepath.ToSlash(relative), dependency)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// 检查包内声明的类型，内置类型和外部包的限定类型不受影响。
func TestExportedServiceFunctionsExposeNamedResults(t *testing.T) {
	root := currentTestDir(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == "testdata" {
			return filepath.SkipDir
		}
		files, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		names := map[string]bool{}
		type result struct{ fun, name string }
		var results []result
		for _, entry := range files {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(path, entry.Name()), nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, decl := range f.Decls {
				switch node := decl.(type) {
				case *ast.GenDecl:
					if node.Tok == token.TYPE {
						for _, spec := range node.Specs {
							n := spec.(*ast.TypeSpec).Name
							if !n.IsExported() {
								names[n.Name] = true
							}
						}
					}
				case *ast.FuncDecl:
					if node.Recv != nil || !node.Name.IsExported() || node.Type.Results == nil {
						continue
					}
					for _, field := range node.Type.Results.List {
						typ := field.Type
						if ptr, ok := typ.(*ast.StarExpr); ok {
							typ = ptr.X
						}
						if id, ok := typ.(*ast.Ident); ok {
							results = append(results, result{node.Name.Name, id.Name})
						}
					}
				}
			}
		}
		for _, r := range results {
			if names[r.name] {
				t.Errorf("%s.%s 返回未导出类型 %s", path, r.fun, r.name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
