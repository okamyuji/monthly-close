.PHONY: up down tla test quality check-identifiers verify verify-snowflake

# Some installs have only the standalone docker-compose binary.
COMPOSE := $(shell docker compose version >/dev/null 2>&1 && echo docker compose || echo docker-compose)

up:
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

tla:
	scripts/tlc.sh

# fakesnow fails when two packages create the database at the same time. The
# variable also reaches the go test that gremlins starts.
export GOFLAGS := -p=1

test:
	go test -race -count=1 -coverprofile=cover.out ./...

# One worker: parallel runs would fight over the same schema and count as kills.
quality: test
	go tool cover -func=cover.out | awk '/^total:/ { sub(/%/, "", $$NF); print "coverage " $$NF "%"; if ($$NF < 80) exit 1 }'
	golangci-lint run
	govulncheck ./...
	scripts/crap.sh cover.out
	scripts/gremlins-gate.sh --diff main --workers 1

check-identifiers:
	scripts/check-identifiers.sh

verify: up test tla
	go run ./cmd/mc run -target local
	$(MAKE) down

verify-snowflake:
	MC_TARGET=snowflake go test -count=1 ./internal/warehouse ./internal/runner
	go run ./cmd/mc run -target snowflake
