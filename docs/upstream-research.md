# How upstream approaches TCKs, and what we take from it

Read on 29 October 2026 from the `eclipse-dataspacetck` repositories (dsp-tck,
dcp-tck, dps-tck, tck-common) and from `system-tests/tck` in the EDC Connector.

## The upstream model

**Three TCKs, one per specification**, on a common core (`tck-common`: boot,
core, runtime, annotations):

| TCK | Specification | What it checks | Version (Oct 2026) |
|---|---|---|---|
| dsp-tck | Dataspace Protocol 2025-1 | metadata, catalog, negotiation, transfer | v1.0.2 |
| dcp-tck | Decentralized Claims Protocol | Credential Service, Issuer Service, Verifier | v1.2.1 |
| dps-tck | Data Plane Signaling v1.0-RC4 | control plane **and data plane** (pull, push, http) | v1.3.0 |

Each Connector tag pins which version of each TCK it uses in
`gradle/libs.versions.toml`.

**The TCK is the counterpart.** It does not observe two connectors: it plays the
consumer or the provider itself (the *virtual connector*) and speaks the protocol
with the connector under test (CUT). That requires traffic in both directions:
the CUT has to be able to call the TCK (`dataspacetck.callback.address`).

**Case identifiers `GROUP:NN-NN`** —`MET`, `CAT`, `CN`/`CN_C`, `TP`/`TP_C`,
`CP_C`/`CP_P`—, with a `_C` suffix when the CUT plays the consumer. Each case is
mandatory or optional and belongs to a compliance tag (`base-compliance`).

**Seeding through properties.** The CUT is prepared with data the TCK knows
(`CAT_01_01_DATASETID=…`, `CN_01_01_OFFERID=…`). For the CUT to act as a
consumer, it has to expose a trigger endpoint (`negotiation.initiate.url`,
`transfer.initiate.url`) that the TCK calls with a fixed body.

**Simplified authentication.** The dsp-tck attaches a static header
(`dataspacetck.dsp.connector.http.headers.authorization`). It is not a
participant with a DCP identity: the CUT is configured to accept it.

**Four ways to run it**: JUnit (embedded), Testcontainers, Docker
(`eclipsedataspacetck/*-tck-runtime`, configured through
`/etc/tck/config.properties`) and a CLI with `-config`. It also generates a test
plan in Markdown.

## What it leaves out, and why this project exists

1. **It is a developer tool, not a service.** It runs next to the CUT, with
   two-way networking and file-based configuration. A company cannot open a web
   page, point it at its connector and get a report.
2. **It does not test data transfer end to end.** The dsp-tck reaches the
   transfer process state; the data and its integrity are out of scope.
3. **It does not test interoperability between two real connectors**, only each
   one against the TCK's virtual counterpart.
4. **It requires TCK-specific trigger endpoints** on the CUT for the consumer
   role. Almost no production connector has them.
5. **Without an identity**, the TCK cannot check that the connector refuses to
   talk to callers without credentials: the CUT has to be configured to accept it.

## What we take

- The `GROUP:NN-NN` identifier grammar and the mandatory/optional distinction.
  **With groups of our own** (`PRO`, `IDN`, `CON`, `PRV`, `SBX`, `INT`, `DAT`):
  one ID cannot mean two different tests.
- Flat key-based configuration (`provider.dsp`, `consumer.management`), which is
  the shape of `dataspacetck.*` but in a JSON plan.
- The virtual counterpart, with a DCP identity of its own instead of a static
  header (done in v0.2).
- The official TCKs as **engines for an `official` level**, not something to
  reimplement (roadmap): if upstream already checks DSP, its suite is what runs.

## What we do differently

- **Drivers instead of trigger endpoints.** To make a connector act as a
  consumer, the TCK uses its real management API (EDC's today; other families
  later). The connector does not have to expose anything new.
- **The data is part of the test**, with its hash and without storing it
  ([principles](principles.md)).
- **An online service** with an ephemeral report, for companies that will not set
  up a JUnit environment.
- **Sovereignty negatives**: that **nothing** is handed to an anonymous caller,
  to a forged token or after the transfer is terminated. Upstream barely covers
  them, and they are what matters most to whoever shares data.
