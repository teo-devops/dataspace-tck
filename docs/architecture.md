# Architecture

One binary (`dstck`), Go standard library only, serving three uses with the same
engine:

```
                     ┌──────────────── plan (JSON) ────────────────┐
  CLI    dstck run ──┤                                             │
  Web    dstck serve ┤──▶ engine ──▶ cases (PRO · IDN · CON · PRV · SBX · INT · DAT) ──▶ report (JSON · Markdown · JUnit)
  Agent  JSON API ───┘        │            │
                              │            ├── dsp/        DSP straight against the connector
                              │            └── interop/    through a driver, plus data verification
                              │                    │
                              │            conductor/edc   EDC Management API v4
                              └── red/  the only way out to the network (limits + anti-SSRF guard)
```

The Go package and identifier names are in Spanish (the project started that
way); everything a user sees —CLI, API, web, reports, plans— is in English.

## Packages

| Package | Responsibility |
|---|---|
| `caso` | what a case is, its ephemeral context, the evidence and its redaction |
| `plan` | reads the JSON plan and flattens it into keys; marks the secret ones; accepts v0.3 aliases |
| `motor` | ordering by level, dependencies, events, report |
| `red` | HTTP client with limits and the destination guard |
| `dsp` | `PRO` cases: DSP 2025-1 against the connector, without identity |
| `conductor` | the 6-command driver interface and the family registry |
| `conductor/edc` | the EDC Management API v4 family |
| `interop` | `IDN`, `CON`, `PRV`, `SBX`, `INT` and `DAT` cases |
| `datos` | deterministic synthetic stream and on-the-fly verification |
| `informe` | JSON, Markdown, JUnit |
| `servidor` | embedded web, API, SSE and the synthetic source |
| `identidad` | JOSE (ES256/EdDSA), ephemeral `did:web`, resolver with rewrites, Credential Service and issuance holder |
| `contraparte` | the TCK as a DSP 2025-1 consumer with a DCP identity, and its callbacks |
| `proveedor` | the TCK as a DSP 2025-1 provider: synthetic catalog, negotiation, PULL and PUSH transfer, data |
| `sumidero` | single-use PUSH sink that measures what arrives |
| `sandbox` | the test data space issuer (Credential Issuance Protocol) |
| `control` | challenges and permits: proof of DID control and plan scoping |

## The TCK identity

```
plan ─▶ IDN:01-01  key + did:web:<public>:tck:<id>       ─┐ served at <public>/tck/<id>/
        IDN:02-01  holder registration (operator API)     │   did.json
        IDN:03-01  CredentialRequestMessage ─▶ issuer     │   cs/presentations/query
                   CredentialMessage ◀── issuer ──────────┤   cs/credentials
        CON:*      DSP with a self-issued token ─▶ provider
                   provider ─▶ presentations/query ───────┤
                   agreement, events, start ─▶ callback ──┘   dsp/…
```

The public URL is set by whoever deploys it (`dstck serve -public`), never by the
plan. With `run`, the plan provides `tck.public` and `tck.listen` and the TCK
listens only while the run lasts. When it ends, the identity is withdrawn and its
DID no longer resolves.

## The online service

```
dstck serve -public https://tck.example -sandbox
```

| Route | Purpose |
|---|---|
| `GET /api/v1/service` | public URL, whether proof of control is required, the sandbox issuer and its definitions and, in a lab, what a plan needs to reach the connectors |
| `POST /api/v1/challenges` `{did}` | a challenge to prove control of a DID |
| `POST /api/v1/challenges/{id}/verify` `{jwt?}` | by signature (JWT with `nonce` and `aud`) or by a `DataspaceTckChallenge` service in the DID document → `permit` |
| `POST /api/v1/runs` + `X-TCK-Permit` | without a permit, only `protocol`; with one, only hosts the authorised DIDs declare |
| `/sandbox/issuer/did.json`, `/issuance/…` | the sandbox issuer (CIP: `credentials`, `requests/{id}`, `metadata`) |
| `/tck/<id>/…` | DID, Credential Service, DSP and data of each ephemeral identity |

## Adding a case

A `caso.Caso` with a new ID in its group, a `Nivel`, a `Referencia` to the
section it checks, `Depende` if it needs what another case leaves behind, and a
function that returns:

- `nil` → pass;
- `caso.Omitir{…}` → configuration is missing (say which key);
- an error wrapping `caso.ErrSinRespuesta` → the target could not be reached (result «error»);
- any other error → fail, with a message saying **what it expected and what it saw**.

Every request goes out through `red.Pide`, which records it as already-redacted
evidence.

## Adding a connector family

Implement `conductor.Conductor` (catalog, negotiate, negotiation state, transfer,
transfer state, terminate) and register it under a name in `init()`. The plan
picks it with `consumer.driver`.

## API

| Method and route | What it does |
|---|---|
| `GET /api/v1/cases` | the case catalog |
| `POST /api/v1/runs` | starts a plan → `{id, expires}` (202) |
| `GET /api/v1/runs/{id}/events` | SSE: `notice` while a case runs (`start`, and `guided` with what the person has to do), `case` per result and one `end`. A late subscriber receives what was already seen plus the last notice |
| `GET /api/v1/runs/{id}[?format=md\|junit]` | the report (202 while running) |
| `DELETE /api/v1/runs/{id}` | forgets it now |
| `POST /api/v1/transfer-types` | asks the consumer under test which transfer types its data planes offer |
| `GET\|HEAD /api/v1/source?seed=&bytes=` | deterministic synthetic stream |

The `id` is random (96 bits) and is the report's only key: there are no
accounts. An agent uses exactly this API; an MCP server wrapping it is on the
roadmap.

The v0.3 routes (`/api/v1/ejecuciones`, `/api/v1/retos`, `/api/v1/casos`…), the
`X-TCK-Permiso` header and the Spanish plan keys and CLI flags are still accepted
as aliases.
