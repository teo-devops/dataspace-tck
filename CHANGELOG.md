# Changelog

## Unreleased

- EDC 1.0.0: as a provider, the TCK retries a DSP message the consumer answers
  with 503 (EDC's «not yet»: a message ahead of its acknowledgement, a leased
  entity, a token it could not verify now), with a fresh self-issued token each
  time. A premature `TransferCompletionMessage` is also retried on 400 and 503,
  the codes EDC 1.0.0 uses where earlier releases answered 409.

- `deploy/`: a shape outside Oracle's Always Free needs `paid_until`, the day from
  which OCI stops it; tenancy quotas as code (`stacks/oci-guardrails`).
- `deploy/`: any provider. `make existing` takes a server Terraform did not make,
  hosts without a cloud firewall get their own, and `make verify` checks the
  service from outside.

## v0.5.2

- The published image is multi-architecture: `linux/amd64` and `linux/arm64`
  (Oracle A1, Raspberry Pi, Apple silicon).
- `deploy/`: `auth` variable for OCI session tokens; `make inventory` refuses to
  leave an empty inventory.
- `deploy/`: Terraform and Ansible for the online service on a VM. Oracle Cloud
  Always Free today (`modules/oci-host`, state in Object Storage with locking);
  a host contract so another cloud is a new module, not a new playbook. Ansible
  hardens the host, installs Docker and Tailscale, and deploys `deploy/compose`
  at the pinned tag. CI runs `terraform test` with a mocked provider and the
  playbook's syntax check.
- `serve -support-url <https URL>`: shows a «Support the project» link in the web
  footer and returns it as `support` in `/api/v1/service`. Off by default; only
  absolute `https://` URLs are accepted. Compose: `TCK_SUPPORT_URL`. Funding
  strategy: [`docs/funding.md`](docs/funding.md).

## v0.5.1

- Web: the blog's brand, a cover-style header and author links in the footer.

## v0.5.0

- Web redesigned around the two endpoints, with self-hosted fonts.
- `deploy/compose` hardened for a small VM, security headers aligned, and a
  runbook for Oracle Cloud Always Free.

## v0.4.0 — first public release

- Everything users see is in English: CLI, JSON API, web, reports, plans and docs.
  - Plan keys: `provider.*`, `consumer.*`, `transfer.*`, `expected.*`, `issuer.*`,
    `tck_provider.*`, `push.*`… The v0.3 Spanish keys are still accepted as aliases.
  - Levels: `protocol`, `identity`, `consumer`, `provider`, `interop`, `integrity`.
    Statuses: `pass`, `fail`, `skipped`, `error`.
  - API under `/api/v1/runs`, `/cases`, `/challenges`, `/service`,
    `/transfer-types`, `/source`; header `X-TCK-Permit`. The v0.3 routes and
    header still work.
  - CLI: `cases`, `-format`, `-output`, `-addr`, `-public`, `-private-network`,
    `-no-control`, `-search-domain`, `-retention`, `-concurrency`. The v0.3 flags
    are aliases.
  - The sandbox issuer DID ends in `:sandbox:issuer` (was `:sandbox:emisor`), and
    the synthetic records use English field names, so their hashes changed.
- Kubernetes-native deployment: `base/` + `overlays/{kind,kind-demo,prod}`, with
  `overlays/prod` ready for Argo CD (Gateway API + cert-manager TLS).
- CI checks rendered manifests (`scripts/check-manifests.sh`).

Earlier versions (v0.1–v0.3) were developed privately; see [`docs/roadmap.md`](docs/roadmap.md).
