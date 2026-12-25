.PHONY: help dev down logs build run test test-go test-web icons icons-check vet fmt

help: ## Lista os comandos disponíveis
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z0-9_-]+:.*##/ {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Sobe banco e app com live reload de web/ (via compose.override.yaml)
	docker compose up -d

down: ## Para os containers de desenvolvimento
	docker compose down

logs: ## Acompanha os logs da aplicação
	docker compose logs -f app

build: ## Compila o binário Go
	go build -o bin/server ./cmd/server

run: ## Executa o servidor Go localmente
	go run ./cmd/server

test: test-go test-web ## Executa todos os testes (Go + JS)

test-go: ## Executa os testes Go
	go test ./...

test-web: ## Executa os testes unitários do frontend e verifica os ícones
	node --test web/income.test.js
	node scripts/sync-icons.mjs --check

icons: ## Sincroniza o subset de ícones Lucide e os SVGs inline nos HTMLs
	node scripts/sync-icons.mjs

icons-check: ## Verifica se o subset de ícones e os HTMLs estão sincronizados
	node scripts/sync-icons.mjs --check

vet: ## Executa go vet
	go vet ./...

fmt: ## Formata o código Go com gofmt
	gofmt -w cmd internal
