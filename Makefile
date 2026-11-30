GOARCH ?= arm64

.PHONY: all cli gui
all: cli

cli:
	GOOS=windows GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o superlink.exe .

gui:
	GOOS=windows GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -tags gui,desktop,production -ldflags="-w -s -H windowsgui" -o superlink-gui.exe .
