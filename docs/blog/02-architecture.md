---
title: "One Go binary, zero dependencies, nothing retained"
series: dataspace-tck
part: 2
cover: covers/02-architecture.png
---

# One Go binary, zero dependencies, nothing retained

*Part 2 of the dataspace-tck series.*

A tool that tests data spaces has to behave like a good participant of one. If it
kept copies of the data it moves, leaked the tokens it receives, or could be used to
probe someone else's network, its reports would be worthless. Those constraints
shaped the architecture more than any feature did.

![One binary, nothing retained](img/02-architecture.png)

## One binary, three front-ends, one engine

`dstck` is a single statically linked Go binary. The same engine serves three ways
of using it:

- `dstck run -plan plan.json` — a one-shot run from the command line or a CI job;
- `dstck serve` — a web wizard and a JSON API for people and agents;
- the JSON API itself, which the web uses and which any agent or script can call.

All three take the same **plan**: a JSON document that says which connector to test,
how to reach it and which cases to run. The plan is flattened into dotted keys
(`provider.dsp`, `consumer.headers.X-Api-Key`), the same shape as the
`dataspacetck.*` properties of the official TCKs. Each case asks for the keys it
needs; if one is missing, the case is **skipped** and says which.

The **engine** orders cases by level —protocol, identity, consumer, provider,
interop, integrity—, respects their dependencies (no point checking the data if
the negotiation failed), and streams each result live over Server-Sent Events.

## Seven groups of cases

| Group | What it checks |
|---|---|
| `PRO` | DSP 2025-1 against the connector, with no identity: versions, errors, and what it must refuse |
| `IDN` | the TCK gets an identity in the data space (did:web + DCP credentials) |
| `CON` | with that identity, the TCK is the consumer of the provider under test |
| `PRV` | with that identity, the TCK is the provider of the consumer under test |
| `SBX` | the participant's IdentityHub obtains credentials from the TCK's sandbox issuer |
| `INT` | two real connectors complete catalog, negotiation and transfer |
| `DAT` | the data arrives complete, with the right token, and stops when the transfer ends |

IDs follow the `GROUP:NN-NN` grammar of the official TCKs, but the groups are our
own: one identifier must never mean two different tests.

## The only way out: a network guard

Run as a public service, the TCK calls URLs written by strangers. That is a
server-side request forgery risk by design, so every outgoing request goes through
one function, `red.Pide`, which:

- refuses private, loopback and link-local destinations —checked on the resolved
  IP, so a DNS name pointing at `10.0.0.1` does not slip through—, unless the
  operator explicitly starts a private lab with `-private-network`;
- applies size and time limits;
- records the request and response as evidence, with API keys, EDR tokens and any
  JWT already redacted.

A test in the repository fails if a secret from the plan ever shows up in the
evidence.

On top of that, anything beyond the anonymous protocol probe requires **proof of
control of the DID** under test —signing a challenge with one of its keys, or
publishing it in its DID document—, and the resulting permit only lets the plan
point at hosts that DID declares.

## Nothing written to disk

- **Data** is read as a stream, its size and SHA-256 computed on the fly, and
  discarded. Only the first 64 KiB are kept in memory, and only if the plan asks
  to search for a text.
- **Reports** live in memory until you delete them or they expire (15 minutes by
  default). No database, no plan logging: the log counts runs, not their content.
- **Identities** —the TCK's `did:web`, its key and its credentials— die with the run.
- For tests without real data, the TCK serves a **deterministic synthetic stream**
  (`/api/v1/source?seed=…&bytes=…`) whose hash it knows without ever having written it.

## Zero dependencies, on purpose

The repository has no `require` line in `go.mod`, and CI fails if one appears.
JOSE signatures (ES256, EdDSA), `did:web` resolution, the DCP Credential Service,
the DSP state machines, the SSE stream and the web UI are all written against the
Go standard library. A service that receives input from strangers and calls their
URLs should have as little attack surface as possible; each dependency is a
decision that has to be justified in its pull request.

The result is a distroless image of about 10 MB that runs as non-root with a read-only
filesystem.

## Why it matters if you are adopting a data space

- **GDPR-friendly by construction**: no copies of your data, no retention of plans
  or reports.
- **Safe to expose**: an online service that cannot be turned against third parties.
- **Auditable**: one binary, standard library only, Apache-2.0.

**Next:** how the TCK becomes a real participant —`did:web`, DCP credentials, and a
sandbox issuer for your first test.

Repository: <https://github.com/teo-devops/dataspace-tck>
