package contract

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type apiTypeDef struct {
	Ref     typeRef
	Expr    ast.Expr
	Imports map[string]string
}

type apiRegistry struct {
	modulePath string
	defs       map[string]*apiTypeDef
	metas      map[string]apiMeta
	cache      map[string]map[string]interface{}
}

func parseAPIRegistry(serverRoot string) (*apiRegistry, error) {
	modulePath, err := readModulePath(filepath.Join(serverRoot, "go.mod"))
	if err != nil {
		return nil, err
	}
	registry := &apiRegistry{
		modulePath: modulePath,
		defs:       make(map[string]*apiTypeDef),
		metas:      make(map[string]apiMeta),
		cache:      make(map[string]map[string]interface{}),
	}
	for _, dir := range []string{filepath.Join(serverRoot, "api", "admin"), filepath.Join(serverRoot, "api", "api")} {
		files, err := goFiles(dir)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				return nil, fmt.Errorf("parse API file %s: %w", file, err)
			}
			relDir, err := filepath.Rel(serverRoot, filepath.Dir(file))
			if err != nil {
				return nil, err
			}
			packagePath := modulePath + "/" + filepath.ToSlash(relDir)
			imports, err := astImports(parsed)
			if err != nil {
				return nil, fmt.Errorf("parse imports in %s: %w", file, err)
			}
			for _, decl := range parsed.Decls {
				genDecl, ok := decl.(*ast.GenDecl)
				if !ok || genDecl.Tok != token.TYPE {
					continue
				}
				for _, rawSpec := range genDecl.Specs {
					typeSpec, ok := rawSpec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					ref := typeRef{PackagePath: packagePath, Name: typeSpec.Name.Name}
					def := &apiTypeDef{Ref: ref, Expr: typeSpec.Type, Imports: imports}
					registry.defs[ref.key()] = def
					if meta, ok := apiMetaFromType(def); ok {
						registry.metas[ref.key()] = meta
					}
				}
			}
		}
	}
	return registry, nil
}

func readModulePath(goModPath string) (string, error) {
	raw, err := os.ReadFile(goModPath)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "module" {
			return fields[1], nil
		}
	}
	return "", fmt.Errorf("module directive not found in %s", goModPath)
}

func astImports(file *ast.File) (map[string]string, error) {
	result := make(map[string]string, len(file.Imports))
	for _, item := range file.Imports {
		importPath, err := strconv.Unquote(item.Path.Value)
		if err != nil {
			return nil, err
		}
		name := filepath.Base(importPath)
		if item.Name != nil {
			name = item.Name.Name
		}
		if name != "_" && name != "." {
			result[name] = importPath
		}
	}
	return result, nil
}

func apiMetaFromType(def *apiTypeDef) (apiMeta, bool) {
	structure, ok := def.Expr.(*ast.StructType)
	if !ok {
		return apiMeta{}, false
	}
	for _, field := range structure.Fields.List {
		if !isSelector(field.Type, "g", "Meta") || field.Tag == nil {
			continue
		}
		tag, ok := parseStructTag(field.Tag)
		if !ok || tag.Get("path") == "" || tag.Get("method") == "" {
			return apiMeta{}, false
		}
		return apiMeta{
			Ref: def.Ref, Path: tag.Get("path"), Method: strings.ToUpper(tag.Get("method")),
			Tag: tag.Get("tags"), Summary: tag.Get("summary"), Mime: tag.Get("mime"),
		}, true
	}
	return apiMeta{}, false
}

func parseStructTag(field *ast.BasicLit) (reflect.StructTag, bool) {
	if field == nil {
		return "", false
	}
	raw, err := strconv.Unquote(field.Value)
	if err != nil {
		return "", false
	}
	return reflect.StructTag(raw), true
}

