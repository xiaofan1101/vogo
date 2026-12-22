#!/usr/bin/env bash
# 把上游 vue-vben-admin 的 main 合进当前开发分支，停在提交之前，由人核对后提交。
# 上游文件整体放在 web/ 下，合并时要用 -X subtree=web 告诉 git；不带它，上游新增的文件会落到仓库根目录。
# 说明见 docs/vogo/development/upstream-merge.md。
set -euo pipefail

WEB_DIR=web
# lefthook 只认仓库根，我们放在根目录，不在 web/ 下。
ROOT_ONLY_PATHS=(lefthook.yml)

die() {
  printf '%s\n' "$*" >&2
  exit 1
}

cd "$(dirname "${BASH_SOURCE[0]}")/../.."
[[ -f "$WEB_DIR/pnpm-workspace.yaml" ]] || die "当前分支还没有 $WEB_DIR/ 目录布局，不能用这个脚本合并。"
branch="$(git symbolic-ref --quiet --short HEAD)" || die '当前不在任何分支上，请先切到开发分支。'
[[ "$branch" != main ]] || die 'main 只用来同步上游，请先切到开发分支。'
[[ -z "$(git status --porcelain)" ]] || die '工作区有没提交的改动，请先提交或移走再合并。'

# 按仓库地址认上游远程，不依赖远程名。
remote="$(git config --get-regexp '^remote\..*\.url$' |
  sed -n -E 's#^remote\.(.*)\.url[[:space:]]+(.*[/:])?vbenjs/vue-vben-admin(\.git)?/*$#\1#p' | head -n 1)"
[[ -n "$remote" ]] || die '没有找到指向 vbenjs/vue-vben-admin 的远程，请先用 git remote add 添加。'
upstream="refs/remotes/$remote/main"

git fetch "$remote" "+refs/heads/main:$upstream"
if git merge-base --is-ancestor "$upstream" HEAD; then
  echo '上游没有新提交。'
  exit 0
fi

root_only_changes="$(git diff --name-only "HEAD...$upstream" -- "${ROOT_ONLY_PATHS[@]}")"
status=0
git merge --no-commit --no-ff -X "subtree=$WEB_DIR" "$upstream" || status=$?
if git rev-parse --verify --quiet MERGE_HEAD >/dev/null; then
  # 我们不用 GitHub Actions，丢掉上游对 .github 的改动；只有这里冲突时，合并就算成功。
  git rm -rqf --ignore-unmatch -- "$WEB_DIR/.github"
  [[ -n "$(git ls-files --unmerged)" ]] || status=0
fi

if [[ -n "$root_only_changes" ]]; then
  printf '\n上游改了下面这些只放在仓库根的文件，需要的内容请手工改到根目录；%s/ 下多出来的同名文件用 git rm 删掉：\n%s\n' \
    "$WEB_DIR" "$root_only_changes"
fi
if [[ "$status" != 0 ]]; then
  printf '\n合并有冲突：解决后 git add，再提交；放弃用 git merge --abort。\n' >&2
  exit "$status"
fi
printf '\n已合并，还没提交。在 %s/ 运行 pnpm install 并验证后再提交。\n' "$WEB_DIR"
