---
title: "Joining a data space as a participant: did:web, DCP and a sandbox issuer"
series: dataspace-tck
part: 3
cover: covers/03-identity.png
---

# Joining a data space as a participant: did:web, DCP and a sandbox issuer

*Part 3 of the dataspace-tck series.*

A connector that accepts a static API key from its test harness tells you nothing
about how it treats a stranger. The most important behaviour of a data space
connector is precisely that: show the right data to a participant with the right
credentials, and **nothing** to anyone else. To test that, the TCK needs to be a
participant with a real identity —and to lose it when the run ends.

![Identity with DCP](img/03-identity.png)

## 1 · Getting an identity (`IDN`)

**`IDN:01-01` — an ephemeral `did:web`.** Every run generates a fresh ES256 key and
publishes a DID document under the TCK's public URL
(`did:web:<public-host>:tck:<id>`), with a `CredentialService` endpoint. The TCK
resolves itself through that URL before going on: if it cannot, no connector will.

**`IDN:02-01` — registration with the data space issuer.** In a real data space the
operator admits new participants. When the plan carries the issuer's administration
API (in EDC's IssuerService, usually OAuth2 client credentials), the TCK registers
its own DID as a holder; otherwise the operator does it by hand.

**`IDN:03-01` — credentials, from the data space's own issuer.** The TCK sends a
DCP `CredentialRequestMessage` signed with its key, and the issuer delivers a
`CredentialMessage` to the TCK's Credential Service. The TCK checks that every
credential was issued by that issuer, to its own DID, with a signature it can
verify.

The TCK never brings an issuer of its own into the data space under test. **Trust is
decided by the data space, not by the tool.**

## 2 · Presenting it (`CON:01-01`)

With credentials in hand, the TCK asks your provider for its catalog the way any
DCP participant does:

1. It calls DSP `catalog/request` with a **self-issued token** whose `aud` is your
   provider's DID and whose `token` claim lets the provider query its presentation.
2. Your provider resolves the TCK's `did:web`.
3. Your provider calls the TCK's Credential Service (`presentations/query`) and
   receives an enveloped VC 2.0 presentation.
4. Only then should it show the dataset.

`CON:01-02` runs the same request with a presentation that carries **no**
credentials: the dataset must not appear. That single negative case is the clearest
evidence that your access policy is enforced.

When the provider rejects the TCK, the failure message tells you which step it never
reached. For example, if the provider never asked for the presentation, the token's
`aud` was probably not its exact DID, or it could not resolve the TCK's `did:web`.
If it asked and still refused, your connector probably does not trust that issuer,
or the dataset policy requires a different credential.

## The sandbox: a first test without anyone's permission

Getting credentials from a real data space requires its operator. For a first look,
`dstck serve -sandbox` also runs a **test issuer**:

- it implements the DCP Credential Issuance Protocol and issues VC 2.0 JOSE
  credentials (`MembershipCredential`, `ManufacturerCredential`) to anyone who
  proves control of their DID;
- the credentials are valid for one week, say in their name that they come from the
  sandbox, and stop verifying if the service restarts (the key lives in memory).

`SBX:01-01` is a guided case: the web shows you the exact request to send from your
IdentityHub —in EDC, through its Identity API— and waits until the sandbox has
issued and your Credential Service has accepted the credentials. Then your
connector can trust the sandbox issuer **in a test environment only**, and the
provider and consumer tests run without involving anyone else.

## Why it matters if you are adopting a data space

- **DCP is where onboarding breaks.** Issuer trust, DID resolution, audiences and
  presentation formats fail in ways that are hard to diagnose from logs. The TCK
  tells you which step failed and why.
- **You test the policy, not just the plumbing.** The negative case shows that a
  participant without credentials sees nothing.
- **No standing access.** The TCK's identity exists for one run; nothing persists
  that could later be misused.

**Next:** with an identity in place, the TCK plays the other side of DSP —negotiation,
transfer and revocation, case by case.

Repository: <https://github.com/teo-devops/dataspace-tck>
