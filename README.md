# dataspace-tck

> **Not affiliated.** This project is not affiliated with or endorsed by the Eclipse
> Foundation, IDSA, DSSC or Gaia-X, and it is **not an official TCK**: it is an
> interoperability check. Passing it certifies nothing and does not entitle anyone to
> claim compliance with any specification. For the official suites, see
> [eclipse-dataspacetck](https://github.com/eclipse-dataspacetck).

**Test a data space connector — and its data transfers — without building a second
connector.** Point dataspace-tck at your connector, pick what to check, and get a
report with evidence for every case. The TCK joins the data space as a real
participant (its own `did:web` and DCP credentials) and plays the other side: the
consumer of your provider, or the provider of your consumer.

- **One connector is enough.** No counterpart to deploy, no trigger endpoints to add.
- **Data is part of the test.** Catalog → negotiation → transfer (PULL and PUSH) →
  the data arrives complete (size + SHA-256) → access stops when the transfer ends.
- **Sovereignty negatives.** It also checks what must *not* happen: catalogs for
  anonymous callers, forged tokens, data after termination.
- **Nothing is retained.** Data is hashed on the fly and discarded; secrets and JWTs
  are redacted; reports live in memory and expire.
- **Built for CI and for people.** CLI with Markdown/JSON/JUnit output, a JSON API,
  and a guided web UI.

```
PRO  protocol     the connector speaks DSP 2025-1 and hands nothing to the wrong party
IDN  identity     the TCK joins the data space as a participant (did:web + DCP credentials)
CON  consumer     with that identity, the TCK is the consumer of the provider under test
PRV  provider     with that identity, the TCK is the provider of the consumer under test
SBX  sandbox      the participant's IdentityHub obtains credentials from a test issuer
INT  interop      two connectors complete catalog, negotiation and transfer
DAT  integrity    the data arrives complete, with the right token, and stops when it ends
```

Specifications: [Dataspace Protocol](https://eclipse-dataspace-protocol-base.github.io/DataspaceProtocol/)
2025-1 and [Decentralized Claims Protocol](https://eclipse-dataspace-dcp.github.io/decentralized-claims-protocol/)
1.0. Connector driver today: Eclipse Dataspace Components (EDC) Management API v4.

## Quick start

```sh
docker run --rm -p 8080:8080 ghcr.io/teo-devops/dataspace-tck:v0.5.2 \
  serve -addr :8080 -no-control -private-network        # a private lab instance
# open http://localhost:8080
```

Or build it (Go, standard library only):

```sh
go build -o dstck ./cmd/dstck

./dstck cases                                          # what can be tested
TCK_API_KEY=… ./dstck run -plan plans/kind-mvd.json    # Markdown report on stdout
./dstck run -plan plan.json -format junit -output tck.xml   # for a CI pipeline
./dstck serve -addr :8080                               # web + API at http://localhost:8080
```

`run` exits with 0 if everything that ran passed, 1 if something failed and 2 if
the TCK itself could not start. When a case waits for a person (`SBX:01-01`,
requesting credentials from their IdentityHub), `run` prints what to do on stderr
as it happens (`>> SBX:01-01 from the IdentityHub of…`).

## The web

`serve` offers a four-step wizard at `/` that builds the plan for you:

1. **What to test**: DSP probe, test credentials (sandbox), test my provider or
   test my consumer. Whatever the deployment does not allow (no `-public`, no
   `-sandbox`) is disabled and says why.
2. **Your identity**: your DID and proof of control, either by publishing the
   challenge in your DID document or by signing a JWT. A deployment started with
   `-no-control` only needs the DID.
3. **Configuration**: one form per mode, with what you have to do first in your
   connector (EDC trust settings, the credential request to your IdentityHub…)
   and the resulting plan in view.
4. **Run**: the cases live, as a conversation between your connector and the TCK,
   with their evidence. When testing a consumer, the TCK drives it through its
   Management API (EDC v4): no manual steps.

The **JSON plan** tab is the plain editor for hand-written plans. Permits and
plans live in the browser tab only; the browser remembers just the custom transfer
types you add (`localStorage`, no data or credentials).

Identity-based tests (sandbox, provider, consumer) also need `-public <URL your
connector can reach>`: the connector has to be able to call the TCK back.

## The plan

JSON, and each case asks for the keys it needs: if one is missing, the case is
**skipped** saying which. `plans/kind-mvd.json` is a complete, commented example.
Credentials do not go in the file: `run` replaces `${TCK_*}` from the environment
(`TCK_API_KEY`, `TCK_ADMIN_SECRET`). The online service expands nothing: there,
whoever tests writes the plan.

| Key | Purpose |
|---|---|
| `provider.dsp`, `provider.id` | the provider's DSP URL as the consumer sees it, and its participant id |
| `provider.dsp_tck` | how the TCK reaches it, if it cannot use the one above |
| `consumer.driver`, `consumer.management` | the management API family (`edc-mgmt-v4`) and its URL |
| `consumer.headers.*` | authentication for that API. **Never appears in the report** |
| `transfer.dataset`, `transfer.type` | what is requested and through which transfer type |
| `transfer.edr`, `transfer.data` | where the EDR is read and where the data is read (`{tp}` = process id) |
| `expected.bytes`, `expected.sha256`, `expected.contains`, `expected.seed` | what must arrive |
| `tck.public`, `tck.listen` | (`run`) how connectors reach the TCK and where it listens. With `serve`, `-public` sets it |
| `issuer.did`, `issuer.definitions` | the data space issuer and which credentials to request |
| `issuer.registration.url`, `issuer.registration.oauth.*` | automatic registration of the TCK as a holder (if the operator allows it) |
| `counterpart.dataset`, `counterpart.format` | what the TCK requests when it is the consumer |
| `identity.did_http`, `rewrites` | did:web over http; `host:port=URL` for names the TCK cannot resolve |
| `network.search_domain` | domain for short names (`keycloak` → `keycloak.<domain>`), without changing the Host |
| `consumer.id`, `tck_provider.*` | (`PRV`) the consumer under test; what the TCK requires from it and what it offers |
| `push.destination`, `push.url`, `push.method`, `push.path`, `push.headers.*` | (`PRV`, PUSH) where the data lands: `tck`, `connector` or `own` |
| `guided.wait_s` | (`SBX`) how long the TCK waits for the person to request the credentials |
| `participant.did` | (`SBX`) the DID whose IdentityHub requests credentials from the sandbox |
| `issuer.did: "sandbox"` | use the service's sandbox issuer |

Plans written for v0.3 (Spanish keys such as `proveedor.dsp`) still work: they are
read as aliases.

For the TCK deployed inside a KinD cluster (`overlays/kind`), the plans use Service
names:

| Plan | What it tests |
|---|---|
| `kind-mvd-cluster.json` | Full cycle between connectors, Envoy PULL |
| `kind-mvd-cluster-push.json` | Full cycle between connectors, Bento PUSH |
| `kind-mvd-tck-consumer.json`, `kind-mvd-tck-consumer-push.json` | The TCK as consumer |
| `kind-mvd-tck-provider.json`, `kind-mvd-tck-provider-push.json` | The TCK as provider |
| `kind-edc100-tck-provider.json`, `kind-edc100-tck-provider-push.json` | The TCK as provider of an EDC 1.0.0 consumer (dsgen, `overlays/kind-edc100`) |
| `kind-sandbox*.json` | Sandbox issuer, holder side and the TCK as provider trusting only the sandbox |

Real example reports, and how to read them, are in [`docs/reports/`](docs/reports/README.md).

## On Kubernetes

Kustomize, with one base and one overlay per target:

| Overlay | Purpose |
|---|---|
| `overlays/kind`, `overlays/kind-demo`, `overlays/kind-edc100` | Lab inside a KinD data space: `-private-network`, no proof of control, did:web over http |
| `overlays/prod` | Public service managed by **Argo CD**: TLS on a Gateway API listener with cert-manager, proof of control required, pinned image. Prerequisites and domain in its [README](overlays/prod/README.md) |

`scripts/check-manifests.sh` renders them all and checks that prod carries no lab
flags, no platform resources and no unversioned image; CI runs it on every PR.
Outside Kubernetes, [`deploy/compose`](deploy/compose/compose.yaml) runs it behind
Caddy with automatic TLS.

## What it guarantees and what it does not

- It does not store transferred data: only its size and SHA-256.
- It keeps no plans or reports beyond memory. As a service, they expire on their own.
- It shows no secrets or tokens.
- As a service, it does not connect to private addresses unless started with `-private-network`.
- It does not certify compliance: it gives you evidence to discuss.

Why and how: [`docs/principles.md`](docs/principles.md). How upstream approaches
TCKs and what is taken from there: [`docs/upstream-research.md`](docs/upstream-research.md).
Components and API: [`docs/architecture.md`](docs/architecture.md). What is done,
what we learned and what is next: [`docs/roadmap.md`](docs/roadmap.md).

## Contributing

Issues and pull requests are welcome, especially drivers for other connector
families. Read [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`AGENTS.md`](AGENTS.md)
first. Security issues: [`SECURITY.md`](SECURITY.md).

## Support

The TCK is free to use and stays that way. If it saves your team time, you can
fund the server and the work of keeping up with DSP and DCP through
[GitHub Sponsors](https://github.com/sponsors/teo-devops). Funding does not buy
changes to what the TCK checks; see [`docs/funding.md`](docs/funding.md).

## License

[Apache-2.0](LICENSE). See [`NOTICE`](NOTICE).
