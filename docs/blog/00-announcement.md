---
title: "dataspace-tck: an open interoperability check for data space connectors"
series: dataspace-tck
part: 0
cover: covers/00-announcement.png
---

# dataspace-tck: an open interoperability check for data space connectors

![dataspace-tck plays the other participant](img/01-context.png)

Joining a data space usually starts with a question nobody can answer quickly:
*does my connector actually work with everyone else's?* Today the honest answer is
«deploy a second connector, wire both into a test data space, and see». That takes
days, and it rarely tests what matters most: that data reaches the right party,
complete, and **stops** reaching it when the contract says so.

**dataspace-tck** is my answer to that question, and it is now open source under
Apache-2.0.

## What it is

A single Go binary that joins a data space as a real participant —its own
`did:web`, its own DCP credentials— and plays the other side of your connector:

- the **consumer** of your provider: it reads your catalog with its credentials,
  negotiates a contract, pulls or receives the data and checks that access is
  revoked when the transfer ends;
- the **provider** of your consumer: it publishes a synthetic dataset, verifies your
  consumer's credentials, and checks that what it sent arrives complete;
- a **protocol probe** with no identity at all: DSP 2025-1 versions, error
  messages, and the sovereignty negatives —no catalog for anonymous callers, no
  acceptance of forged tokens.

Every case has a stable ID (`PRO:02-01`, `CON:03-03`…), a reference to the
specification section it checks, and evidence: the request, the status code and the
response, already redacted. The report comes as Markdown, JSON or JUnit.

## What it is not

It is **not an official TCK** and it is not affiliated with or endorsed by the
Eclipse Foundation, IDSA, DSSC or Gaia-X. Passing it certifies nothing. It is an
interoperability check that gives you evidence to discuss with your partners —and
it is designed to complement the official
[eclipse-dataspacetck](https://github.com/eclipse-dataspacetck) suites, not to
replace them.

## The series

Over the next posts I explain how it works and what building it taught me:

1. **Testing a connector without building a second one** — the problem and the approach.
2. **One Go binary, zero dependencies, nothing retained** — the architecture.
3. **Joining a data space as a participant** — `did:web`, DCP and a sandbox issuer.
4. **Playing the other side** — DSP negotiation, transfer and revocation, case by case.
5. **From a guided web to a CI gate** — plans, reports and JUnit.
6. **Production-ready with GitOps** — Kubernetes, Gateway API and Argo CD.

Repository: <https://github.com/teo-devops/dataspace-tck>

If you run a connector —EDC or anything that speaks DSP 2025-1— I would like to
hear what breaks.
