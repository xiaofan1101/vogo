# web 目录与上游合并

`web/` 是上游 [Vue Vben Admin](https://github.com/vbenjs/vue-vben-admin) 的整个工作区，比上游多了一层目录：上游的 `packages/...` 在这里是 `web/packages/...`。我们自己的前端应用 `web-antd-vogo` 和 `portal` 也在 `web/apps/` 下，因为它们依赖同一个 pnpm 工作区里的共享包。

## 哪些文件放在哪里

| 位置 | 放什么 |
| --- | --- |
| `web/` | 上游的全部目录和根配置。没有必要就不改上游文件，改得越少，合并冲突越少 |
| 仓库根的 `server`、`agent`、`docker`、`docs`、`scripts` | 我们自己的内容，上游没有 |
| 仓库根的 `lefthook.yml` | lefthook 只读仓库根的配置，所以不在 `web/` 下，`web/lefthook.yml` 不保留 |
| `web/vitest.config.ts` | 上游文件，我们只加了 `testTimeout`（用例超时 30 秒）。合并有冲突时保留这一项，其余取上游 |
| 不保留 | 上游的 `.github`。我们不用 GitHub Actions，合并脚本会丢掉上游对它的改动 |
| 仓库根的 `.gitignore`、`.gitattributes`、`.editorconfig`、`oxfmt.config.ts`、`LICENSE`、`README*.md` | 管 `web/` 以外的内容。`web/` 下的同名文件是上游的，其中只有 `web/oxfmt.config.ts` 登记了我们的应用，其余保持上游原样 |

前端的安装、开发、检查和构建命令都在 `web/` 运行。

## 合并上游

工作区没有未提交的改动时，在开发分支运行：

```bash
./scripts/vogo/merge-upstream.sh
```

它按仓库地址找到上游远程，拉取 `main`，再执行 `git merge --no-commit --no-ff -X subtree=web`，停在提交之前。

**不要直接用 `git merge vben/main` 或 IDE 的合并按钮。** 少了 `-X subtree=web`，git 不知道上游文件整体挪了一层，上游新增的文件会报位置冲突或落到仓库根。用目录调整前的 5 次上游合并重放，冲突文件数是 7、78、1、3、2，带参数后完全一样，不带参数时是 22、138、9、8、11。

合并停下后：

1. 有冲突就逐个解决，再 `git add`。放弃用 `git merge --abort`。
2. 脚本提示上游改过 `lefthook.yml` 时，看一遍内容，需要的手工改到仓库根，`web/lefthook.yml` 用 `git rm` 删掉。
3. 上游改了 `web/apps/web-antd` 时，看要不要同样改到 `web/apps/web-antd-vogo`。后者是从前者复制出来的，合并不会带过去。
4. 在 `web/` 运行 `pnpm install`、`pnpm check:type`、`pnpm test:unit` 和 `pnpm build:antd-vogo`，通过后提交。

## 其他常用命令

```bash
# 只取上游的某一个提交
git cherry-pick -X subtree=web <提交号>

# 看我们对上游共享包改了什么
git diff vben/main:packages HEAD:web/packages

# 看某个文件搬目录之前的历史
git log --follow -- web/packages/utils/package.json
```

`vben` 是本机的上游远程名，名字不同时换成自己的。
