"""核对迁移映射及接口实际参数、权限、校验和响应，允许 Go 类型名变化。"""
import argparse
import gzip
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
SERVER = HERE.parents[2]
MAPPING = SERVER.parents[1] / "docs/vogo/design/2026-12-20-gf-gen-ctrl-mapping.md"


def operations(spec):
    schemas = spec["components"]["schemas"]

    def expand(item, stack=()):
        if isinstance(item, list):
            return [expand(v, stack) for v in item]
        if not isinstance(item, dict):
            return item
        obj = {k: expand(v, stack) for k, v in item.items() if k != "$ref"}
        if "$ref" in item:
            name = item["$ref"].split("/")[-1]
            if name in stack:
                return {"recursive": len(stack) - stack.index(name), **obj}
            obj = {**expand(schemas[name], (*stack, name)), **obj}
        if isinstance(obj.get("required"), list):
            obj["required"].sort()
        return obj

    for path, methods in spec["paths"].items():
        for method, op in methods.items():
            obj = expand(op)
            for key in ("operationId", "x-request-type", "x-response-type"):
                obj.pop(key)
            yield (method.upper(), path), obj


def difference(a, b, key=""):
    if isinstance(a, dict) and isinstance(b, dict):
        for name in sorted(a.keys() | b.keys()):
            if name not in a or name not in b:
                yield f"{key}.{name} {'新增' if name in b else '缺失'}"
            else:
                yield from difference(a[name], b[name], key + "." + name)
    elif isinstance(a, list) and isinstance(b, list) and len(a) == len(b):
        for i, (left, right) in enumerate(zip(a, b)):
            yield from difference(left, right, f"{key}[{i}]")
    elif type(a) != type(b) or a != b:
        yield f"{key} {str(a)[:100]} → {str(b)[:100]}"


def expected(old, path, action):
    result = json.loads(json.dumps(old))
    if not action:
        return result
    # D6 变更动作摘要和主键，其他字段、参数约束和响应须完全相同。
    code = result["x-permission"]
    if code.startswith("create="):
        result["x-permission"] = dict(pair.split("=") for pair in code.split("; "))[action]
    schema = result["requestBody"]["content"]["application/json"]["schema"]
    if action == "create":
        del schema["properties"]["id"]
    else:
        result["requestBody"]["required"] = True
        schema["required"] = sorted(set(schema.get("required", [])) | {"id"})
        id_field = schema["properties"]["id"]
        if path == "/api/v1/admin/platform/tenant/edit":
            id_field["description"] = "修改、重新开通时的原租户号"
        # 长度受限的是字符串主键，其余为 int64（包括 JSON 字符串编码）。
        if "maxLength" not in id_field:
            id_field["minimum"] = 1
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--before-split", action="store_true", help="拆分前仅核对生成方式和目录迁移")
    parser.add_argument("file", nargs="?", type=Path, default=SERVER / "internal/router/admin-openapi.json")
    args = parser.parse_args()
    with gzip.open(HERE / "before.json.gz") as src:
        old = dict(operations(json.load(src)))
    new = dict(operations(json.loads(args.file.read_text())))
    lines = MAPPING.read_text().splitlines()
    rows = [[cell.strip() for cell in line.strip("|").split("|")] for line in lines if line.startswith("| ")]
    routes = [(row[0], row[1]) for row in rows if row[1].startswith("/") and len(row) == 7]
    if len(routes) != len(old) or set(routes) != old.keys():
        raise SystemExit("映射表和基线不一致")
    changes = {row[1]: row[2].split(" , ") for row in rows if row[0] in ("1", "2")}
    errors = 0
    count = len(new)
    for (method, path), operation in old.items():
        paths = [path] if args.before_split or method != "POST" else changes.get(path, [path])
        for dest in paths:
            action = dest.split("/")[-1] if len(paths) == 2 else None
            left = expected(operation, path, action)
            right = new.pop((method, dest), {})
            if method == "POST" and path in changes and not args.before_split:
                left["summary"] = right.get("summary")
            diffs = list(difference(left, right))
            if diffs:
                print(method, dest, *diffs[:8], sep="  ")
                errors += 1
    for key in new:
        print("未登记的路由", *key)
    print(f"基线 {len(old)}，当前 {count}，差异 {errors}，多余 {len(new)}")
    return int(bool(errors or new))


if __name__ == "__main__":
    raise SystemExit(main())
