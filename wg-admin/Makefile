GO ?= go

.PHONY: all help wg-admin wgctl linux-amd64 wg-admin-linux-amd64 wgctl-linux-amd64

all: wg-admin wgctl

help:
	@echo "Цели сборки (результат в dist/):"
	@echo "  all                  Обе утилиты для текущей машины (по умолчанию)"
	@echo "  wg-admin             Только wg-admin для текущей машины"
	@echo "  wgctl                Только wgctl для текущей машины"
	@echo "  linux-amd64          Обе утилиты для Linux amd64"
	@echo "  wg-admin-linux-amd64 Только wg-admin для Linux amd64"
	@echo "  wgctl-linux-amd64    Только wgctl для Linux amd64"
	@echo "  help                 Показать эту справку"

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
