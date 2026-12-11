---
title: "Four questions about your connector, one report"
series: dataspace-tck
part: 7
cover: covers/07-the-product.png
---

# Four questions about your connector, one report

*Part 7 of the dataspace-tck series.*

The previous six parts explained how dataspace-tck works inside: identity,
protocol, transfers, architecture, operations. This one steps back and describes
it as a product, in plain terms: who it is for, which questions it answers, what a
session looks like from the first click to the report, and why you can point it
at a connector you care about. If you have five minutes and want to know whether
it is worth trying, this is the part to read.

![Who comes to it, what they ask, what they leave with](img/07-product.png)

## The problem it removes

A **data space** is a group of organisations that share data under agreed rules.
Each one runs a **connector**: the software that publishes a catalogue, negotiates
a contract and moves the data. In theory every connector speaks the same
protocols, the Dataspace Protocol (DSP) for contracts and transfers and the
Decentralized Claims Protocol (DCP) for identity. In practice, two connectors that
both «implement DSP» can still fail to talk to each other.

Until now the usual way to find out was to deploy a second connector, wire both
into a test data space and read logs on both sides. That takes days. It also
leaves out what matters most: that the data reaches the right party, complete, and
stops reaching it when the contract ends.

dataspace-tck replaces the second connector. It joins the data space as a real
participant, with its own identity, and plays the other side. You bring **one**
connector, the one you want to check.

## Who it is for

- **Connector developers.** Before a release you want to know that it still
  interoperates, not only that its unit tests pass. Run the same plan against
  every build and compare.
- **New participants.** On your first day in a data space you have a DID, an
  IdentityHub and a lot of configuration. The guided web walks you through
  identity, credentials and a first transfer, and tells you which step broke.
- **Platform teams.** Running a data space means many connectors and many
  upgrades. One command and one JUnit file turn "does it still work?" from a
  meeting into a pipeline gate.

## Four questions, four modes

The first screen asks one thing: *what do you want to check?* Each answer is a
mode, and each mode is a fixed list of cases with stable IDs.

| Your question | What the TCK does | Cases |
|---|---|---|
| **Does my connector speak DSP?** | Probes your DSP endpoint with no identity at all: published versions, error messages, and what it must refuse, such as a catalogue for an anonymous caller or a forged token. | 6 (`PRO`) |
| **Can it get credentials?** | Runs a sandbox issuer. Your IdentityHub requests test credentials from it, so you can start before any real data space trusts you. | 1 (`SBX`) |
| **Is my provider right?** | Acts as the **consumer** of your provider: reads your catalogue with its own credentials, negotiates, receives the data, checks that it is complete and that access stops when the transfer ends. | 9 (`IDN`, `CON`) |
| **Is my consumer right?** | Acts as the **provider** of your consumer: publishes a synthetic dataset, verifies your credentials, drives your connector through its management API and checks what arrives. | 8 (`IDN`, `PRV`) |

There are 27 cases in all. The rest (`INT`, `DAT`) check two of your own
connectors against each other from a hand-written plan. Every case links to the
section of the specification it checks.

## What a session looks like

![The guided web: a headline, and the cases it can run on a dark island](img/07-web-home.png)

`dstck serve` starts a web interface with four steps:

1. **What to test.** Pick one of the four questions. If the deployment cannot
   offer a mode, it is greyed out and says why.
2. **Your identity.** Give your DID and prove that it is yours, either by
   publishing a short challenge in your DID document or by signing a token with
   one of its keys. The result is a permit that only lets the plan call the hosts
   your DID declares, so nobody can use the TCK to test someone else's connector.
3. **Configuration.** One short form per mode. Next to it is a checklist of what
   to do first in your connector, for example which issuer to trust. The JSON plan
   the form produces is always visible and can be edited by hand.
4. **Run.** The cases appear one by one, live.

![A run: your connector on the left, the TCK on the right, one arrow per case](img/07-web-run.png)

The run reads as a conversation. Your connector is on the left, the TCK on the
right, and each case is an arrow between them with its verdict. Lavender marks
the contract and identity conversation, blue marks the data itself. The capture
above points the probe at something that is not a connector, so most cases fail.
Each failure says what the case expected and what it saw, for example *expected
200 and got 404*.

## What you get back

Every case ends in one of four verdicts:

- **pass**: the connector did what the specification asks;
- **fail**: it did not, and the message says what was expected and what arrived;
- **skipped**: the case could not run, because a key was missing from the plan or
  a case it depends on failed. It says which;
- **TCK error**: the TCK could not run the check, for example because a name does
  not resolve or the network does not answer. It says nothing about your
  connector, so it is counted apart from the fails. But a run with one is not
  «passed» either: nothing can be concluded until it is fixed.

Each verdict carries its **evidence**: the request, the status code and the
response, with secrets and tokens already redacted. The report downloads as
Markdown for people, JSON for tools and JUnit for CI. On the command line,
`dstck run` exits with `0` when at least one case passed and nothing failed or
errored, `1` otherwise, and `2` if the TCK itself could not start. Those three
codes are enough for any pipeline.

## Why it is safe to point at your connector

You are inviting a stranger's software to call your endpoints. These are the
guarantees, and the code enforces each of them:

- **Nothing is kept.** Transferred data is hashed as it streams and thrown away:
  only its size and SHA-256 remain. Plans and reports live in memory and expire,
  after 15 minutes by default. There is no database.
- **Nothing secret is shown.** API keys, tokens and credentials are redacted from
  the evidence and from the report before you see them.
- **It only tests what is yours.** As a public service it requires proof that you
  control the DID, and it refuses private network addresses.
- **It certifies nothing.** It gives you evidence to discuss with your partners.
  It is not an official TCK and is not affiliated with the Eclipse Foundation,
  IDSA, DSSC or Gaia-X. It complements the official
  [eclipse-dataspacetck](https://github.com/eclipse-dataspacetck) suites.

## Three ways to run it

- **In the browser**, as a shared service: `dstck serve` behind TLS, for people
  who want to click through. `deploy/compose` runs it on a single small VM with
  automatic certificates.
- **In your pipeline**: commit the plan, run
  `dstck run -plan plan.json -format junit -output tck.xml`, and let the exit
  code decide. Credentials come from environment variables, never from the file.
- **Inside your own data space**: Kubernetes overlays for a KinD lab and for a
  production service managed by Argo CD (part 6).

It is one Go binary with no dependencies outside the standard library. To try it
locally:

```sh
git clone https://github.com/teo-devops/dataspace-tck && cd dataspace-tck
docker build -t dataspace-tck .
docker run --rm -p 8080:8080 dataspace-tck serve -addr :8080 -no-control -private-network
# open http://localhost:8080 and choose «Does my connector speak DSP?»
```

`-no-control` and `-private-network` are for a lab on your own machine: they skip
the DID proof and allow local addresses. A public deployment runs without them.

## What it does not do yet

- It drives one family of consumer connectors today, Eclipse Dataspace Components
  through Management API v4. The provider and protocol checks work against
  anything that speaks DSP 2025-1. Drivers for other management APIs are the most
  useful contribution.
- It does not run the official suites. That is the next step on the
  [roadmap](../roadmap.md): run `dsp-tck`, `dcp-tck` and `dps-tck` as engines and
  translate their output into the same report.
- Later: an agent interface, so you can describe your connector in a sentence and
  have failures explained from the evidence, and a signed report you can hand to a
  partner as proof without the TCK storing anything.

If you run a connector, EDC or anything else that speaks DSP 2025-1, point the
probe at it and tell me what breaks.

Repository: <https://github.com/teo-devops/dataspace-tck>
