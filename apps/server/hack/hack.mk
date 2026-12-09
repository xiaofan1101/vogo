.DEFAULT_GOAL := build

# Update GoFrame and its CLI to latest stable version, then auto fix codes.
# gf up needs GOPATH in the environment; the CLI is built with go install from the module proxy.
.PHONY: up
up: cli.install
	@GOPATH="$(shell go env GOPATH)" gf up -a -m=install

# Build binary using configuration from hack/config.yaml.
.PHONY: build
build: cli.install
	@gf build -ew

# Generate Go files for DAO/DO/Entity.
.PHONY: dao
dao: cli.install
	@gf gen dao
