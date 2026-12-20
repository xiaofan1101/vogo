# GoFrame 内置 OpenAPI 对照

在迁移目录前，以 `d854cf4ef` 的运行时契约为基线，按正式路由调用 GoFrame v2.10.7。原始输出有 549 条路径、556 个操作、1288 个组件，旧工具有 1354 个组件。内置生成只收录实际使用的组件，类型别名会解析为真实类型。对照时展开引用，按方法和完整路径逐个比较。

| 检查项 | 发现和处理 |
| --- | --- |
| 路由与权限 | 严格路由与基线一一对应。用同一次启动的权限表快照和免检判定补全权限，未绑定的规则报错。 |
| 传输格式 | 将 Go 类型名规范为 OpenAPI 格式，按 JSON 标签处理字符串 ID、可空指针、数组、上传文件和任意 JSON。保留路径参数、直接响应、统一响应、认证与可选认证声明。 |
| 校验 | 依据绑定类型的标签补足正则、邮箱和逐元素校验。保留原契约显式上下界，不额外发布服务端 between 规则。 |
| 第一次补正 | 仍有 23 处操作不同，涉及按值返回的切片、空摘要省略、额外说明和 between。分别按真实返回类型、原有摘要和发布规则处理。 |
| 迁移前复测 | 556 个操作，差异 0，多余 0。迁移后按[映射表](2026-12-20-gf-gen-ctrl-mapping.md)检查新增、修改分支。 |

在 `apps/server` 运行 `python3 hack/tools/compare-contract/compare.py`。脚本读取同目录的压缩快照，检查路由、权限、约束、请求及响应。只在拆分前加 `--before-split`。快照仅供本次改造对照，不是运行时依赖。

## 迁移后复测

在 `apps/server` 下运行 `python3 hack/tools/compare-contract/compare.py`。基线 556 个操作，当前 600 个，未登记差异 0，多余路由 0。按[映射表](2026-12-20-gf-gen-ctrl-mapping.md)展开写路径后，核对了主键、参数、权限和响应。快照位于 [before.json.gz](../../../apps/server/hack/tools/compare-contract/before.json.gz)，核对脚本为 [compare.py](../../../apps/server/hack/tools/compare-contract/compare.py)。
