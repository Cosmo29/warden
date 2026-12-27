# Warden — root Makefile.
# Self-documenting: `make` (or `make help`) prints every target with its description.
# A target is documented by a `## description` comment on the same line as the target.

.DEFAULT_GOAL := help

.PHONY: help build test lint clean infra-up infra-down dev test-int gen migrate-up migrate-down migrate-new load eval

# --- Help ---

help: ## Show this help
	@echo "Usage: make <target>"
	@echo
	@awk 'BEGIN { FS = ":.*## " } /^[a-zA-Z0-9_.-]+:.*## / { name[++n] = $$1; desc[n] = $$2; if (length($$1) > w) w = length($$1) } END { for (i = 1; i <= n; i++) printf "  %-*s  %s\n", w, name[i], desc[i] }' $(MAKEFILE_LIST)

# --- Go (implemented) ---

build: ## Compile every Go package (go build ./...)
	go build ./...

test: ## Run unit tests with the race detector (go test ./... -race)
	go test ./... -race

lint: ## Run golangci-lint on all Go packages (golangci-lint run ./...)
	golangci-lint run ./...

clean: ## Remove build artifacts (bin/, web/.next, web/out, coverage.out)
	rm -rf bin web/.next web/out coverage.out

# --- Infrastructure and local dev ---

# --wait blocks until every container is healthy/running. --wait-timeout only
# covers that health wait (image pulls happen before it starts), so it is set
# higher than the 60 s healthy target to allow for slow first starts.
infra-up: ## Start local infrastructure with Docker Compose (deploy/compose/docker-compose.yml, waits until healthy)
	docker compose -f deploy/compose/docker-compose.yml up -d --wait --wait-timeout 120

infra-down: ## Stop local infrastructure (docker compose down)
	docker compose -f deploy/compose/docker-compose.yml down

dev: ## Start infra and all services with live reload (P0-T05)
	@echo "not implemented (P0-T05)"

# --- Tests, codegen and database ---

test-int: ## Run integration tests with Testcontainers (P1-T03)
	@echo "not implemented (P1-T03)"

gen: ## Generate sqlc, protobuf and render types (P1-T03)
	@echo "not implemented (P1-T03)"

migrate-up: ## Apply all pending database migrations (P1-T03)
	@echo "not implemented (P1-T03)"

migrate-down: ## Roll back the last database migration (P1-T03)
	@echo "not implemented (P1-T03)"

migrate-new: ## Scaffold a new migration, usage: make migrate-new name=<slug> (P1-T03)
	@echo "not implemented (P1-T03)"

# --- Load and evals ---

load: ## Run the k6 load test against the local gateway (P2-T11)
	@echo "not implemented (P2-T11)"

eval: ## Run the promptfoo eval suite (P4-T08)
	@echo "not implemented (P4-T08)"