func parseControllerMethods(dir string) (map[string]controllerMethod, error) {
	moduleRoot, modulePath, err := findModule(dir)
	if err != nil {
		return nil, err
	}
	files, err := goFiles(dir)
	if err != nil {
		return nil, err
	}
	typeToVar := make(map[string]string)
	parsedFiles := make(map[string]*ast.File, len(files))
	importsByFile := make(map[string]map[string]string, len(files))
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse controller file %s: %w", file, err)
		}
		imports, err := astImports(parsed)
		if err != nil {
			return nil, err
		}
		parsedFiles[file] = parsed
		importsByFile[file] = imports
		packageKey := filepath.Dir(file)
		for _, decl := range parsed.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.VAR {
				continue
			}
			for _, rawSpec := range genDecl.Specs {
				valueSpec, ok := rawSpec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range valueSpec.Names {
					if i >= len(valueSpec.Values) {
						continue
					}
					literal, ok := valueSpec.Values[i].(*ast.CompositeLit)
					if !ok {
						continue
					}
					controllerType, ok := literal.Type.(*ast.Ident)
					if ok {
						typeToVar[packageKey+":"+controllerType.Name] = name.Name
					}
				}
			}
		}
	}

	result := make(map[string]controllerMethod)
	for file, parsed := range parsedFiles {
		packageKey := filepath.Dir(file)
		relDir, err := filepath.Rel(moduleRoot, packageKey)
		if err != nil {
			return nil, err
		}
		currentPackage := modulePath + "/" + filepath.ToSlash(relDir)
		imports := importsByFile[file]
		for _, decl := range parsed.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok || function.Recv == nil || len(function.Recv.List) == 0 || function.Type.Params == nil {
				continue
			}
			receiver := receiverTypeName(function.Recv.List[0].Type)
			controllerVar := typeToVar[packageKey+":"+receiver]
			if controllerVar == "" {
				continue
			}
			params := expandedFieldTypes(function.Type.Params)
			if len(params) < 2 {
				continue
			}
			request, ok := apiTypeRef(params[1], currentPackage, imports)
			if !ok {
				continue
			}
			var response typeRef
			if function.Type.Results != nil {
				results := expandedFieldTypes(function.Type.Results)
				if len(results) > 0 {
					response, _ = apiTypeRef(results[0], currentPackage, imports)
				}
			}
			result[controllerVar+"."+function.Name.Name] = controllerMethod{Request: request, Response: response}
		}
	}
	return result, nil
}

