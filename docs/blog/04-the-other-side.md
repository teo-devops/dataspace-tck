---
title: "Playing the other side: negotiation, transfer and revocation, case by case"
series: dataspace-tck
part: 4
cover: covers/04-the-other-side.png
---

# Playing the other side: negotiation, transfer and revocation, case by case

*Part 4 of the dataspace-tck series.*

With an identity in the data space (part 3), the TCK can play either side of a
DSP 2025-1 exchange. This post walks through both roles and shares what testing
real connectors taught me.

## The TCK as consumer of your provider (`CON`)

![The TCK as consumer](img/04-consumer.png)

| Case | What must happen |
|---|---|
| `CON:02-01` | the TCK negotiates over DSP up to a `FINALIZED` agreement |
| `CON:03-01` | your provider starts the transfer (PULL: hands over a `dataAddress`; PUSH: accepts the TCK's destination) |
| `CON:03-02` | the data reaches the TCK complete and as expected (size, SHA-256, an expected text) |
| `CON:03-03` | once the transfer is terminated, access is revoked (PULL) or sending stops (PUSH) |

For **PUSH**, the TCK opens a single-use sink under its own identity, with a token
specific to that transfer. It verifies the data as it arrives —bytes, hash,
expected content— without storing it, and after termination it refuses anything
else and records it.

## The TCK as provider of your consumer (`PRV`)

Here the roles flip. The TCK publishes a catalog with a synthetic dataset, and it
becomes a **DCP verifier**: it checks your consumer's self-issued token, queries its
Credential Service and verifies each credential against the issuers it trusts.

To make your connector act as a consumer, the TCK does not ask you to add anything:
it drives your connector through its **management API** (EDC Management API v4
today) —request the catalog, negotiate, transfer, terminate— and observes the DSP
side as the provider. Before transferring, it even checks that your connector has a
data plane for the requested transfer type, and tells you which ones it has if not.

For PUSH you choose where the data lands: in a **TCK sink** (you see what arrived),
**wherever your connector says** (the real DSP path; you get the hash to compare), or
in **your own destination** —an HTTP server, an S3/GCS/R2 presigned URL or an
Azure SAS URL.

## Bring your own data plane

DSP does not fix transfer types: each data plane announces its own. So the TCK does
not hard-code them. It proposes two reference types —`HttpDataEnvoy-PULL` and
`HttpDataBento-PUSH`—, can detect the ones your connector's data planes register,
and accepts any name ending in `-PULL` or `-PUSH`. The suffix is the only fixed part:
it tells the TCK who moves the data.

## What testing real connectors taught me

Running these cases against EDC-based data spaces surfaced behaviours that are worth
knowing whether or not you use the TCK:

- **Where a PUSH destination lives.** As a provider, EDC 1.0.0-RC1 reads a PUSH
  destination **only** from its own `endpointProperties`, ignoring DSP's `endpoint`
  field. EDC-to-EDC works because EDC as a consumer sends both. A consumer that
  follows DSP strictly leaves an EDC provider without a destination. The TCK sends
  both and records it in the evidence.
- **A `dataAddress` where DSP does not put one.** DSP 2025-1 includes a `dataAddress`
  in `TransferStartMessage` only for PULL. EDC as a provider also sends one for PUSH,
  and EDC as a consumer forwards it to its data plane. Data planes that require it
  then fail against a strictly compliant provider. `PRV:03-01` diagnoses this, and a
  compatibility switch lets the TCK imitate EDC to test the rest of the flow.
- **Two ids for one agreement.** EDC stores an agreement under an id of its own,
  different from the DSP id, and its management API only accepts its own.
- **A 500 instead of a refusal.** An issuer without attestation data for a new DID
  answered with an internal error instead of rejecting the request.

None of these is visible from a state machine that reaches `STARTED`. All of them
are visible from the data.

## Why it matters if you are adopting a data space

- **Interoperability is about edge cases**: who sends what in which field. The
  evidence shows the exact messages.
- **Revocation is tested, not assumed.** A contract that ends must end the access.
- **Your data plane is welcome.** Custom data planes are tested on equal terms.

**Next:** how to run all of this —from a guided web page to a gate in your CI pipeline.

Repository: <https://github.com/teo-devops/dataspace-tck>
