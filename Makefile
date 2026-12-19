# Fortnix Remotion Wrap. `make setup` once, then `make run`.

.PHONY: setup renderer cli server browser run test check sample samples clean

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

run: setup
	./server/fortnix-wrap

test:
	cd cli && cargo test
	cd server && go vet ./... && go test ./...
	cd renderer && npx tsc --noEmit

check: test
	cd cli && ./target/release/fnx guard --plan ../examples/rosterly/plan.reel.json \
		--corpus ../examples/rosterly/website.md ../examples/rosterly/CHANGELOG.md

# Renders the example reel to out/rosterly-reel.mp4 with no server.
sample: renderer cli
	mkdir -p out
	./cli/target/release/fnx render-local --plan examples/rosterly/plan.reel.json \
		--corpus examples/rosterly/website.md examples/rosterly/CHANGELOG.md \
		--out out/rosterly-reel.mp4

# Six stills from every example plan (each a different kind, size and style),
# plus three full videos.
samples: renderer cli
	mkdir -p out/stills
	for p in examples/rosterly/plan.*.json; do \
		node renderer/scripts/render.mjs --plan $$p --stills out/stills --scale 0.5 || exit 1; \
	done
	for k in promo stats release; do \
		./cli/target/release/fnx render-local --plan examples/rosterly/plan.$$k.json \
			--corpus examples/rosterly/website.md examples/rosterly/CHANGELOG.md \
			--out out/rosterly-$$k.mp4 || exit 1; \
	done

clean:
	rm -rf cli/target renderer/.bundle server/fortnix-wrap out
