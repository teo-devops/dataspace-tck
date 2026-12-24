# EDC 1.0.0: impact on dataspace-tck and production

Measured on 24 December 2026. Sources: `gh release list` on eclipse-edc and
eclipse-dataspacetck, `git log/diff v1.0.0-RC4..v1.0.0` in the Connector fork,
the TCK source at `main` (470e7ab), and `deploy/verify.sh` against production.

## Upstream

| Component | Before | Now |
|---|---|---|
| EDC Connector, IdentityHub | 1.0.0-RC4 (frozen base `-RC4-1`) | **1.0.0** (18-Dec), via RC5–RC9 |
| Management API | v4 4.1.0, v5 5.0.0 | v4 **4.4.0**, v5 **5.4.0** (same paths) |
| dsp-tck pinned by EDC | 1.0.2 | 1.0.3 (latest 1.0.3) |
| dcp-tck pinned by EDC | 1.2.1 | 1.2.2 (latest **1.3.1**) |
| dps-tck pinned by EDC | 1.3.0 | 1.3.3 (latest **1.4.0**) |

## Production (dataspacetck.eu)

`deploy/verify.sh dataspacetck.eu <ip>`: all 11 checks pass. v0.5.2, TLS valid,
HSTS/CSP/XFO present, 8080 and 2375 closed, 27 cases (6 protocol, 4 identity,
6 consumer, 5 provider, 3 interop, 3 integrity), sandbox issuer DID document
with `authentication`, `assertionMethod` and `capabilityInvocation`.

The service does not depend on EDC at runtime: it is a counterpart. What EDC 1.0.0
changes is what connectors under test answer.

## Contract by contract

| EDC 1.0.0 change | TCK | Result |
|---|---|---|
| DCP: `jti` and `iat` required in self-issued tokens (#6267) | all tokens carry both | compatible |
| DCP: key must be in the matching relationship: `capabilityInvocation` for SI tokens, `authentication` for VPs, `assertionMethod` for VCs (#6311) | TCK and sandbox DID documents list the key in all three | compatible |
| DSP: unauthorized on negotiation/transfer is **404**, catalog keeps 401 (#6222) | `PRO:02-01`/`02-02` hit the catalog (expect 401/403); `PRO:03-01` accepts 404 | compatible |
| DSP: state conflicts are **400** instead of 409 (#6222) | provider retried a premature completion only on 409 | **fixed** (d096ab3) |
| DSP: **503** for «not yet»: message ahead of its ack (#6248), leased entity (#6217), token not verifiable now (#6226), completion while consumer not ready (#6272) | provider gave up on any non-2xx | **fixed** (d096ab3): up to 10 retries, fresh token each |
| DSP: retried messages recognised by `urn:uuid` `@id` (#6281) | TCK messages carry no `@id` | no effect; optional improvement |
| Mgmt v4: `rightOperand` as `{"@id": …}` rejected (#6164) | driver forwards the provider's policy as is | compatible unless a provider publishes `@id` operands |
| Mgmt v4: `CatalogRequest` → `edc:CatalogRequest`, `paginationQuery` (#6317, #6313) | sends `@type: CatalogRequest` with the v2 context, `querySpec` limit 100 | compatible; catalogs > 100 datasets need pagination (P2) |
| Mgmt v4: GET `/dataplanes` keeps `allowedTransferTypes` | driver reads that field | compatible |
| Mgmt: OAuth2 audience validated when configured (#6366) | plans with OAuth2 must request the right audience | document (P2) |
| Setting `web.http.protocol.virtual` → `edc.dsp.callback.virtual` (#6331) | not used by the TCK | affects scenarios |

## Outside the TCK

| Repo | Finding | Priority |
|---|---|---|
| dataspace-dataplane-kit (and bento/envoy, which embed it) | registration sends `transferTypes`; EDC 1.0.0 reads `profiles` (#6196). A data plane would register with **no transfer types** and never be chosen | **P0** before moving any scenario to 1.0.0 |
| dataspace-edc-launchers, Connector/IdentityHub forks | frozen at 1.0.0-RC4-1 | P1: re-freeze (ciclo-dataspace phase 0) |
| scenarios | `web.http.protocol.virtual` renamed; `edc.iam.accesstoken.claims.required` defaults to true | P1 with the re-freeze |

## Actions

1. **P1** Merge PR `fix/edc-1.0.0-503-retry` after running `plans/kind-mvd-tck-provider*.json`
   against a 1.0.0 consumer (AGENTS.md §6), then release v0.5.3 and bump `tck_version`.
2. **P0** dataplane-kit: send `profiles` (keep `transferTypes` while RC4-1 is still deployed), tag, bump bento/envoy.
3. **P1** Re-freeze EDC at 1.0.0 and rebuild launchers; it unblocks the 1.0.0 scenario for step 1.
4. **P2** `official` level: dcp-tck 1.3.1 and dps-tck 1.4.0 are ahead of what EDC 1.0.0 pins.
5. **P2** Pagination in the EDC driver for catalogs > 100 datasets (`Edc-Pagination-Next`).
6. **P2** `urn:uuid` `@id` on messages the TCK sends, so EDC deduplicates retries.
