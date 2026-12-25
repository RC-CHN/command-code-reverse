.PHONY: web build test lint
web:
	cd web && npm ci && npm run build
build: web
	go build -o commandcode-proxy ./cmd/commandcode-proxy
test: web
	cd web && npm run lint && npm test
	go vet ./...
	go test -race -count=1 ./...
lint:
	cd web && npm run typecheck && npm run lint
	golangci-lint run ./...
