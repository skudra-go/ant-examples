# antfmt lives in the ant checkout next to this repository.
EXAMPLES := starter examples/hello examples/catalog examples/blog examples/audit examples/ledger examples/pagila examples/listmonk examples/azugo examples/laravel-go examples/conduit examples/gorm-to-ant/before examples/gorm-to-ant/after examples/dialect-parts examples/routers examples/tracing

.PHONY: fmt lint bump

# fmt lays the code out, in two rounds because one tool's line breaks can give the
# other something to do. lint fails on anything fmt would change.
fmt:
	@for round in 1 2; do \
		go run -C ../ant/tools/antfmt . $(CURDIR) || exit 1; \
		for example in $(EXAMPLES); do (cd $$example && golangci-lint run --fix ./...) || exit 1; done; \
	done

lint:
	go run -C ../ant/tools/antfmt . -l $(CURDIR)
	@for example in $(EXAMPLES); do (cd $$example && go vet ./... && golangci-lint run ./...) || exit 1; done

# bump moves every example to one ant version: make bump VERSION=v0.20.0.
bump:
	@test -n "$(VERSION)" || { echo "say which: make bump VERSION=v0.20.0"; exit 1; }
	@for example in $(EXAMPLES); do \
		grep -q skudra-go/ant' ' $$example/go.mod || continue; \
		echo $$example; \
		modules=github.com/skudra-go/ant@$(VERSION); \
		if grep -q ant/contrib/otel $$example/go.mod; then modules="$$modules github.com/skudra-go/ant/contrib/otel@latest"; fi; \
		(cd $$example && go get $$modules && go mod tidy && go vet ./...) || exit 1; \
	done
