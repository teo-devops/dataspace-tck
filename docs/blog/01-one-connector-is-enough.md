---
title: "Testing a data space connector without building a second one"
series: dataspace-tck
part: 1
cover: covers/01-one-connector-is-enough.png
---

# Testing a data space connector without building a second one

*Part 1 of the dataspace-tck series.*

Data spaces promise that companies can share data while each keeps control over
who uses it and how. The protocols that make it work are open: the
**Dataspace Protocol** (DSP) for catalogs, contract negotiation and transfers, and
the **Decentralized Claims Protocol** (DCP) for identity and verifiable credentials.
Eclipse Dataspace Components (EDC) is the reference open source implementation,
and Gaia-X, IDSA and the Data Spaces Support Centre build on these ideas.

Open protocols are necessary. They are not sufficient. Two connectors that both
«implement DSP» can still fail to talk to each other, and the failure usually shows
up at the worst possible moment: during onboarding, with a partner waiting.

## How connectors get tested today

There are good tools, each with a gap:

- **The official TCKs** (eclipse-dataspacetck) check DSP, DCP and Data Plane
  Signaling against a virtual counterpart. They are developer tools: you run them
  next to your connector, configure it to accept a static header, and add trigger
  endpoints so the TCK can make it act as a consumer. The DSP suite stops at the
  transfer *state*; whether the right data reached the right party is out of its
  scope.
- **A second connector** in a test data space. Realistic, but it takes days, it
  tests one specific pair of implementations, and nobody writes down what was
  checked.
- **Collections of HTTP requests** (Postman, Bruno). Fast to start, but they test
  whatever their author remembered, they need a human to read the responses, and
  they almost never check the negative cases.

## The approach: be the other participant

![dataspace-tck plays the other participant](img/01-context.png)

dataspace-tck takes a different route. Instead of observing two connectors, it
**becomes** the second one —with a real identity:

1. It publishes an ephemeral `did:web` with a fresh key for every run.
2. It obtains credentials **from the issuer of the data space under test**, as any
   new participant would (or from its own sandbox issuer, for a first try).
3. With that identity it plays the consumer of your provider, or the provider of
   your consumer, speaking DSP 2025-1 and DCP like any connector would.

Nothing has to be added to your connector. When the TCK needs your connector to act
as a consumer, it drives it through its real **management API** —today the EDC
Management API v4, through a small driver interface that other connector families
can implement.

## Data is part of the test

A transfer is not done when its state machine says `STARTED`. It is done when the
right bytes reached the right party, and when that party can no longer read them
after the contract ends. So the TCK checks exactly that:

- the dataset is **visible** to a participant with the required credentials, and
  **invisible** to one without them (`CON:01-02`);
- the data **arrives complete**: size and SHA-256 against what was published;
- the same access token **stops working** once the transfer is terminated
  (`CON:03-03`, `DAT:01-03`).

It does this without storing your data: the stream is hashed on the fly and
discarded, and the report keeps only the hash.

## What you get

A report with one line per case, each with a reference to the specification
section it checks and the evidence behind the verdict:

```
| PRO:02-01 | protocol | ✅ pass | Does not hand out the catalog to a request without identity |
| PRO:02-02 | protocol | ✅ pass | Rejects a token it cannot verify                             |
```

A «fail» always says what the TCK expected and what it saw. A case that cannot run
says which configuration key is missing. Something that is not your connector's
fault —an unreachable host, a TCK bug— is reported as an `error`, never as a fail.

## Why it matters if you are adopting a data space

- **Onboarding with fewer surprises.** Check DSP and DCP behaviour against a
  participant you do not control before your partners do.
- **Evidence instead of opinions.** A report you can share, with the exact requests
  and responses, makes interoperability issues concrete and fixable.
- **Sovereignty you can demonstrate.** The negative cases are the ones that show
  your connector enforces its access policies.
- **Repeatable.** The same plan runs from a web page, from the command line, or as a
  gate in your CI pipeline.

A last, important note: dataspace-tck is **not** an official TCK and is not
affiliated with or endorsed by the Eclipse Foundation, IDSA, DSSC or Gaia-X.
Passing it certifies nothing. It complements the official suites; it does not
replace them.

**Next:** how a single Go binary with no dependencies does all of this without
keeping anything.

Repository: <https://github.com/teo-devops/dataspace-tck>
