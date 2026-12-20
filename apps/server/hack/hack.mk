.DEFAULT_GOAL := build

# Update GoFrame and its CLI to latest stable version, then auto fix codes.
# gf up needs GOPATH in the environment; the CLI is built with go install from the module proxy.
.PHONY: up
up: cli.install
	@GOPATH="$(shell go env GOPATH)" gf up -a -m=install

# 发布构建：make build ENV=<环境名>。构建后台和门户前端，只把 deploy/config.<环境名>.yaml 作为配置打进 Server，
# 用 gf build 编译出 dist/vogo/server/<环境名>/vogo-server（默认 linux/amd64，见 scripts/vogo/README.md）。
.PHONY: build
build: cli.install
	@../../scripts/vogo/vogo.sh server "$(ENV)"

# Generate controller interfaces and missing methods from versioned API definitions.
.PHONY: ctrl
ctrl: cli.install
	@gf gen ctrl

# Generate Go files for DAO/DO/Entity.
.PHONY: dao
dao: cli.install
	@gf gen dao
