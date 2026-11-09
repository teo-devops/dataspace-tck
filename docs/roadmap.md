# Roadmap

## Done

### v0.1 — protocol, interoperability and integrity

- Engine, plan, report (JSON, Markdown, JUnit), CLI and web service with SSE.
- `PRO` (6 cases): DSP versions and sovereignty negatives without identity.
- `INT` + `DAT` (6 cases): catalog → negotiation → PULL transfer → verified data
  → access revoked on termination, through the EDC Management v4 driver.
- Synthetic source and hash-based verification; redaction of secrets and JWTs;
  anti-SSRF guard.

### v0.2 — the TCK as a counterpart with an identity

So a company can test **a single connector** without a second one next to it,
the TCK becomes the other participant:

- An ephemeral `did:web` per run with an ES256 key, served by the TCK itself and
  withdrawn at the end.
- Its own Credential Service (`presentations/query` with an enveloped VC 2.0
  presentation) and a Credential Issuance Protocol holder that requests
  credentials from **the issuer of the data space under test**. The TCK brings
  no issuer of its own into that data space: its operator admits it like any
  other participant (`IDN:02-01` automates it when the plan carries the
  registration API).
- `CON`: the TCK as a DSP consumer of the provider under test, including the
  sovereignty negative `CON:01-02` (no credentials, no dataset).
- `PRV`: the TCK as a DSP provider and **DCP verifier** of the consumer under
  test, driven through its Management API.
- Proof of DID control (signed challenge or a service in the DID document),
  scoping every plan to the hosts the DID declares.
- A sandbox issuer (`serve -sandbox`) with short-lived VC 2.0 JOSE credentials,
  and the guided case `SBX:01-01` for the IdentityHub side.

### v0.3 — the guided web, PUSH, and bring-your-own data plane

- A four-step wizard (what to test, identity, configuration, run) on top of the
  same API, with live notices («Your turn») over SSE.
- PUSH in both roles: a single-use sink of the TCK when it is the consumer; when
  it is the provider, the data lands in the TCK sink, wherever the connector
  says (DSP), or in your own destination (HTTP server, S3/GCS/R2 presigned URL,
  Azure SAS).
- Transfer types are not fixed by DSP: the web proposes Envoy (PULL) and Bento
  (PUSH), detects the ones your connector's data planes offer, and accepts any
  `*-PULL` / `*-PUSH` name.
- Validated against an EDC 1.0.0-RC1 Minimum Viable Dataspace on KinD and against
  a second scenario with custom Go data planes speaking Data Plane Signaling.

### v0.4 — open source release

- Everything a user sees in English: CLI, API, web, reports, plans and docs. v0.3
  plan keys, CLI flags, API routes and the permit header keep working as aliases.
- Kubernetes-native deployment: `base/` + `overlays/{kind,kind-demo,prod}`, with
  `overlays/prod` as an Argo CD workload (Gateway API with cert-manager TLS,
  single replica, `Recreate`) and CI guards (`scripts/check-manifests.sh`).

## Interoperability findings so far

Testing real connectors surfaced behaviours worth knowing, independent of this tool:

- **PUSH destination, provider side (EDC 1.0.0-RC1).** As a provider, EDC reads
  a PUSH destination **only** from `endpointProperties`, ignoring DSP's
  `endpoint` field. As a consumer it sends both, so EDC-to-EDC works; a
  consumer that follows DSP and only sets `endpoint` leaves an EDC provider
  without a destination. The TCK sends both and records it in the evidence.
- **`dataAddress` in a PUSH start.** DSP 2025-1 puts a `dataAddress` in
  `TransferStartMessage` only for PULL. EDC as a provider also sends it for PUSH
  (echoing the consumer's destination), and EDC as a consumer forwards whatever
  arrives to its data plane's `/started`. Data planes that require an endpoint
  there then fail against a DSP-compliant provider. `PRV:03-01` diagnoses it, and
  `tck_provider.edc_push_compat` makes the TCK imitate EDC to test the rest.
- **Agreement ids.** EDC stores the agreement under an id of its own, different
  from the DSP id the provider sends, and its Management API only accepts its own
  as `contractId`.
- **Unknown holders at the issuer.** An EDC issuer without attestation data for a
  new DID answered 500 (`NullPointerException` in the attestation pipeline)
  instead of rejecting the request.
- **Data Plane Signaling EDRs** name `authorization` what EDC calls
  `access_token`, with the scheme in a separate `authType`; in VC-JWT the subject
  may only be in `sub`. The TCK understands both shapes.

## Next

### v0.5 — the official TCKs as engines

- An `official` level that runs `dsp-tck`, `dcp-tck` and `dps-tck` in their
  official images, at the versions a given EDC release pins, and translates
  their output into the common report.
- dps-tck brings **data-plane-side** verification (pull, push and http), useful
  for custom data planes.
- In the CLI first; in the service, only with per-run isolation.

### v0.6 — agent

- An MCP server over the API: `list_cases`, `run_plan`, `follow`, `report`,
  `delete`.
- Build a plan conversationally («my connector is an EDC at …, the dataset is
  …») and have the agent explain failures from the evidence.

### v0.7 — verifiable report

- The report signed as a verifiable credential (hashes and results, never data):
  a company can prove to another that its connector passed, without the TCK
  storing anything or acting as an authority.

### More connector families

Drivers for other management APIs (Tractus-X EDC, and whatever users ask for).
Each family is a package under `internal/conductor/`. Contributions welcome.
