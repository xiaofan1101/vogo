# 规范

::: tip 贡献代码

- 如果你想向项目贡献代码，请确保你的代码符合项目的代码规范。
- 如果你使用的是 `vscode`，需要安装以下插件：
  - [ESLint](https://marketplace.visualstudio.com/items?itemName=dbaeumer.vscode-eslint) - 脚本代码检查
  - [Oxc](https://marketplace.visualstudio.com/items?itemName=oxc.oxc-vscode) - Oxlint / Oxfmt 集成
  - [Code Spell Checker](https://marketplace.visualstudio.com/items?itemName=streetsidesoftware.code-spell-checker) - 单词语法检查
  - [Stylelint](https://marketplace.visualstudio.com/items?itemName=stylelint.vscode-stylelint) - CSS 格式检查

:::

## 作用

具备基本工程素养的同学都会注重编码规范，而代码风格检查（Code Linting，简称 Lint）是保障代码规范一致性的重要手段。

遵循相应的代码规范有以下好处：

- 较少 bug 错误率
- 高效的开发效率
- 更高的可读性

## 工具

项目的配置文件位于 `internal/lint-configs` 下，你可以在这里修改各种 lint 的配置。

项目内集成了以下几种代码校验工具：

- [Oxfmt](https://oxc.rs/docs/guide/usage/formatter.html) 用于代码格式化
- [Oxlint](https://oxc.rs/docs/guide/usage/linter.html) 用于 JavaScript / TypeScript 代码检查
- [ESLint](https://eslint.org/) 用于 Vue、JSONC、YAML 等规则检查
- [Stylelint](https://stylelint.io/) 用于 CSS 样式检查
- [Commitlint](https://commitlint.js.org/) 用于检查 git 提交信息的规范
- [Publint](https://publint.dev/) 用于检查 npm 包的规范
- [Cspell](https://cspell.org/) 用于检查拼写错误
- [lefthook](https://github.com/evilmartians/lefthook) 用于管理 Git hooks，在提交前自动运行代码校验和格式化

## Oxfmt

Oxfmt 用于统一项目代码风格，统一缩进、引号、尾逗号等格式。

### 命令

```bash
pnpm oxfmt
pnpm oxfmt --check
```

### 配置

Oxfmt 的根目录入口文件为 `oxfmt.config.mjs`，其核心配置位于 `internal/lint-configs/oxfmt-config` 目录下，可以根据项目需求进行修改。

## Oxlint

Oxlint 是当前仓库的主要脚本 lint 工具，用于识别和报告 JavaScript / TypeScript 代码中的问题。

### 命令

```bash
pnpm oxlint
pnpm oxlint --fix
```

### 配置

Oxlint 的核心配置位于 `internal/lint-configs/oxlint-config` 目录下，根目录入口文件为 `oxlint.config.ts`。

## ESLint

ESLint 用于补充 Vue、JSONC、YAML 等规则检查。

### 命令

```bash
pnpm eslint . --cache
```

### 配置

ESLint 配置文件为 `eslint.config.mjs`，其核心配置放在 `internal/lint-configs/eslint-config` 目录下，可以根据项目需求进行修改。

## Stylelint

Stylelint 用于校验项目内部 CSS 的风格，加上编辑器的自动修复，可以很好的统一项目内部 CSS 风格。

### 命令

```bash
pnpm stylelint "**/*.{vue,css,less,scss}" --cache
```

### 配置

Stylelint 配置文件为 `stylelint.config.mjs`，其核心配置放在 `internal/lint-configs/stylelint-config` 目录下，可以根据项目需求进行修改。

## CommitLint

在一个团队中，每个人的 git 的 commit 信息都不一样，五花八门，没有一个机制很难保证规范化，如何才能规范化呢？可能你想到的是 git 的 hook 机制，去写 shell 脚本去实现。这当然可以，其实 JavaScript 有一个很好的工具可以实现这个模板，它就是 commitlint（用于校验 git 提交信息规范）。

### 配置

CommitLint 配置文件为 `.commitlintrc.js`，其核心配置放在 `internal/lint-configs/commitlint-config` 目录下，可以根据项目需求进行修改。

### Git 提交规范

参考 [Angular](https://github.com/conventional-changelog/conventional-changelog/tree/master/packages/conventional-changelog-angular)

- `feat` 增加新功能
- `fix` 修复问题 / BUG
- `style` 代码风格相关无影响运行结果的
- `perf` 优化 / 性能提升
- `refactor` 重构
- `revert` 撤销修改
- `test` 测试相关
- `docs` 文档 / 注释
- `chore` 依赖更新 / 脚手架配置修改等
- `workflow` 工作流改进
- `ci` 持续集成
- `types` 类型修改

### 关闭 Git 提交规范检查

如果你想关闭 Git 提交规范检查，有两种方式：

::: code-group

```bash [临时关闭]
git commit -m 'feat: add home page' --no-verify
```

```yaml [长期关闭]
commit-msg:
  commands:
    # commitlint:
    #   run: pnpm exec commitlint --edit $1
```

:::

如果修改了 `lefthook.yml`，请重新执行：

```bash
pnpm exec lefthook install
```

## Publint

Publint 是一个用于检查 npm 包规范的工具，可以检查包的版本号、导出方式以及 ESM 包结构等问题。

### 命令

```bash
pnpm publint
```

## Cspell

Cspell 是一个用于检查拼写错误的工具，可以检查代码中的拼写错误，避免因为拼写错误导致的 bug。

### 命令

```bash
pnpm check:cspell
```

### 配置

cspell 配置文件为 `cspell.json`，可以根据项目需求进行修改。

## Git Hook

项目使用 Lefthook 管理提交检查，配置以仓库根目录的 `lefthook.yml` 为准。安装 hooks：

```bash
pnpm exec lefthook install
```

### 当前检查

| Hook | 行为 |
| --- | --- |
| `pre-commit` | 串行运行 `oxlint`、`oxfmt`、`eslint`、`stylelint` 和 `checkType`；前四项按暂存文件类型选择，自动修复后回填暂存区 |
| `post-merge` | 执行 `pnpm install` 同步依赖 |
| `commit-msg` | 执行 `pnpm exec commitlint --edit $1` 检查提交信息 |

`checkType` 执行 `pnpm check:type`。只有暂存内容全部属于 Markdown（`.md`、`.MD`）、`.agents/` 技能资料或 `skills-lock.json` 时才跳过；代码删除、代码与文档混合提交、依赖或配置变化仍保留全量类型检查。该排除仅作用于 `checkType`，不跳过其他 hook，也不改变 CI 的必需检查。

Markdown 不由当前格式化 hook 自动处理，文档改动需自行检查引用和格式。`oxfmt` 排除两份生成的 OpenAPI JSON，准确路径见配置。

### 修改配置

沿用现有 `jobs` 配置；`glob` 选择文件类型，`exclude` 排除匹配文件，`{staged_files}` 传递暂存文件，`stage_fixed` 回填修复。当前按顺序运行任务，避免多个重型检查同时占用内存。

调整过滤规则时，使用已安装的 Lefthook 验证根目录文件、嵌套文件、删除和混合提交。默认匹配引擎的 `**/*.md` 不匹配根目录 Markdown，因此配置同时包含 `*.{md,MD}` 和 `**/*.{md,MD}`。[Lefthook 过滤说明](https://lefthook.dev/configuration/exclude/)、[匹配引擎说明](https://lefthook.dev/configuration/glob_matcher/)。
