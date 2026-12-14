# Changelog

## Unreleased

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
