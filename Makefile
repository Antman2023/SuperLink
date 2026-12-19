GOARCH ?= arm64
VERSION ?= dev

.PHONY: all cli gui
all: cli

cli:
	GOOS=windows GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -ldflags="-w -s -X main.version=$(VERSION)" -o superlink.exe .

gui:
	GOOS=windows GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -tags gui,desktop,production -ldflags="-w -s -X main.version=$(VERSION) -H windowsgui" -o superlink-gui.exe .
