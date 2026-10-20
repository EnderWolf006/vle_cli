.PHONY: build test check install clean
build:
	go build -trimpath -o bin/vle ./cmd/vle

test:
	go test -race ./...

check:
	go vet ./...
	go test -race ./...

install:
	go install ./cmd/vle

clean:
	rm -f bin/vle
