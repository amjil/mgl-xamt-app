.PHONY: run test build migrate

run:
	go run ./cmd/server

test:
	go test -race ./...

build:
	go build -o bin/xamt-server ./cmd/server

migrate:
	psql "$(DATABASE_URL)" -f migrations/001_init.sql
	psql "$(DATABASE_URL)" -f migrations/002_message_reactions.sql
	psql "$(DATABASE_URL)" -f migrations/003_server_member_nickname.sql

