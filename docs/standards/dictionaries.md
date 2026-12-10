# 字典约定

新增或修改字典、内置字典、页面或代码生成器引用的字典编码时，按本页执行。

## 平台字典与租户字典

- 平台字典存放在平台租户 `default` 下，所有租户都能读取。
- 租户读取字典时，先找本租户的同编码字典，没有才用平台的。
- 租户建同编码字典就是覆盖平台字典：只影响这个租户自己，平台和其他租户不受影响。
- 覆盖后以本租户这份为准：
  - 不会复制平台的字典项，字典项要自己添加。
  - 本租户这份停用后，这个租户就没有这个字典了，不会回退到平台那份。

## 编码规则

| 编码 | 谁能建 | 租户能否覆盖 | 用途 |
| --- | --- | --- | --- |
| `sys_` 开头 | 只有平台 | 不能，只能查看 | 平台要求所有租户统一使用、不能修改的字典 |
| 其他编码 | 平台和租户都能建 | 能 | 平台提供默认值、允许租户按需调整的字典，或租户自己的字典 |

- 租户新建、导入字典，或把编码改成 `sys_` 开头，后端都会拒绝（`ensureDictTypeCodeAllowed`）。前端在输入时也会提示，但以后端校验为准。
- 导入按编码匹配已有字典、按值匹配已有字典项。只新建时只需要导入权限 `system:dict-type:import`；要更新已有字典或字典项（包括状态）还需要 `system:dict-type:edit` 或 `system:dict-data:edit`，缺少时整个文件都不导入。
- 非 `sys_` 编码不管先后顺序：租户先建了某个编码，平台后来再建同编码字典，这个租户仍然用自己那份，等同于已经覆盖。
- 选编码时先想清楚租户能不能改：不能改就用 `sys_` 开头的编码。用了非 `sys_` 编码，就是允许租户覆盖。

## 内置字典

页面或代码按固定值使用的字典（例如通用状态、性别）必须是内置字典：

- 只在初始化 SQL `apps/server/manifest/sql/shared.sql` 中定义：`tenant_id = 'default'`，`is_builtin = TRUE`，编码以 `sys_` 开头。
- 运行中不能删除、停用或改编码。字典项不能新增、删除、停用或改值，只能改名称、排序、样式和备注。
- 测试 `TestBuiltinDictionariesUsePlatformPrefixPostgres` 检查所有内置字典的编码都以 `sys_` 开头。
- 名称、备注和字典项标签写翻译编码 `dict.seed.*`，中英文文案登记在后端翻译表 `apps/server/internal/library/i18n/locales/<语言>/dict.json`；字典接口按请求语言返回，前端原样显示。管理员改过的名称和标签是数据，原样返回。测试 `TestBuiltInDictTextsCoverTheSeededDictionaries` 对照初始化 SQL 检查编码都已登记。

## 代码引用

- 前端 `DictTag`、`DictSelect`、`useDictOptions`，以及代码生成器的默认值引用的字典编码，必须是存在的平台内置字典。例如代码生成器的状态字段绑定 `sys_common_status`。
- 引用非 `sys_` 字典，就要接受租户把它改掉、清空或停用，代码不能依赖其中的固定值。
- 前缀在两处定义，修改时同步两端及测试：
  - 后端：`apps/server/internal/service/system/dict/dict_builtin.go` 的 `platformDictTypePrefix`；
  - 前端：`apps/web-antd-vogo/src/views/system/dict/dict-type-code.ts` 的 `PLATFORM_DICT_TYPE_PREFIX`。
