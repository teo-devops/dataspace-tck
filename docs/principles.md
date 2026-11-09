# Principles

The TCK tests data spaces, so it behaves like a participant of one. If it did not
meet what it requires from connectors, its report would be worthless.

## 1. It retains no data

- **Transferred data is never stored.** It is read as a stream, its size and
  SHA-256 are computed and it is discarded (`internal/datos`). Of the content,
  only the first 64 KiB are looked at, in memory, when the plan asks to search
  for a text.
- **The report does not contain the data**, only its hash.
- **Secrets never leave**: API keys (`….headers.*`), EDR tokens and any JWT are
  redacted in the evidence and in the report's configuration. A test enforces it
  (`internal/caso/caso_test.go`).
- **As a service**, a run lives in memory until it is deleted (`DELETE`) or
  expires (15 minutes by default). No disk, no database and no plan logging: the
  log only counts runs, not their content.
- **Synthetic source**: to test transfers without real data, the TCK serves a
  deterministic stream (`/api/v1/source?seed=…&bytes=…`) and knows its hash
  without ever having written it.

## 2. Sovereignty: what must NOT happen is tested too

In a data space it matters as much that data reaches whoever should get it as
that it reaches nobody else. Every level has its negative cases:

| Case | What must not happen |
|---|---|
| `PRO:02-01` | handing the catalog to an unidentified caller |
| `PRO:02-02` | accepting a token without a verifiable signature |
| `PRO:03-01` | revealing whether someone else's negotiation exists |
| `CON:01-02` | showing a dataset to a caller that presents no credential |
| `DAT:01-01` | serving the data without the EDR token |
| `DAT:01-03` | still serving it once the transfer has been terminated |

## 3. Mapping to IDSA and DSSC (indicative, endorsed by neither)

| Building block (DSSC) / concept (IDSA RAM) | What tests it here |
|---|---|
| Data exchange APIs / Trusted data exchange | DSP 2025-1 directly (`PRO`) and the full cycle between connectors (`INT`) |
| Publication & discovery | catalog and offers (`INT:01-01`, `CON:01-01`) |
| Access & usage policies and enforcement | negotiation to agreement (`INT:02-01`); access revoked on termination (`DAT:01-03`) |
| Identity & attestation management | rejection of anonymous callers and forged tokens (`PRO:02-*`); the TCK's own DCP identity (`IDN`) |
| Provenance & traceability | per-case evidence and the data hash; a report signed as a verifiable credential (roadmap) |
| Technical interoperability | drivers per connector family; one plan against different implementations |

The TCK **does not hold data, does not broker and is not a trust authority**: it
issues no data space credentials for anyone. Its identity is that of a
**single-use** test participant: a new `did:web` and key on every run, and
credentials that only the data space's own issuer can give it, after its operator
has admitted it. When the run ends, key, DID and credentials are gone.

## 4. Test trust, and test trust only

The sandbox issuer issues to anyone who proves control of their DID —the
self-issued token in their request proves it—, with one week of validity and a
`name` that says it comes from the sandbox. A company trusts it **in a test
connector** to test without asking anyone for permission; never in a production
one. Its key lives in memory: if the service restarts, its credentials no longer
verify.

## 5. Safe on other people's networks

As a service, the TCK calls URLs written by strangers. By default it does not
connect to private, loopback or link-local addresses, and it checks this against
the already-resolved IP (`internal/red`). A private deployment that has to test
internal connectors opens it explicitly with `-private-network`.

Moreover, for anything beyond the anonymous protocol probe, the tester has to
**prove control of the DID** under test: by signing a challenge with its key or
by publishing it in its DID document. That permit only allows pointing at the
hosts the DID itself declares.

## 6. Results you can argue about

Every case states which section of which specification it checks (`reference`),
and every result carries the evidence that justifies it: the request, the status
code and the response, already redacted. A «fail» without evidence would be an
opinion.

- **fail**: the connector did something different from what the reference requires.
- **error**: the TCK could not evaluate it (it could not reach it, or a TCK bug).
  It says nothing about the connector.
- **skipped**: configuration is missing, or a case it depends on did not pass.
