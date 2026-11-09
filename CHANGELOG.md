# Changelog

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
