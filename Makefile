.PHONY: build check dev fmt-check format install install-tools lint preflight prod screenshot test test-go test-race test-integration test-umami-retention test-browser install-browser browser-deps web-vitals

SHELL := /bin/bash

DATABASE_URL ?= postgres://movieflow:movieflow@localhost:5432/movieflow?sslmode=disable
export DATABASE_URL

DEV_COMPOSE_PROJECT_NAME ?= movieflow

URL ?= http://localhost:3000/
OUTPUT ?= /tmp/opencode/messeances-screenshot.png
WIDTH ?= 1440
HEIGHT ?= 900
WAIT_MS ?= 1000
API_URL ?= http://localhost:8080
CHROME_BIN ?= google-chrome
RUNS ?= 3

PROD_COMPOSE = docker compose --env-file deploy/.env.production -f deploy/compose.production.yaml

# One `up` for everything would stop web and web-standby together. In steps, one
# of them always answers, and a new web that fails to start leaves the old
# standby serving.
prod:
	$(PROD_COMPOSE) pull api web
	$(PROD_COMPOSE) up -d --wait api
	$(PROD_COMPOSE) up -d --wait --no-deps web
	$(PROD_COMPOSE) up -d --wait

install:
	cd api && go mod download
	npm --prefix web install
	$(MAKE) install-tools

install-tools:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py install-tools

preflight:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py preflight

format:
	cd api && gofmt -w .
	npm --prefix web run format

fmt-check:
	@cd api && unformatted="$$(gofmt -l .)" || exit $$?; \
	if [ -n "$$unformatted" ]; then \
		printf '%s\n' "$$unformatted"; \
		exit 1; \
	fi
	npm --prefix web run format:check

test:
	$(MAKE) test-go
	npm --prefix web run test:unit

test-go:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py run --check go-unit

test-race:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py run --check go-race

test-integration:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py run --check go-integration --disposable-database

test-umami-retention:
	@docker image inspect postgres:15-alpine >/dev/null 2>&1 || docker pull postgres:15-alpine
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/test_umami_retention.py

lint:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py run --check go-lint

build:
	cd api && go build -tags=nodynamic ./...
	npm --prefix web run build

check:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py run

dev:
	@set -eu; \
	api_pid=; \
	web_pid=; \
	group_alive() { \
		[ -n "$$1" ] && kill -0 -- "-$$1" 2>/dev/null; \
	}; \
	signal_group() { \
		[ -z "$$1" ] || kill -TERM -- "-$$1" 2>/dev/null || true; \
	}; \
	wait_group() { \
		[ -z "$$1" ] || while group_alive "$$1"; do sleep 0.1; done; \
	}; \
	cleanup() { \
		trap - INT TERM EXIT; \
		signal_group "$$api_pid"; \
		signal_group "$$web_pid"; \
		[ -z "$$api_pid" ] || wait "$$api_pid" 2>/dev/null || true; \
		[ -z "$$web_pid" ] || wait "$$web_pid" 2>/dev/null || true; \
		wait_group "$$api_pid"; \
		wait_group "$$web_pid"; \
	}; \
	trap cleanup EXIT; \
	trap 'exit 130' INT; \
	trap 'exit 143' TERM; \
	docker compose --project-name "$(DEV_COMPOSE_PROJECT_NAME)" --project-directory . --env-file deploy/.env -f deploy/compose.yaml up -d --wait postgres; \
	mkdir -p api/bin; \
	setsid bash -c 'cd api && exec go run github.com/air-verse/air@v1.61.7 -c .air.toml' & api_pid=$$!; \
	setsid npm --prefix web run dev & web_pid=$$!; \
	set +e; \
	wait -n -p first_pid "$$api_pid" "$$web_pid"; \
	status=$$?; \
	set -e; \
	exit "$$status"

screenshot: export URL := $(URL)
screenshot: export OUTPUT := $(OUTPUT)
screenshot: export WIDTH := $(WIDTH)
screenshot: export HEIGHT := $(HEIGHT)
screenshot: export WAIT_MS := $(WAIT_MS)
screenshot: export API_URL := $(API_URL)
screenshot: export CHROME_BIN := $(CHROME_BIN)
screenshot:
	@node web/tools/screenshot.mjs

web-vitals: export URL := $(URL)
web-vitals: export RUNS := $(RUNS)
web-vitals: export CHROME_BIN := $(CHROME_BIN)
web-vitals:
	npm --prefix web run web-vitals

# Explicit browser setup and opt-in acceptance; ordinary check stays unchanged.
browser-deps:
	@npm --prefix web ls --offline @playwright/test playwright playwright-core --depth=2 >/dev/null 2>&1 || { \
		printf '%s\n' 'Missing or stale local Playwright dependencies. Run: npm --prefix web ci' >&2; \
		exit 1; \
	}

install-browser: browser-deps
	npm --prefix web run test:browser:install

test-browser: browser-deps
	npm --prefix web run test:browser