func findModule(start string) (root, modulePath string, err error) {
	current, err := filepath.Abs(start)
	if err != nil {
		return "", "", err
	}
	for {
		goMod := filepath.Join(current, "go.mod")
		if pathExists(goMod) {
			modulePath, err := readModulePath(goMod)
			return current, modulePath, err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", "", fmt.Errorf("go.mod not found above %s", start)
		}
		current = parent
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func receiverTypeName(expr ast.Expr) string {
	if pointer, ok := expr.(*ast.StarExpr); ok {
		expr = pointer.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

func expandedFieldTypes(fields *ast.FieldList) []ast.Expr {
	if fields == nil {
		return nil
	}
	result := make([]ast.Expr, 0, len(fields.List))
	for _, field := range fields.List {
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			result = append(result, field.Type)
		}
	}
	return result
}

func apiTypeRef(expr ast.Expr, currentPackage string, imports map[string]string) (typeRef, bool) {
	for {
		switch item := expr.(type) {
		case *ast.StarExpr:
			expr = item.X
		case *ast.ParenExpr:
			expr = item.X
		default:
			goto resolved
		}
	}
resolved:
	switch item := expr.(type) {
	case *ast.Ident:
		return typeRef{PackagePath: currentPackage, Name: item.Name}, true
	case *ast.SelectorExpr:
		pkg, ok := item.X.(*ast.Ident)
		if !ok || imports[pkg.Name] == "" {
			return typeRef{}, false
		}
		return typeRef{PackagePath: imports[pkg.Name], Name: item.Sel.Name}, true
	default:
		return typeRef{}, false
	}
}

func (r *apiRegistry) componentName(ref typeRef) string {
	if ref.Name == "" || r.defs[ref.key()] == nil {
		return ""
	}
	prefix := r.modulePath + "/api/"
	packageName := strings.TrimPrefix(ref.PackagePath, prefix)
	if packageName == ref.PackagePath {
		packageName = ref.PackagePath
	}
	return strings.ReplaceAll(packageName, "/", ".") + "." + ref.Name
}

func (r *apiRegistry) schemas() map[string]interface{} {
	result := make(map[string]interface{}, len(r.defs))
	keys := make([]string, 0, len(r.defs))
	for key := range r.defs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		def := r.defs[key]
		result[r.componentName(def.Ref)] = r.buildSchema(def.Ref)
	}
	return result
}

func (r *apiRegistry) fields(ref typeRef) []schemaField {
	def := r.defs[ref.key()]
	if def == nil {
		return nil
	}
	return r.collectStructFields(def.Expr, def.Ref.PackagePath, def.Imports, make(map[string]bool))
}

func (r *apiRegistry) buildSchema(ref typeRef) map[string]interface{} {
	if cached := r.cache[ref.key()]; cached != nil {
		return cached
	}
	def := r.defs[ref.key()]
	if def == nil {
		return unsupportedSchema(ref.key())
	}
	// Seed the cache before recursion so self-referential API models terminate.
	r.cache[ref.key()] = map[string]interface{}{"type": "object"}
	schema := r.schemaForExpr(def.Expr, def.Ref.PackagePath, def.Imports)
	r.cache[ref.key()] = schema
	return schema
}

func (r *apiRegistry) schemaForExpr(expr ast.Expr, currentPackage string, imports map[string]string) map[string]interface{} {
	switch item := expr.(type) {
	case *ast.ParenExpr:
		return r.schemaForExpr(item.X, currentPackage, imports)
	case *ast.StarExpr:
		schema := cloneSchema(r.schemaForExpr(item.X, currentPackage, imports))
		if _, isRef := schema["$ref"]; isRef {
			schema = map[string]interface{}{"allOf": []interface{}{schema}}
		}
		schema["nullable"] = true
		return schema
	case *ast.StructType:
		fields := r.collectStructFields(item, currentPackage, imports, make(map[string]bool))
		properties := make(map[string]interface{}, len(fields))
		required := make([]string, 0)
		for _, field := range fields {
			properties[field.Name] = field.Schema
			if field.Required {
				required = append(required, field.Name)
			}
		}
		sort.Strings(required)
		schema := map[string]interface{}{"type": "object", "properties": properties}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema
	case *ast.ArrayType:
		return map[string]interface{}{"type": "array", "items": r.schemaForExpr(item.Elt, currentPackage, imports)}
	case *ast.MapType:
		var additionalProperties interface{} = r.schemaForExpr(item.Value, currentPackage, imports)
		if isArbitraryJSONType(item.Value) {
			additionalProperties = true
		}
		return map[string]interface{}{"type": "object", "additionalProperties": additionalProperties}
	case *ast.InterfaceType:
		return map[string]interface{}{"type": "object", "additionalProperties": true}
	case *ast.Ident:
		if schema, ok := builtinSchema(item.Name); ok {
			return schema
		}
		ref := typeRef{PackagePath: currentPackage, Name: item.Name}
		if r.defs[ref.key()] != nil {
			return map[string]interface{}{"$ref": "#/components/schemas/" + r.componentName(ref)}
		}
		return unsupportedSchema(ref.key())
	case *ast.SelectorExpr:
		pkg, ok := item.X.(*ast.Ident)
		if !ok {
			return unsupportedSchema("selector." + item.Sel.Name)
		}
		packagePath := imports[pkg.Name]
		switch {
		case strings.HasSuffix(packagePath, "/os/gtime") && item.Sel.Name == "Time":
			return map[string]interface{}{"type": "string", "format": "date-time"}
		case strings.HasSuffix(packagePath, "/net/ghttp") && item.Sel.Name == "UploadFile":
			return map[string]interface{}{"type": "string", "format": "binary"}
		case strings.HasSuffix(packagePath, "/encoding/gjson") && item.Sel.Name == "Json":
			return map[string]interface{}{"type": "object", "additionalProperties": true}
		}
		ref := typeRef{PackagePath: packagePath, Name: item.Sel.Name}
		if r.defs[ref.key()] != nil {
			return map[string]interface{}{"$ref": "#/components/schemas/" + r.componentName(ref)}
		}
		return unsupportedSchema(ref.key())
	default:
		return unsupportedSchema(fmt.Sprintf("%T", expr))
	}
}

func isArbitraryJSONType(expr ast.Expr) bool {
	switch item := expr.(type) {
	case *ast.ParenExpr:
		return isArbitraryJSONType(item.X)
	case *ast.Ident:
		return item.Name == "any"
	case *ast.InterfaceType:
		return item.Methods == nil || len(item.Methods.List) == 0
	default:
		return false
	}
}

func builtinSchema(name string) (map[string]interface{}, bool) {
	switch name {
	case "string":
		return map[string]interface{}{"type": "string"}, true
	case "bool":
		return map[string]interface{}{"type": "boolean"}, true
	case "int", "int8", "int16", "int32", "uint", "uint8", "uint16", "uint32", "byte", "rune":
		return map[string]interface{}{"type": "integer", "format": "int32"}, true
	case "int64", "uint64":
		return map[string]interface{}{"type": "integer", "format": "int64"}, true
	case "float32":
		return map[string]interface{}{"type": "number", "format": "float"}, true
	case "float64":
		return map[string]interface{}{"type": "number", "format": "double"}, true
	case "any", "interface{}":
		return map[string]interface{}{"type": "object", "additionalProperties": true}, true
	default:
		return nil, false
	}
}

func unsupportedSchema(goType string) map[string]interface{} {
	return map[string]interface{}{"type": "object", "additionalProperties": true, "x-go-type": goType}
}

func (r *apiRegistry) collectStructFields(expr ast.Expr, currentPackage string, imports map[string]string, visiting map[string]bool) []schemaField {
	switch item := expr.(type) {
	case *ast.ParenExpr:
		return r.collectStructFields(item.X, currentPackage, imports, visiting)
	case *ast.StarExpr:
		return r.collectStructFields(item.X, currentPackage, imports, visiting)
	case *ast.Ident, *ast.SelectorExpr:
		ref, ok := apiTypeRef(item, currentPackage, imports)
		if !ok || visiting[ref.key()] {
			return nil
		}
		def := r.defs[ref.key()]
		if def == nil {
			return nil
		}
		visiting[ref.key()] = true
		fields := r.collectStructFields(def.Expr, def.Ref.PackagePath, def.Imports, visiting)
		delete(visiting, ref.key())
		return fields
	case *ast.StructType:
		result := make([]schemaField, 0, len(item.Fields.List))
		for _, field := range item.Fields.List {
			if len(field.Names) == 0 {
				if isSelector(field.Type, "g", "Meta") {
					continue
				}
				result = append(result, r.collectStructFields(field.Type, currentPackage, imports, visiting)...)
				continue
			}
			tag, _ := parseStructTag(field.Tag)
			jsonTag := tag.Get("json")
			jsonParts := strings.Split(jsonTag, ",")
			if len(jsonParts) > 0 && jsonParts[0] == "-" {
				continue
			}
			for _, name := range field.Names {
				jsonName := lowerFirst(name.Name)
				if len(jsonParts) > 0 && jsonParts[0] != "" {
					jsonName = jsonParts[0]
				}
				schema := r.schemaForExpr(field.Type, currentPackage, imports)
				if hasTagOption(jsonParts, "string") {
					stringSchema := map[string]interface{}{"type": "string"}
					if nullable, ok := schema["nullable"].(bool); ok && nullable {
						stringSchema["nullable"] = true
					}
					schema = stringSchema
				}
				if tag.Get("type") == "file" {
					schema = map[string]interface{}{"type": "string", "format": "binary"}
				}
				applyFieldTags(schema, tag)
				result = append(result, schemaField{
					Name: jsonName, In: tag.Get("in"), Required: validationRequired(tag.Get("v")), Schema: schema,
				})
			}
		}
		return result
	default:
		return nil
	}
}

func lowerFirst(value string) string {
	if value == "" {
		return ""
	}
	return strings.ToLower(value[:1]) + value[1:]
}

func hasTagOption(parts []string, option string) bool {
	for _, item := range parts[1:] {
		if item == option {
			return true
		}
	}
	return false
}

func validationRequired(value string) bool {
	rules := strings.Split(strings.SplitN(value, "#", 2)[0], "|")
	for _, rule := range rules {
		if rule == "required" {
			return true
		}
	}
	return false
}

// applyFieldTags 把字段的说明、默认值和校验规则写进 schema。校验规则按 GoFrame 的写法：foreach 让紧跟它的下一条规则
// 逐个校验切片元素（bail、ci 这类开关不算规则），其余规则校验整个字段。所以 max-length:100|foreach|length:0,32 是
// 最多 100 条（maxItems）、每条 0～32 个字符（items 的 minLength、maxLength）。
func applyFieldTags(schema map[string]interface{}, tag reflect.StructTag) {
	if description := tag.Get("dc"); description != "" {
		schema["description"] = description
	}
	if value := tag.Get("d"); value != "" {
		schema["default"] = typedTagValue(value, schema)
	}
	validation := strings.SplitN(tag.Get("v"), "#", 2)[0]
	pendingForeach := false
	for _, rule := range strings.Split(validation, "|") {
		name, _, _ := strings.Cut(rule, ":")
		if validationFlags[name] {
			pendingForeach = pendingForeach || name == "foreach"
			continue
		}
		target := schema
		if pendingForeach {
			pendingForeach = false
			items, ok := schema["items"].(map[string]interface{})
			if schema["type"] != "array" || !ok || items["$ref"] != nil {
				continue
			}
			items = cloneSchema(items)
			schema["items"] = items
			target = items
		}
		applyValidationRule(target, rule)
	}
}

// validationFlags 是 GoFrame 校验标签里的开关，不是规则。
var validationFlags = map[string]bool{"foreach": true, "bail": true, "ci": true}

// applyValidationRule 把一条校验规则写进 schema。
func applyValidationRule(schema map[string]interface{}, rule string) {
	name, value, found := strings.Cut(rule, ":")
	if !found {
		if rule == "email" {
			schema["format"] = "email"
		}
		return
	}
	switch name {
	case "in":
		parts := strings.Split(value, ",")
		enum := make([]interface{}, 0, len(parts))
		for _, part := range parts {
			enum = append(enum, typedTagValue(part, schema))
		}
		schema["enum"] = enum
	case "min":
		schema["minimum"] = typedNumber(value)
	case "max":
		schema["maximum"] = typedNumber(value)
	case "length":
		parts := strings.SplitN(value, ",", 2)
		if len(parts) == 2 {
			applyLength(schema, parts[0], parts[1])
		}
	case "min-length":
		applyLength(schema, value, "")
	case "max-length":
		applyLength(schema, "", value)
	case "regex":
		schema["pattern"] = value
	}
}

func typedTagValue(value string, schema map[string]interface{}) interface{} {
	switch schema["type"] {
	case "integer":
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
			return parsed
		}
	case "number":
		if parsed, err := strconv.ParseFloat(value, 64); err == nil {
			return parsed
		}
	case "boolean":
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return value
}

func typedNumber(value string) interface{} {
	if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
		return parsed
	}
	if parsed, err := strconv.ParseFloat(value, 64); err == nil {
		return parsed
	}
	return value
}

func applyLength(schema map[string]interface{}, minValue, maxValue string) {
	minKey, maxKey := "minLength", "maxLength"
	if schema["type"] == "array" {
		minKey, maxKey = "minItems", "maxItems"
	}
	if minValue != "" {
		schema[minKey] = typedNumber(minValue)
	}
	if maxValue != "" {
		schema[maxKey] = typedNumber(maxValue)
	}
}

func isSelector(expr ast.Expr, packageName, typeName string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	return ok && pkg.Name == packageName && selector.Sel.Name == typeName
}
