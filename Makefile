.PHONY: build desktop test verify desktop-frontend fetch-whisper fetch-llm finetune doctor fixtures desktop-shortcut remove-desktop-shortcut

build:
	go build -o vox ./cmd/vox

# The desktop app (Wails on GTK 3 and WebKitGTK 4.1); it stays next to scripts/.
desktop:
	cd desktop/frontend && npm ci --ignore-scripts && npm run build
	cd desktop && go test -tags gtk3 . && go build -tags gtk3,production -trimpath -o ../vox-desktop .

test:
	go test -race ./...
	cd desktop && go test -race ./...
	python3 -m unittest discover -s scripts -p 'test_*.py'

verify: test
	go vet ./...
	cd desktop && go vet ./...
	bash -n scripts/*.sh
	python3 -m compileall -q scripts
	@if [ -d desktop/frontend/node_modules ]; then \
		cd desktop/frontend && npm run typecheck && npm test && npm run build; \
	else \
		echo "skipping desktop/frontend checks: run npm ci --ignore-scripts there first"; \
	fi

desktop-frontend:
	cd desktop/frontend && npm run build

fetch-whisper:
	./scripts/fetch-whisper.sh

fetch-llm:
	./scripts/fetch-llm.sh

finetune:
	./scripts/finetune/run.sh

doctor: build
	./vox doctor

desktop-shortcut: build
	./scripts/install-desktop-shortcut.py

remove-desktop-shortcut:
	./scripts/install-desktop-shortcut.py --remove

fixtures:
	go run scripts/generate-fixtures.go
