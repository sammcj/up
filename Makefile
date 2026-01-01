.PHONY: build run templ clean lint test dev

build: templ
	go build -ldflags="-s -w" -o up .

run: templ
	go run .

templ:
	templ generate

clean:
	rm -f up
	rm -f templates/*_templ.go

lint:
	golangci-lint run ./...
	templ fmt templates/

test:
	go test -v ./...

dev:
	@echo "Starting development server with live reload..."
	@(templ generate --watch &); air

deps:
	go install github.com/a-h/templ/cmd/templ@latest
	go get github.com/a-h/templ
	go get github.com/go-chi/chi/v5
	go mod tidy
