.PHONY: up down tla test quality check-identifiers

# Some installs have only the standalone docker-compose binary.
COMPOSE := $(shell docker compose version >/dev/null 2>&1 && echo docker compose || echo docker-compose)

up:
	mkdir -p tmp/profile
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

tla:
	scripts/tlc.sh

test:
	go test -race -count=1 -coverprofile=cover.out ./...

quality: test
	go tool cover -func=cover.out | awk '/^total:/ { sub(/%/, "", $$NF); print "coverage " $$NF "%"; if ($$NF < 80) exit 1 }'
	golangci-lint run
	govulncheck ./...
	scripts/crap.sh cover.out
	scripts/gremlins-gate.sh --diff main

check-identifiers:
	scripts/check-identifiers.sh
