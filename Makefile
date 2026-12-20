ENV_FILE ?= .env.example
COMPOSE_FILE := deploy/docker-compose.yml
COMPOSE ?= docker compose
COMPOSE_RUN := $(COMPOSE) -f $(COMPOSE_FILE) --env-file $(ENV_FILE) --profile tools

.PHONY: help migrate-up migrate-down

help:
	@echo "MiniERP targets:"
	@echo "  make migrate-up     Apply all ledger migrations"
	@echo "  make migrate-down   Roll back the latest ledger migration"
	@echo ""
	@echo "Variables:"
	@echo "  ENV_FILE            Compose env file (default: .env.example)"

migrate-up:
	$(COMPOSE_RUN) run --rm migrate up

migrate-down:
	$(COMPOSE_RUN) run --rm migrate down 1
