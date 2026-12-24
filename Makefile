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
GITLEAKS_VERSION ?= v8.30.1
TRIVY_VERSION ?= v0.77.0
CHECKOV_VERSION ?= 3.4.15

AWS_REGION ?= us-east-1
AWS_ACCOUNT_ID ?= $(shell aws sts get-caller-identity --query Account --output text)
KO_DOCKER_REPO ?= $(AWS_ACCOUNT_ID).dkr.ecr.$(AWS_REGION).amazonaws.com/njohnstone2
KO_DEFAULTBASEIMAGE ?= public.ecr.aws/lambda/provided:al2023
KO_TAGS ?= $(shell git rev-parse --short HEAD)
IMAGE_REFS ?= $(CURDIR)/image-refs.txt
TEST_SUITE ?= ./...

LOCAL_IMAGE ?= ko.local/aws-watch:$(KO_TAGS)
SCAN_TAG ?= security-scan
LOCAL_SCAN_IMAGE ?= ko.local/aws-watch:$(SCAN_TAG)
LOCAL_EVENT ?= ec2_sg.json
LOCAL_EVENTS_DIR ?= $(CURDIR)/testdata
LOCAL_REGION ?= $(AWS_REGION)
LOCAL_LOG_LEVEL ?= INFO
S3_BUCKET_NAME ?= $(shell $(TF) -chdir=$(TF_DIR) output -raw config_bucket_name 2>/dev/null)
S3_FILENAME ?= config.yaml

# Credentials are supplied at runtime, like `sam local invoke`: env vars when set,
# otherwise the selected profile from ~/.aws (including its SSO cache).
LOCAL_CREDENTIALS ?= $(if $(AWS_ACCESS_KEY_ID),-e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY $(if $(AWS_SESSION_TOKEN),-e AWS_SESSION_TOKEN),-v "$(HOME)/.aws:/root/.aws:ro" -e AWS_PROFILE=$(or $(AWS_PROFILE),default))

.PHONY: help fmt fmt-check mod-verify mod-tidy-check vet lint test test-race test-cover vulncheck check ci \
        build publish local clean tf-fmt tf-fmt-check tf-validate \
        tf-docs actionlint verify install-tools \
        security security-secrets security-iac security-checkov security-image install-security-tools

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

fmt: ## Format Go source
	$(GO) fmt ./...

fmt-check: ## Fail if Go source needs formatting
	@files=$$(gofmt -l .); \
	if [ -n "$$files" ]; then echo "gofmt needed:"; echo "$$files"; exit 1; fi

mod-verify: ## Verify downloaded modules against go.sum
	$(GO) mod verify

mod-tidy-check: ## Fail if go.mod/go.sum need tidying
	$(GO) mod tidy -diff

vet: ## go vet
	$(GO) vet ./...

test: ## Run tests
	$(GO) test -v $(TEST_SUITE)

test-race: ## Race detector
	$(GO) test -race $(TEST_SUITE)

test-cover: ## Coverage report
	$(GO) test -coverprofile=coverage.out $(TEST_SUITE)
	$(GO) tool cover -func=coverage.out | tail -1

check: fmt-check mod-verify mod-tidy-check vet test test-race vulncheck lint ## Local Go gate
ci: check build ## Mirror of the CI validate job

build: ## Build image locally with ko
	GOFLAGS="$(GOFLAGS)" \
	KO_DEFAULTBASEIMAGE="$(KO_DEFAULTBASEIMAGE)" \
		$(KO) build --local -B $(CMD) -t $(KO_TAGS)

publish: ## Build and push image (override KO_TAGS for releases)
	GOFLAGS="$(GOFLAGS)" \
	KO_DOCKER_REPO="$(KO_DOCKER_REPO)" \
	KO_DEFAULTBASEIMAGE="$(KO_DEFAULTBASEIMAGE)" \
		$(KO) build -B $(CMD) -t $(KO_TAGS) --image-refs=$(IMAGE_REFS)

# Runs the real handler through the RIE that ships in provided:al2023
local: build ## Replay a test event with real secrets + Slack
	docker run --rm --platform linux/amd64 \
		$(LOCAL_CREDENTIALS) \
		-e LOG_LEVEL="$(LOCAL_LOG_LEVEL)" -e REGION="$(LOCAL_REGION)" \
		-e S3_BUCKET_NAME="$(S3_BUCKET_NAME)" -e S3_FILENAME="$(S3_FILENAME)" \
		-e EVENT="$(LOCAL_EVENT)" \
		-v "$(LOCAL_EVENTS_DIR):/events:ro" \
		--entrypoint /bin/sh $(LOCAL_IMAGE) -c '\
		/usr/local/bin/aws-lambda-rie /ko-app/aws-watch & \
		until curl -s -o /dev/null http://127.0.0.1:8080/2015-03-31/functions/function/invocations; do sleep 0.1; done; \
		response=$$(curl -sS -X POST http://127.0.0.1:8080/2015-03-31/functions/function/invocations \
		  -H "Content-Type: application/json" --data-binary @/events/$$EVENT); \
		echo "$$response"; \
		case "$$response" in *'"errorMessage"'*) exit 1;; esac'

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

security: security-secrets security-iac security-checkov security-image ## Run all local security scans

security-secrets: ## Scan git history for secrets
	$(TOOLS_DIR)/gitleaks detect --source . --redact --no-banner

security-iac: ## Scan Terraform for misconfigurations
	$(TOOLS_DIR)/trivy config --quiet --severity CRITICAL,HIGH \
		--exit-code 1 --ignorefile .trivyignore $(TF_DIR)

security-checkov: ## Scan Terraform with Checkov (baseline = known findings)
	$(TOOLS_DIR)/checkov-venv/bin/checkov -d $(TF_DIR) --framework terraform \
		--baseline $(TF_DIR)/.checkov.baseline --compact --quiet

security-checkov-append: ## Append new findings to Checkov (baseline = known findings)
	$(TOOLS_DIR)/checkov-venv/bin/checkov -d $(TF_DIR) --framework terraform \
		--create-baseline || true
	jq --indent 4 '.failed_checks |= (sort_by(.file) | map(.findings |= (sort_by(.resource) | map(.check_ids |= sort))))' \
		$(TF_DIR)/.checkov.baseline > $(TF_DIR)/.checkov.baseline.tmp && \
		mv $(TF_DIR)/.checkov.baseline.tmp $(TF_DIR)/.checkov.baseline

security-image: ## Scan built image for critical vulnerabilities
	$(MAKE) build KO_TAGS=$(SCAN_TAG)
	$(TOOLS_DIR)/trivy image --quiet --severity CRITICAL --ignore-unfixed \
		--exit-code 1 $(LOCAL_SCAN_IMAGE)

install-security-tools: ## Install local security scan tools
	mkdir -p $(TOOLS_DIR)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/aquasecurity/trivy/cmd/trivy@$(TRIVY_VERSION)
	python3 -m venv $(TOOLS_DIR)/checkov-venv
	$(TOOLS_DIR)/checkov-venv/bin/pip install --quiet checkov==$(CHECKOV_VERSION)

install-tools: ## Install Go-based dev tools
	mkdir -p $(TOOLS_DIR)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)
	CGO_ENABLED=0 GOBIN=$(TOOLS_DIR) go install github.com/terraform-docs/terraform-docs@$(TERRAFORM_DOCS_VERSION)
