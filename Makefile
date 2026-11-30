GOARCH ?= arm64

.PHONY: all
all:
	GOOS=windows GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o superlink.exe .
