GO ?= go

.PHONY: all wg-admin wgctl linux-amd64 wg-admin-linux-amd64 wgctl-linux-amd64

all: wg-admin wgctl

linux-amd64: wg-admin-linux-amd64 wgctl-linux-amd64

wg-admin: | dist
	$(GO) build -o dist/$@ .

wgctl: | dist
	$(GO) build -o dist/$@ ./cmd/wgctl

wg-admin-linux-amd64: | dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -o dist/$@ .

wgctl-linux-amd64: | dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -o dist/$@ ./cmd/wgctl

dist:
	mkdir -p $@
