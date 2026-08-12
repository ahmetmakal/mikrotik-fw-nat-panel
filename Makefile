# Lokal: compose v2 yoksa docker-compose
COMPOSE     := $(shell if docker compose version >/dev/null 2>&1; then echo "docker compose"; elif command -v docker-compose >/dev/null 2>&1; then echo docker-compose; else echo "docker compose"; fi)
REMOTE      ?=
DIR         ?= /home/mikrotik-fw-nat-panel
SSH_PORT    ?= 22
LOCAL_DATA  ?= ./data
SSH         ?= ssh -p $(SSH_PORT)
RSYNC       ?= rsync -az --delete -e "ssh -p $(SSH_PORT)"
DATA_RSYNC  ?= rsync -az -e "ssh -p $(SSH_PORT)"
RSYNC_EXCLUDES = --exclude .git --exclude bin --exclude .env --exclude data \
	--exclude web/node_modules --exclude web/dist --exclude cmd/server/webdist

# Uzak sunucuda compose v2 / docker-compose otomatik seçimi
# Not: Bu satırı SSH içinde "komut" olarak çalıştırmak yerine,
# aşağıdaki deploy/remote-* içinde doğrudan shell ifadesiyle seçiyoruz.

.PHONY: help setup up down restart logs ps web build run test docker deploy deploy-data remote-logs remote-down

help:
	@echo "Local:   make setup | up | down | restart | logs | ps | run"
	@echo "         (compose: $(COMPOSE))"
	@echo "Remote:  make deploy REMOTE=user@host [SSH_PORT=22] [DIR=/home/mikrotik-fw-nat-panel]"
	@echo "         make deploy-data REMOTE=...  (uzak data boşsa lokal data gönder)"
	@echo "         make remote-logs REMOTE=..."
	@echo "         make remote-down REMOTE=..."

setup:
	@test -f .env || cp .env.example .env
	@mkdir -p data
	@echo "hazır (.env + data/)"

up: setup
	$(COMPOSE) up --build -d

down:
	$(COMPOSE) down

restart: down up

logs:
	$(COMPOSE) logs -f --tail=100

ps:
	$(COMPOSE) ps

web:
	cd web && npm install && npm run build
	rm -rf cmd/server/webdist
	mkdir -p cmd/server/webdist
	cp -R web/dist/. cmd/server/webdist/

tidy:
	go mod tidy

test:
	go test ./...

build: web
	go build -o bin/panel ./cmd/server

run: build
	go run ./cmd/server

docker:
	docker build -t mikrotik-fw-nat-panel:latest .

# Uzak sunucu: kodu senkronize et, gerekirse lokal data gönder, compose up
# Uzaktaki .env rsync ile ezilmez.
deploy:
	@test -n "$(REMOTE)" || { echo "REMOTE=user@host gerekli"; exit 1; }
	$(RSYNC) $(RSYNC_EXCLUDES) ./ $(REMOTE):$(DIR)/
	$(SSH) $(REMOTE) 'cd $(DIR) && (test -f .env || cp .env.example .env) && mkdir -p data'
	@$(MAKE) deploy-data REMOTE=$(REMOTE) DIR=$(DIR) SSH_PORT=$(SSH_PORT) LOCAL_DATA=$(LOCAL_DATA) --no-print-directory
	$(SSH) $(REMOTE) 'cd $(DIR) && (docker compose version >/dev/null 2>&1 && docker compose up --build -d || docker-compose up --build -d)'
	@echo "deploy OK → $(REMOTE):$(DIR) (ssh :$(SSH_PORT))"

# Uzak data/ boşsa (panel.db yok) lokal data/ dizinini gönderir.
deploy-data:
	@test -n "$(REMOTE)" || { echo "REMOTE=user@host gerekli"; exit 1; }
	@if $(SSH) $(REMOTE) 'test -f $(DIR)/data/panel.db || { test -d $(DIR)/data && [ -n "$$(ls -A $(DIR)/data 2>/dev/null)" ]; }'; then \
		echo "Uzak data mevcut, lokal data gönderilmedi."; \
	elif [ ! -d "$(LOCAL_DATA)" ] || [ -z "$$(ls -A $(LOCAL_DATA) 2>/dev/null)" ]; then \
		echo "Lokal data yok, atlandı."; \
	else \
		echo "Uzak data boş → lokal data gönderiliyor..."; \
		$(DATA_RSYNC) $(LOCAL_DATA)/ $(REMOTE):$(DIR)/data/; \
	fi

remote-logs:
	@test -n "$(REMOTE)" || { echo "REMOTE=user@host gerekli"; exit 1; }
	$(SSH) $(REMOTE) 'cd $(DIR) && (docker compose logs -f --tail=100 >/dev/null 2>&1 || docker-compose logs -f --tail=100)'

remote-down:
	@test -n "$(REMOTE)" || { echo "REMOTE=user@host gerekli"; exit 1; }
	$(SSH) $(REMOTE) 'cd $(DIR) && (docker compose down >/dev/null 2>&1 || docker-compose down)'

# Eski hedef (geriye dönük)
compose-up: up
