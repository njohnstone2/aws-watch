# Changelog

All notable changes to this project are documented here. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- Generic `destinations` configuration with pluggable adapters for Slack, Discord, Grafana Oncall, GoAlert, and Splunk On-Call (VictorOps). Each destination declares `type`, `enabled`, `sources`, and `secret-ref`; optional `url` is supported for GoAlert. Setup guides added under `docs/`.
- Terraform variables `create_discord_webhook_secret`, `create_goalert_secret`, and `create_victorops_secret` (all default `false`) to optionally provision placeholder Secrets Manager secrets with scoped IAM; `create_slack_token_secret` (default `true`) is unchanged. Secret version resources ignore out-of-band value changes.
- Non-fatal notification failures emit a `aws-watch/NotificationFailures` CloudWatch EMF metric dimensioned by `DestinationType`.
- Optional S3 remote Terraform state backend: example backend override and backend-config files, a least-privilege IAM policy example, and a setup/migration guide in `docs/terraform-backend.md`. Native S3 state locking requires Terraform >= 1.10.0; CI validation continues to use `terraform init -backend=false`.
- CI security gate: a reusable `security.yml` runs gitleaks over full git history and Trivy Terraform misconfiguration scans, and ECR publishing is now gated on it alongside app and Terraform validation.
- Container image supply chain: the ko-built image is Trivy-scanned for CRITICAL vulnerabilities before publish, a signed SLSA build-provenance attestation is generated from the published digest, and `gh attestation verify` confirms it immediately. `make publish` records the digest via `--image-refs`.
- PR dependency-review check (fails on high-severity dependency additions) and Dependabot config for Go modules, GitHub Actions, and Terraform root and module directories.
- Daily scheduled scans of the published `:latest` image and Go dependencies (`govulncheck`), with manual dispatch.
- Checkov Terraform scan alongside Trivy, with `deploy/terraform/.checkov.baseline` recording pre-existing findings so only new misconfigurations fail CI.
- `make security` runs secret, Trivy IaC, Checkov IaC, and image scans locally with pinned gitleaks/trivy/checkov tools (`make install-security-tools`).
- `.trivyignore` records two reviewed, time-boxed exceptions: mutable ECR tags required by the `latest` tag and private mirror re-sync, and SSE-S3 encryption of the config bucket.

### Changed

- The handler receives dependencies and configuration through a `handlerDeps.handle` method instead of package-level function seams: the S3 config client, Secrets Manager client, and HTTP client are created at startup. Environment variables and logger setup (`setLogger`) are read once in `main()` before client initialization so startup failures emit JSON logs, with `bucketName` and `filename` passed via `handlerDeps`. The Lambda invocation context is threaded into S3, Secrets Manager, and all downstream HTTP calls.
- Raw CloudTrail and EKS events are normalized once into a source-agnostic `Notification` and dispatched through a `Notifier` registry driven by generic `Destination` config. Each distinct `secret-ref` is resolved once per invocation from Secrets Manager; missing or failed secrets fail only that destination.
- No send retries or backoff were added; webhook adapters share `postJSON` with a 10s HTTP timeout. Notification failures remain logged and non-fatal and emit the `aws-watch/NotificationFailures` EMF metric. The Terraform secrets IAM policy is scoped to explicitly created secret ARNs and kept as a heredoc for easy reuse.
- `NewSecretsClient` returns an error instead of calling `log.Fatal`. Startup failures (including `NewConfigClient` and `NewSecretsClient`) exit in `main()`; request-path failures are returned from the handler.
- Minimum Go version raised to 1.27.5 to resolve standard library vulnerability findings; Terraform minimum raised to 1.10 for native S3 state locking.
- `make check` and the app validation job now include the race detector and module integrity checks (`go mod verify` and `go mod tidy -diff`).
- Workflows use floating action refs so patches arrive automatically, with concurrency groups, per-job timeouts, and `persist-credentials: false` on every checkout.
- The image vulnerability gate targets CRITICAL only: the AWS-managed AL2023 base image currently reports HIGH findings, which remain visible in job logs and via ECR scan-on-push. Tighten the gate once that base image is refreshed.

