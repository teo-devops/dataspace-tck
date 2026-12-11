# LinkedIn posts

Short posts that announce each part. Attach the cover (`covers/NN-*.png`) or the
diagram named after each one, and put the link in the first comment if you prefer
the post's reach not to depend on an external link. `[ARTICLE LINK]` is the article
on LinkedIn or on the blog where it is published.

---

## 0 · Announcement — cover `covers/00-announcement.png`

Does my connector actually work with everyone else's?

When you join a data space, that question usually means deploying a second
connector, wiring both into a test data space, and hoping the logs make sense.

I have open-sourced **dataspace-tck**, an interoperability check that joins the data
space as a real participant —its own did:web and DCP credentials— and plays the other
side of your connector:

→ consumer of your provider: catalog, contract, transfer, and access revoked at the end
→ provider of your consumer: synthetic data, verified on arrival
→ protocol probe: DSP 2025-1, plus what your connector must refuse

Every case has a stable ID, a spec reference and redacted evidence. Nothing is stored.

Not an official TCK and not affiliated with Eclipse, IDSA, DSSC or Gaia-X: it
complements the official suites.

A six-part series starts this week. Repo in the first comment.

#DataSpaces #EclipseEDC #DataspaceProtocol #GaiaX #Interoperability #OpenSource

---

## 1 · One connector is enough — image `img/01-context.png`

Two connectors that both «implement DSP» can still fail to talk to each other.

Part 1 of the dataspace-tck series: why I stopped building a second connector to test
the first one, and what replaced it.

The TCK becomes the other participant, gets its credentials from the data space's
own issuer, and checks what a state machine cannot show: that the right bytes reached
the right party, and stopped reaching it when the contract ended.

[ARTICLE LINK]

#DataSpaces #EclipseEDC #DCP #Interoperability

---

## 2 · Architecture — image `img/02-architecture.png`

A tool that tests data spaces has to be a good participant of one.

Part 2: one Go binary with zero dependencies, every outgoing request through a single
network guard (no private destinations, secrets redacted from the evidence), data
hashed on the fly and discarded, reports that live in memory and expire.

GDPR-friendly by construction, and safe to run as a public service.

[ARTICLE LINK]

#Golang #DataSpaces #SecurityByDesign #OpenSource

---

## 3 · Identity — image `img/03-identity.png`

The most important thing a data space connector does is say «no» to the right people.

Part 3: how the TCK gets a throwaway did:web, obtains credentials from the data
space's issuer via DCP, presents them to your provider —and checks that without
credentials your dataset stays invisible.

Plus a sandbox issuer so you can run a first test without anyone's permission.

[ARTICLE LINK]

#DCP #VerifiableCredentials #DataSpaces #EclipseEDC

---

## 4 · Both sides of DSP — image `img/04-consumer.png`

Interoperability lives in the edge cases.

Part 4: the TCK as consumer and as provider, case by case —and four things testing
real connectors taught me, from where a PUSH destination is read to an agreement
with two ids.

None of them is visible in a state machine that reaches STARTED. All of them are
visible in the data.

[ARTICLE LINK]

#DataspaceProtocol #EclipseEDC #DataSpaces #Interoperability

---

## 5 · From the web to CI — image `img/05-usage.png`

The plan you click together in the browser is the plan your pipeline runs.

Part 5: a four-step wizard for a first result in minutes, and `dstck run` with a
JUnit report and an exit code for every release of your connector.

[ARTICLE LINK]

#CICD #DataSpaces #TestAutomation #EclipseEDC

---

## 6 · GitOps — image `img/06-gitops.png`

Last part of the dataspace-tck series: running the TCK itself in production.

Kustomize base and overlays, Gateway API with cert-manager TLS, the domain written in
exactly one place because it is also the TCK's did:web, CI guard rails, and Argo CD
as the only thing that writes to the cluster.

The same patterns apply to connectors, data planes and issuers.

[ARTICLE LINK]

#Kubernetes #ArgoCD #GitOps #DataSpaces #GatewayAPI

---

## 7 · The product — cover `covers/07-the-product.png`

What does a connector interoperability check look like as a product?

Part 7 of the dataspace-tck series steps back from the internals and answers four
questions a connector team actually asks:

→ Does my connector speak DSP?
→ Can it get credentials from a data space issuer?
→ Is my provider right: catalogue, contract, data complete, access revoked?
→ Is my consumer right, driven end to end?

One guided web, four steps, and a report where every case says what it expected
and what it saw, with redacted evidence. Markdown for people, JUnit for CI.
Nothing is stored.

Not an official TCK and not affiliated with Eclipse, IDSA, DSSC or Gaia-X.

[ARTICLE LINK]

#DataSpaces #EclipseEDC #DataspaceProtocol #Interoperability #OpenSource
