BUN ?= bun
GO ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/touwaeriol/newapi-keyload/common.Version=$(VERSION)

.PHONY: all build web backend test test-web lint lint-go lint-web fmt run fakesite e2e compose-check clean

all: build

## build: 构建前端并把 web/dist embed 进 Go 二进制 ./keydispatch
build: web backend

web:
	cd web && $(BUN) install --frozen-lockfile && $(BUN) run build
	@touch web/dist/.gitkeep # rsbuild empties web/dist; keep the tracked placeholder

backend:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o keydispatch .

## test: 后端测试（embedded PostgreSQL + miniredis）和前端类型检查
test:
	$(GO) test ./...

test-web:
	cd web && $(BUN) run typecheck && $(BUN) run test

## lint: gofmt + go vet + 前端 oxlint
lint: lint-go lint-web

lint-go:
	@out="$$(gofmt -l $$(git ls-files '*.go'))"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...

lint-web:
	cd web && $(BUN) run lint

fmt:
	gofmt -w $$(git ls-files '*.go')

run:
	$(GO) run .

## fakesite: 本地假远程站点，例：FAKESITE_TYPE=newapi FAKESITE_API_KEY=sk-fake-admin-key make fakesite
fakesite:
	$(GO) run ./tools/fakesite

## e2e: Playwright 端到端测试（构建前端+后端，内嵌 PostgreSQL 起一个全新实例；不在默认 CI 里）
e2e: build
	cd e2e && $(BUN) install --frozen-lockfile && $(BUN) x playwright install chromium && $(BUN) run test

compose-check:
	docker compose --env-file .env.example config -q

clean:
	rm -f keydispatch
	find web/dist -mindepth 1 ! -name .gitkeep -delete 2>/dev/null || true
