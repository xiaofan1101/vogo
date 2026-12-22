.DEFAULT_GOAL := build

# Update GoFrame and its CLI to latest stable version, then auto fix codes.
# gf up needs GOPATH in the environment; the CLI is built with go install from the module proxy.
.PHONY: up
up: cli.install
	@GOPATH="$(shell go env GOPATH)" gf up -a -m=install

# make build 只内嵌后台和门户前端。配置由运维在运行时挂载，见 manifest/config/README.md。
.PHONY: build
build: cli.install
	@../scripts/vogo/vogo.sh server

# Generate controller interfaces and missing methods from versioned API definitions.
.PHONY: ctrl
ctrl: cli.install
	@gf gen ctrl

# Generate Go files for DAO/DO/Entity.
.PHONY: dao
dao: cli.install
	@gf gen dao
