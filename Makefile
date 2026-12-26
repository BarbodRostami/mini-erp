ENV_FILE ?= .env.example
COMPOSE_FILE := deploy/docker-compose.yml
COMPOSE ?= docker compose
COMPOSE_RUN := $(COMPOSE) -f $(COMPOSE_FILE) --env-file $(ENV_FILE) --profile tools

.PHONY: help migrate-up migrate-down migrate-up-ledger migrate-up-gateway migrate-down-ledger migrate-down-gateway

help:
	@echo "MiniERP targets:"
	@echo "  make migrate-up             Apply all migrations (ledger + gateway)"
	@echo "  make migrate-down           Roll back the latest migration for ledger + gateway"
	@echo "  make migrate-up-ledger      Apply ledger migrations"
	@echo "  make migrate-up-gateway     Apply gateway migrations"
	@echo "  make migrate-down-ledger    Roll back the latest ledger migration"
	@echo "  make migrate-down-gateway   Roll back the latest gateway migration"
	@echo ""
	@echo "Variables:"
	@echo "  ENV_FILE            Compose env file (default: .env.example)"

migrate-up: migrate-up-ledger migrate-up-gateway

migrate-down: migrate-down-ledger migrate-down-gateway

migrate-up-ledger:
	$(COMPOSE_RUN) run --rm migrate-ledger up

migrate-up-gateway:
	$(COMPOSE_RUN) run --rm migrate-gateway up

migrate-down-ledger:
	$(COMPOSE_RUN) run --rm migrate-ledger down 1

migrate-down-gateway:
	$(COMPOSE_RUN) run --rm migrate-gateway down 1
