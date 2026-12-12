SHELL := /bin/sh

.PHONY: install ui test web browser mac windows mac-smoke servers

install:
	go mod download
	npm --prefix frontend ci

ui:
	npm --prefix frontend run build

test:
	go test -race ./...
	go vet ./...
	npm --prefix frontend test

web: ui
	mkdir -p release
	go build -trimpath -ldflags '-s -w' -o release/caiji-server .

browser: web
	npm --prefix frontend run test:browser

mac: ui
	wails build -s -m -skipbindings -nosyncgomod -trimpath -platform darwin/universal -o Caiji -nocolour
	codesign --force --sign - build/bin/Caiji.app
	codesign --verify --deep --strict build/bin/Caiji.app

windows: ui
	wails build -s -m -skipbindings -nosyncgomod -trimpath -platform windows/amd64 -o Caiji.exe -nocolour

mac-smoke: ui
	mkdir -p tmp
	CGO_LDFLAGS="-framework UniformTypeIdentifiers" go build -trimpath -tags desktop,production,smoketest -o tmp/caiji-smoke .
	./tmp/caiji-smoke

servers: web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o release/caiji-server-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '-s -w' -o release/caiji-server-linux-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o release/caiji-server-windows-amd64.exe .
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o release/caiji-server-mac-amd64 .
