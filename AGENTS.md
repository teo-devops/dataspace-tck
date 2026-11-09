# Repository contract

These rules apply to every change, by people or by coding agents.

## 1. The TCK retains no data

No change may write the transferred data, the plan or the report to disk in
service mode, or keep anything between runs. If a feature needs that, it does not
go in. See `docs/principles.md`.

## 2. No secret leaves

Every request goes through `red.Pide`, which records redacted evidence. A new key
that carries a secret must match `plan.EsSecreta`. A token that appears during a
run is registered with `cx.Secreto`. The test `internal/caso/caso_test.go` is
never weakened.

## 3. Standard library only

No external dependencies. The service receives input from strangers and calls
their URLs: every dependency is attack surface. If one is needed, the PR
justifies it.

## 4. A case says what it checks and why it fails

- ID `GROUP:NN-NN`, unique and stable: a published ID never changes meaning.
- `Referencia` points to the specification section or behaviour.
- The failure message says **what it expected and what it saw**.
- What is not the connector's fault is not a «fail»: use `caso.Omitir` or
  `caso.ErrSinRespuesta`.

## 5. Upstream groups are not reused

`MET`, `CAT`, `CN`, `TP`, `CP_*`… belong to eclipse-dataspacetck. Ours are `PRO`,
`IDN`, `CON`, `PRV`, `SBX`, `INT`, `DAT` and whatever comes next.

## 6. Every change is validated against a real connector

`go test` is not enough for a new case: it is run against a scenario (a KinD data
space works) and the PR says against what and with which result.

## 7. Production carries no lab flags

`overlays/prod` is what Argo CD deploys as a public service: no
`-private-network`, `-no-control`, `-did-http` or `-search-domain`, no
`Namespace` or RBAC of its own, and the image pinned to a semver tag.
`scripts/check-manifests.sh` checks it in CI; it is not relaxed.

## 8. What users see is in English, and compatible

CLI, API, web, reports, plans and docs are in English. A v0.3 name (plan key,
flag, route, header) that has an English replacement keeps working as an alias
until a major version says otherwise.

## Commands

```sh
go vet ./... && go test ./...
go build -o dstck ./cmd/dstck
scripts/check-manifests.sh
TCK_API_KEY=… TCK_ADMIN_SECRET=… ./dstck run -plan plans/kind-mvd.json
```
