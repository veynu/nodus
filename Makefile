.PHONY: lint lint-fix test build clean security ci release dry-release

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run

lint-fix:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run --fix

test:
	go test $(if $(filter 1,$(shell go env CGO_ENABLED)),-race) ./...

build:
	go build -mod=readonly -trimpath ./...

clean:
	rm -rf dist

security:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

ci: lint test security build

release:
	goreleaser release --clean

dry-release:
	goreleaser release --snapshot --clean
