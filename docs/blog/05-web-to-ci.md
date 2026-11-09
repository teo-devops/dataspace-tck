---
title: "From a guided web to a CI gate: plans, reports and JUnit"
series: dataspace-tck
part: 5
cover: covers/05-web-to-ci.png
---

# From a guided web to a CI gate: plans, reports and JUnit

*Part 5 of the dataspace-tck series.*

The same cases have two very different audiences: someone onboarding a connector who
wants to click through, and a team that wants every release of its connector checked
automatically. dataspace-tck serves both with one artefact: **the plan**.

![From the web to CI](img/05-usage.png)

## In the browser: four steps

`dstck serve` offers a wizard that builds the plan for you:

1. **What to test** — a DSP probe, test credentials from the sandbox, *test my
   provider*, or *test my consumer*. Modes the deployment cannot offer are disabled
   and say why.
2. **Your identity** — your DID and proof that you control it: publish a challenge in
   your DID document, or sign a JWT with one of its keys. The permit restricts the
   plan to the hosts your DID declares.
3. **Configuration** — one form per mode, with a checklist of what to do first in
   your connector (for example, the EDC trust settings for the sandbox issuer). The
   resulting JSON plan is always in view and can be edited by hand.
4. **Run** — the cases appear live, drawn as a conversation between your connector
   and the TCK, each with its evidence. When a case needs you —requesting
   credentials from your IdentityHub—, the page says «Your turn» and shows exactly
   what to send.

At the end you download the report as Markdown, JSON or JUnit. The server forgets it
when it expires, or immediately if you delete it.

## In your pipeline: one command

The plan you built in the web is plain JSON. Commit it next to your connector's
configuration, keep credentials out of it with `${TCK_*}` placeholders, and run:

```sh
TCK_API_KEY=… dstck run -plan plans/staging.json -format junit -output tck.xml
```

- `run` exits with **0** if everything that ran passed, **1** if something failed and
  **2** if the TCK itself could not start: a natural pipeline gate.
- The JUnit report has **one suite per level** (protocol, identity, consumer,
  provider, interop, integrity), so CI dashboards show which layer regressed.
- Skipped cases appear as skipped, with the reason, never as passed.

A typical setup runs the protocol probe on every build and the full consumer or
provider plan against a staging data space before each release.

## For agents and scripts: the API

Everything the web does goes through a small JSON API: `POST /api/v1/runs` starts a
plan, `GET /api/v1/runs/{id}/events` streams results over SSE, and
`GET /api/v1/runs/{id}?format=md|junit` returns the report. An MCP server on top of
it is on the roadmap, so an assistant can build a plan conversationally and explain
failures from the evidence.

## Why it matters if you are adopting a data space

- **Low entry barrier**: a first result in minutes, without writing a test.
- **No drift between manual and automated testing**: the plan from the web is the
  plan in CI.
- **Regressions caught before your partners see them**: every connector upgrade —a
  new EDC version, a new data plane— is checked against the same cases.

**Next:** running dataspace-tck itself in production, the GitOps way.

Repository: <https://github.com/teo-devops/dataspace-tck>
