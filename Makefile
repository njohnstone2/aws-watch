.DEFAULT_GOAL := help

GO   ?= go
KO   ?= ko
TF   ?= terraform
CMD  := github.com/njohnstone2/aws-watch/cmd/aws-watch
TF_DIR := $(CURDIR)/deploy/terraform
TOOLS_DIR := $(CURDIR)/bin

# Development tool versions
GOLANGCI_LINT_VERSION ?= v2.15.0
GOVULNCHECK_VERSION ?= v1.10.0
ACTIONLINT_VERSION ?= v1.7.12
TERRAFORM_DOCS_VERSION ?= v0.25.1

AWS_REGION ?= us-east-1
AWS_ACCOUNT_ID ?= $(shell aws sts get-caller-identity --query Account --output text)
KO_DOCKER_REPO ?= $(AWS_ACCOUNT_ID).dkr.ecr.$(AWS_REGION).amazonaws.com/njohnstone2
KO_DEFAULTBASEIMAGE ?= public.ecr.aws/lambda/go:1
KO_TAGS ?= $(shell git rev-parse --short HEAD)
TEST_SUITE ?= ./...

.PHONY: help fmt fmt-check vet lint test test-race test-cover vulncheck check ci \
        build publish clean sam-build sam-local tf-fmt tf-fmt-check tf-validate \
        tf-docs actionlint verify install-tools

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

fmt: ## Format Go source
	$(GO) fmt ./...

fmt-check: ## Fail if Go source needs formatting
	@files=$$(gofmt -l .); \
	if [ -n "$$files" ]; then echo "gofmt needed:"; echo "$$files"; exit 1; fi

vet: ## go vet
	$(GO) vet ./...

test: ## Run tests
	$(GO) test -v $(TEST_SUITE)

test-race: ## Race detector
	$(GO) test -race $(TEST_SUITE)

test-cover: ## Coverage report
	$(GO) test -coverprofile=coverage.out $(TEST_SUITE)
	$(GO) tool cover -func=coverage.out | tail -1

check: fmt-check vet test vulncheck ## Local Go gate
ci: check build ## Mirror of the CI validate job

build: ## Build image locally with ko
	GOFLAGS="$(GOFLAGS)" \
	KO_DEFAULTBASEIMAGE="$(KO_DEFAULTBASEIMAGE)" \
		$(KO) build --local -B $(CMD) -t $(KO_TAGS)

publish: ## Build and push image (override KO_TAGS for releases)
	GOFLAGS="$(GOFLAGS)" \
	KO_DOCKER_REPO="$(KO_DOCKER_REPO)" \
	KO_DEFAULTBASEIMAGE="$(KO_DEFAULTBASEIMAGE)" \
		$(KO) build -B $(CMD) -t $(KO_TAGS)

tf-fmt: ## Format Terraform
	$(TF) -chdir=$(TF_DIR) fmt -recursive

tf-fmt-check: ## Check Terraform formatting
	$(TF) -chdir=$(TF_DIR) fmt -check -recursive

tf-validate: ## Init (no backend) + validate Terraform
	$(TF) -chdir=$(TF_DIR) init -backend=false -input=false
	$(TF) -chdir=$(TF_DIR) validate

tf-docs: ## Regenerate Terraform README
	$(TOOLS_DIR)/terraform-docs markdown table --output-file README.md \
		--output-mode inject $(TF_DIR)

verify: check lint tf-fmt-check tf-validate actionlint ## Full pre-PR gate

clean: ## Remove generated files
	rm -f coverage.out

vulncheck:
	$(TOOLS_DIR)/govulncheck $(TEST_SUITE)

lint:
	$(TOOLS_DIR)/golangci-lint run ./...

actionlint: ## Lint workflows
	$(TOOLS_DIR)/actionlint .github/workflows/*.yml

install-tools: ## Install Go-based dev tools
	mkdir -p $(TOOLS_DIR)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/terraform-docs/terraform-docs@$(TERRAFORM_DOCS_VERSION)
