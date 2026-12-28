.PHONY: check panel gateway synology vm package
check:
	go test -race ./...
	go vet ./...
	python3 -m json.tool gateway/example/config.example.json >/dev/null
	for s in build.sh gateway/*.sh gateway/tests/vm-* deploy/synology/*.sh lab/virtual-dsm/*.sh; do sh -n "$$s" || exit 1; done
	docker compose config --quiet
	docker compose -f deploy/synology/compose.yaml config --quiet
	docker compose -f lab/virtual-dsm/compose.yaml config --quiet

panel:
	./build.sh
	docker compose build

gateway:
	./gateway/build.sh

synology:
	./deploy/synology/build.sh

vm: gateway
	./gateway/test.sh

package: check gateway synology
	cp gateway/example/config.example.json docs/ROUTEROS.md docs/SYNOLOGY.md release/
	cd release && python3 -c 'from hashlib import sha256; from pathlib import Path; [print(sha256(p.read_bytes()).hexdigest(), p.name, sep="  ") for p in sorted(Path(".").glob("*")) if p.is_file() and p.name != "SHA256SUMS" and not p.name.startswith(".")]' >SHA256SUMS
