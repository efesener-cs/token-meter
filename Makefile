DATA_HOME ?= $(if $(XDG_DATA_HOME),$(XDG_DATA_HOME),$(HOME)/.local/share)
APP_DIR = $(DATA_HOME)/token-meter
APP_ID = io.github.efesener_cs.TokenMeter

.PHONY: all run install extension

all: build/token-meter

build/token-meter: go.mod main.go usage.go pricing.go work.go
	mkdir -p build
	go build -trimpath -o $@ .

run: build/token-meter
	gjs -m app.js

install: build/token-meter
	install -d "$(APP_DIR)/extension" "$(DATA_HOME)/applications"
	install -m 755 build/token-meter "$(APP_DIR)/token-meter"
	install -m 644 app.js "$(APP_DIR)/app.js"
	install -m 644 extension/report.js "$(APP_DIR)/extension/report.js"
	printf '%s\n' '[Desktop Entry]' 'Type=Application' 'Name=Token Meter' 'Comment=View Codex token usage, work time, and estimated API cost' 'Exec=gjs -m "$(APP_DIR)/app.js"' 'Icon=utilities-system-monitor' 'Categories=Utility;' > "$(DATA_HOME)/applications/$(APP_ID).desktop"

extension:
	mkdir -p build
	gnome-extensions pack --force --extra-source=report.js --out-dir=build extension