### Removed

- **BREAKING:** legacy `notifiers` config blocks (`slack:` and `grafana-oncall:`), the `webhook-url` config field, and the implicit `slack_token` default for Slack destinations. All destination credentials must now live in Secrets Manager and be referenced via `secret-ref`. Migrate existing S3 subscriber configs before upgrading.
- The package-level `newConfigProvider`, `newSecretProvider`, and `postSlack` test seams (along with `useFakeConfig` and `TestHandler_ConfigInitFailure`, since S3 client init now runs in `main()`). Tests now inject fakes and use `httptest` for Slack posts.
- The unused `.github/actions/authenticate-aws` composite action.

## [0.3.0] - 2026-12-10

### Added

- EKS audit event support: per-cluster CloudWatch Logs subscription filters for mutating audit verbs, scoped Lambda invoke permissions (`eks_cluster_names`), and a replay fixture at `testdata/eks_audit.json` (#3).
- Subscriber configuration in S3 (`config/example.yaml`, `s3_config_content`) with per-subscriber notifiers and event-source filters. Channel IDs and Grafana webhook URLs live in this config (#3).
- Grafana Oncall notifier alongside Slack, including message builders for CloudTrail and EKS events (#3).
- S3 config bucket hardening: full public access block and default SSE-S3 encryption; IAM read policy scoped to the config object (#3).
- Terraform-managed image seeding: the `bsquare-corp/skopeo2` provider copies `source_repository:image_tag` from Public ECR into the private `aws-watch` repository, and Lambda is pinned to the copied digest via `aws_ecr_image` (#15).
- `lambda_architecture` variable (`x86_64` or `arm64`) matching the source image (#15).
- CI publishes a moving `latest` plus a short-SHA tag on `main` and version tags on `v*` pushes (#15).
- Go tests for the handler, config loader, Secrets Manager client, and Slack/Grafana message builders using mocks and `httptest` (#3, #12).

### Changed

- **BREAKING:** only `slack_token` remains in Secrets Manager; the `slack_channel_id` secret was removed and its IAM policy narrowed from `secret:*` to the token's ARN (#3).
- The handler now routes each event to matching subscribers and notifiers, producing one notification per event per subscriber (#3).
- Deployment is now a single `terraform apply`: Terraform creates the private ECR repository, copies the published image, and then creates Lambda. No Docker, Skopeo CLI, or manual image copy is required (#15).
- The private ECR repository uses mutable tags so the moving `latest` tag can be refreshed; `force_delete` lets `terraform destroy` clear remaining images (#15).
- ko is the only image builder; the SAM template and Dockerfile were removed. `make local` replays `testdata/*.json` through the Lambda Runtime Interface Emulator (#12).
- CI validation is split into reusable `validate-app` and `validate-terraform` workflows; ECR publishing is gated on validation, with pinned actions and least-privilege OIDC permissions (#11).
- `make check` now includes linting; the Makefile gained explicit build, publish, and local replay targets (#11, #12).
- AWS provider upgraded to `~> 6.0`; `deploy/terraform/README.md` regenerated with `terraform-docs` (#9, #3, #15).

### Removed

- SAM template, `deploy/sam/` files, and Dockerfile (#12).
- ECR pull-through cache rule and the `image_repo` / `create_ecr_pullthrough_cache` variables (#15).
- `slack_channel_id` secret and its Terraform resource (#3).
- Unused `GetAwsSecrets` / `BatchGetSecretValue` code

### Fixed

- README deployment steps renumbered after the manual image-copy step was removed (#15).

## Migration notes

- Move channel IDs from the removed `slack_channel_id` secret into each subscriber's `slack.channel-id` field in the S3 config.
- Remove `image_repo` and `create_ecr_pullthrough_cache` from existing tfvars files.
- Set `image_tag` to a version tag instead of `latest` if you want a pinned release rather than tracking the newest published image.
