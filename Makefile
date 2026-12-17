BRANCH  := $(shell git branch --show-current)
VERSION := $(shell git describe --tags 2>/dev/null)

GOLANGCI_LINT_VERSION ?= v2.15.0
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable
MYSQL_URL    ?= mysql://root:root@localhost:3306/dbengine
MARIADB_URL  ?= mysql://root:root@localhost:3307/dbengine
ORACLE_URL   ?= oracle://dbengine:dbengine@localhost:1521/FREEPDB1

# files whose "version" follows the release tag; the plugin launcher downloads that release
VERSION_FILES := plugins/dbengine/.claude-plugin/plugin.json plugins/dbengine-directory/.claude-plugin/plugin.json \
	plugins/dbengine-gemini/gemini-extension.json server.json
PLUGIN_LAUNCHER := plugins/dbengine/scripts/dbengine-mcp.sh plugins/dbengine-gemini/scripts/dbengine-mcp.sh

define increment
	$(eval v := $(shell git describe --tags --abbrev=0 --match 'v[0-9]*' | sed -Ee 's/^v|-.*//'))
	$(eval n := $(shell echo $(v) | awk -F. -v OFS=. -v f=$1 '{ $$f++ } 1'))
	@perl -0777 -pi -e 's/("version":\s*")[^"]*"/$${1}$(n)"/' $(VERSION_FILES)
	@perl -pi -e 's/^VERSION="v[^"]*"/VERSION="v$(n)"/' $(PLUGIN_LAUNCHER)
	@git diff --quiet -- $(VERSION_FILES) $(PLUGIN_LAUNCHER) || \
		git commit -m "version $(n)" -- $(VERSION_FILES) $(PLUGIN_LAUNCHER)
	@git tag -a v$(n) -m "Bumped to version $(n), $(m)"
	@git push
	@git push --tags
	@echo "Updating version $(v) to $(n)"
endef

.PHONY: all help check fmt fmt-check vet test test-db test-other test_cover tests lint generate \
	examples codegen-example languages x402 x402-image db-up db-up-all db-down wiki dep git patch minor release

all: git patch ## commit with message m="...", push and tag a new patch version

help: ## list targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

## ---- development -----------------------------------------------------------

check: fmt-check vet test ## gofmt check, go vet and unit tests

fmt: ## format all Go files
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "not gofmt-ed:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

test: ## unit tests; database tests run only when DATABASE_URL, MYSQL_URL or ORACLE_URL is set in your shell
	go test -race ./...

tests: test

test_cover: ## unit tests with coverage report
	go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

test-db: examples ## all tests and examples against $(DATABASE_URL) (see docker-compose.yml)
	DATABASE_URL="$(DATABASE_URL)" EXCEL_TEST_PG_URL="$(DATABASE_URL)" go test -race -count=1 ./...

test-other: ## MySQL, MariaDB and Oracle tests (start them with make db-up-all)
	MYSQL_URL="$(MYSQL_URL)" go test -count=1 ./dbEngine/mysql/...
	MYSQL_URL="$(MARIADB_URL)" go test -count=1 ./dbEngine/mysql/...
	ORACLE_URL="$(ORACLE_URL)" go test -count=1 ./dbEngine/oracle/...
	go run ./examples/multidb -driver mysql -url "$(MYSQL_URL)"
	go run ./examples/multidb -driver oracle -url "$(ORACLE_URL)"

lint: ## golangci-lint (installs the pinned version when missing)
	@command -v golangci-lint >/dev/null || go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	golangci-lint run ./...

generate: ## rebuild quicktemplate files of the code generator
	go generate ./generators/...

examples: ## run every example against $(DATABASE_URL)
	cd examples/quickstart && DATABASE_URL="$(DATABASE_URL)" go run .
	cd examples/migrations && DATABASE_URL="$(DATABASE_URL)" go run .
	cd examples/codegen && DATABASE_URL="$(DATABASE_URL)" go run .
	cd examples/codegen-sqlite && go run .
	go run ./examples/multidb -driver sqlite -url file:multidb.db

codegen-example: ## regenerate the generated code of examples/codegen and examples/codegen-sqlite
	cd examples/codegen && go run ../../cmd/generate_db -src_path cfg -dst_path ./db
	cd examples/codegen-sqlite && rm -f shop.db && go generate

db-up: ## start PostgreSQL in Docker
	docker compose up -d --wait

languages: ## regenerate, build and run the C#, Rust, Kotlin, C++ and Python examples (needs dotnet, cargo, gradle, SOCI, python3)
	cd examples/languages && ./generate.sh
	cd examples/languages/csharp && dotnet run
	cd examples/languages/rust && cargo run
	cd examples/languages/kotlin && gradle --no-daemon run --args="$$PWD/../shop.db"
	cd examples/languages/cpp && cmake -S . -B build && cmake --build build && ./build/shop ../shop.db
	cd examples/languages/python && python3 main.py

x402: ## vet and test x402pay and its server (own module)
	cd x402pay && go vet ./... && go test -race -count=1 ./...

x402-image: ## build the Docker image of x402pay/cmd/x402-server
	docker build -f x402pay/cmd/x402-server/Dockerfile -t dbengine-codegen .

db-up-all: ## start PostgreSQL, MySQL, MariaDB and Oracle in Docker
	docker compose --profile all up -d --wait

db-down:
	docker compose --profile all down -v

wiki: ## publish docs/ to the GitHub wiki
	scripts/publish-wiki.sh

dep:
	go mod tidy
	go mod download

## ---- release -------------------------------------------------------------

git:
	git add .
	git commit -m "$m"
	git push -u origin ${BRANCH}

patch: ## tag and push the next patch version
	$(call increment,3)

minor: ## tag and push the next minor version
	$(call increment,2)

release: dep check git patch ## tidy, check, commit with m="...", push and tag
