.PHONY: fmt vet test race build run tidy clean app app-web app-test dist engine

fmt:
	gofmt -l -w .

vet:
	go vet ./...

test:
	go test ./...

race:
	go test -race ./engine/... ./server/...

build:
	go build -o bin/api ./server/cmd/api

run:
	go run ./server/cmd/api

tidy:
	go mod tidy

app:
	cd app && flutter run

app-web:
	cd app && flutter run -d chrome --web-port 8081

app-test:
	cd app && flutter test

dist:
	./scripts/build-dist.sh $(ARGS)

engine:
	./scripts/build-engine.sh

clean:
	rm -rf bin dist
