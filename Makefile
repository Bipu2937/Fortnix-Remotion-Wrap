# Fortnix Remotion Wrap. `make setup` once, then `make run`.

.PHONY: setup renderer cli server browser run test check sample samples ui-shots previews voice clean

setup: renderer cli server

renderer:
	cd renderer && npm ci

cli:
	cd cli && cargo build --release

server:
	cd server && go build -o fortnix-wrap ./cmd/fortnix-wrap

# Downloads Chrome Headless Shell for Remotion (needs remotion.media to be reachable).
browser:
	cd renderer && npx remotion browser ensure

# Kokoro, the free voice-over that runs on this machine. Its model (about 90 MB) downloads on
# first use.
voice:
	cd voice && npm ci

run: setup
	./server/fortnix-wrap

test:
	cd cli && cargo test
	cd server && go vet ./... && go test ./...
	cd renderer && npx tsc --noEmit

check: test
	cd cli && ./target/release/fnx guard --plan ../examples/rosterly/plan.reel.json \
		--corpus ../examples/rosterly/website.md ../examples/rosterly/CHANGELOG.md ../examples/rosterly/docs.md

# Renders the example reel to out/rosterly-reel.mp4 with no server.
sample: renderer cli
	mkdir -p out
	./cli/target/release/fnx render-local --plan examples/rosterly/plan.reel.json \
		--corpus examples/rosterly/website.md examples/rosterly/CHANGELOG.md \
		--out out/rosterly-reel.mp4

# Six stills from every example plan (each a different kind, size and style),
# a storyboard, three full videos, a transparent lower third (WebM) and an audiogram.
EX = examples/rosterly
CORPUS = $(EX)/website.md $(EX)/CHANGELOG.md $(EX)/docs.md
samples: renderer cli
	mkdir -p out/stills out/storyboard
	for p in $(EX)/plan.*.json; do \
		./cli/target/release/fnx guard --plan $$p --corpus $(CORPUS) || exit 1; \
		node renderer/scripts/render.mjs --plan $$p --assets $(EX)/assets --stills out/stills --scale 0.5 || exit 1; \
	done
	node renderer/scripts/render.mjs --plan $(EX)/plan.launch.json --assets $(EX)/assets --storyboard out/storyboard
	for k in promo stats release; do \
		./cli/target/release/fnx render-local --plan $(EX)/plan.$$k.json \
			--corpus $(CORPUS) --out out/rosterly-$$k.mp4 || exit 1; \
	done
	node renderer/scripts/render.mjs --plan $(EX)/plan.lowerthird.json --output webm --out out/rosterly-lowerthird.webm
	node renderer/scripts/render.mjs --plan $(EX)/plan.audiogram.json --assets $(EX)/assets --out out/rosterly-audiogram.mp4
	# The offline engine: a video from media alone (screenshots and a logo, no text, no AI).
	cd server && go build -o fortnix-wrap ./cmd/fortnix-wrap
	./server/fortnix-wrap plan-media --dir $(EX)/media --name Rosterly --out out/plan.auto.json --corpus out/auto-corpus.md
	./cli/target/release/fnx guard --plan out/plan.auto.json --corpus out/auto-corpus.md
	node renderer/scripts/render.mjs --plan out/plan.auto.json --assets $(EX)/media --stills out/stills --scale 0.5
	./cli/target/release/fnx render-local --plan out/plan.auto.json --corpus out/auto-corpus.md --assets $(EX)/media --out out/rosterly-auto.mp4

# Short looping clips for the app's pickers (one per type, style, transition and text motion).
# Copy out/previews/*.webm into server/web/static/previews/ to ship them with the app.
previews: renderer
	cd server && go build -o fortnix-wrap ./cmd/fortnix-wrap
	./server/fortnix-wrap plan-media --dir $(EX)/media --name Rosterly --out out/plan.auto.json --corpus out/auto-corpus.md
	cd renderer && node scripts/previews.mjs --out ../out/previews $(PREVIEWS_ARGS)

# Screenshots of every screen at phone and desktop sizes, with a check that nothing is wider
# than the window. Pictures go to out/ui/.
ui-shots: cli
	cd server && go build -o fortnix-wrap ./cmd/fortnix-wrap
	rm -rf out/ui-data && mkdir -p out/ui
	FNX_ADDR=127.0.0.1:8790 FNX_BACKEND=offline FNX_DATA_DIR=$(CURDIR)/out/ui-data FNX_BIN=$(CURDIR)/cli/target/release/fnx \
		FNX_RENDERER=$(CURDIR)/renderer ./server/fortnix-wrap > out/ui-server.log 2>&1 & echo $$! > out/ui-server.pid
	sleep 2
	cd renderer && node scripts/ui-shots.mjs --url http://127.0.0.1:8790 --out ../out/ui --seed ../examples/rosterly $(UI_SHOTS_ARGS); \
		status=$$?; kill $$(cat ../out/ui-server.pid); exit $$status

clean:
	rm -rf cli/target renderer/.bundle server/fortnix-wrap out
