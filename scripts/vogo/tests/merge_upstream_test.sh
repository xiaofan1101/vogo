#!/usr/bin/env bash
# 在临时仓库里验证 merge-upstream.sh：上游的改动进 web/，不落到仓库根。
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid

fail() {
  echo "$1" >&2
  exit 1
}

commit() {
  git -C "$1" add -A
  git -C "$1" commit -qm "$2"
}

upstream="$fixture/vbenjs/vue-vben-admin"
git init -q -b main "$upstream"
mkdir -p "$upstream/packages/ui" "$upstream/.github"
touch "$upstream/pnpm-workspace.yaml"
for i in 1 2 3 4 5 6 7 8 9; do echo "line $i"; done > "$upstream/packages/ui/button.ts"
echo 'on: push' > "$upstream/.github/ci.yml"
echo 'pre-commit: {}' > "$upstream/lefthook.yml"
commit "$upstream" base

project="$fixture/project"
git clone -q -o vben "$upstream" "$project"
git -C "$project" switch -qc dev
mkdir -p "$project/web" "$project/server" "$project/scripts/vogo"
git -C "$project" mv packages pnpm-workspace.yaml web/
git -C "$project" rm -rq .github
cp "$REPO_ROOT/scripts/vogo/merge-upstream.sh" "$project/scripts/vogo/"
echo 'package main' > "$project/server/main.go"
sed -i.bak 's/line 9/line 9 ours/' "$project/web/packages/ui/button.ts" && rm "$project/web/packages/ui/button.ts.bak"
commit "$project" layout
merge() { bash "$project/scripts/vogo/merge-upstream.sh" >"$fixture/log" 2>&1; }

merge && grep -q '上游没有新提交' "$fixture/log" || fail 'An up-to-date branch must not start a merge.'

sed -i.bak 's/line 1$/line 1 upstream/' "$upstream/packages/ui/button.ts" && rm "$upstream/packages/ui/button.ts.bak"
mkdir -p "$upstream/packages/new" "$upstream/tools"
echo new > "$upstream/packages/new/index.ts"
echo tool > "$upstream/tools/run.mjs"
commit "$upstream" features

echo dirty > "$project/server/dirty.go"
if merge; then fail 'A dirty worktree must be rejected.'; fi
rm "$project/server/dirty.go"
git -C "$project" switch -qC main dev
if merge; then fail 'main must be rejected.'; fi
git -C "$project" switch -q dev

merge || { cat "$fixture/log" >&2; fail 'A clean upstream merge failed.'; }
[[ -f "$project/web/packages/new/index.ts" && -f "$project/web/tools/run.mjs" ]] || fail 'New upstream files must land in web/.'
[[ ! -e "$project/packages" && ! -e "$project/tools" ]] || fail 'Upstream files must not land in the repository root.'
grep -q 'line 1 upstream' "$project/web/packages/ui/button.ts" && grep -q 'line 9 ours' "$project/web/packages/ui/button.ts" ||
  fail 'Both sides of a changed file must be kept.'
[[ -f "$project/.git/MERGE_HEAD" ]] || fail 'The merge must wait for a reviewed commit.'
commit "$project" merged

echo 'on: pull_request' > "$upstream/.github/ci.yml"
echo 'on: release' > "$upstream/.github/release.yml"
echo tool2 > "$upstream/tools/run.mjs"
commit "$upstream" workflows
merge || { cat "$fixture/log" >&2; fail 'Upstream workflow changes alone must not stop the merge.'; }
[[ ! -e "$project/.github" && ! -e "$project/web/.github" ]] || fail 'Upstream workflows must be dropped.'
grep -q tool2 "$project/web/tools/run.mjs" || fail 'Other upstream changes must be kept.'
commit "$project" merged-again

echo 'pre-push: {}' > "$upstream/lefthook.yml"
echo 'on: schedule' > "$upstream/.github/ci.yml"
sed -i.bak 's/line 9/line 9 theirs/' "$upstream/packages/ui/button.ts" && rm "$upstream/packages/ui/button.ts.bak"
commit "$upstream" conflict
if merge; then fail 'A conflict must be reported as a failure.'; fi
grep -q '^lefthook\.yml$' "$fixture/log" || fail 'Upstream changes to root-only files must be listed.'
[[ "$(cat "$project/lefthook.yml")" == 'pre-commit: {}' ]] || fail 'Root-only files must stay unchanged.'
echo 'Upstream merges stay inside web/.'
