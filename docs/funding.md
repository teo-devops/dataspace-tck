# Funding dataspace-tck

How people and organisations can support the project, what is already in place,
and what to switch on. Facts about platforms were read on their own pages on
2026-12-14 (links at the end); check them again before relying on a number.

## What is in place

| Piece | State |
|---|---|
| `.github/FUNDING.yml` with `github: [teo-devops]` | In the repository. It shows GitHub's **Sponsor** button, but the account has **no GitHub Sponsors profile yet**, so there is nothing behind it to pay with |
| Web: «Support the project» link in the footer | Built and **off**. It appears only when the deployment sets `-support-url` (Compose: `TCK_SUPPORT_URL`; Ansible: `tck_support_url`). The server accepts only an absolute `https://` URL |
| README, blog posts | No mention yet |

Nothing is broken today, and nothing asks for money that cannot be received.

## Strategy

Who would pay for this, realistically:

1. **Individuals** who use the free service or the CLI: small amounts, a few of them.
2. **Organisations**: connector vendors, data space operators, research projects. Fewer
   of them, larger amounts, and they usually need an **invoice**.

So: two channels for individuals now, and a channel with invoices when an
organisation asks for one.

| Step | Platform | Why | Cost to the project |
|---|---|---|---|
| **1. Now** | **GitHub Sponsors** | Where the code and the users already are; FUNDING.yml is already pointing at it; Spain is a supported region | **0 %** on sponsorships from personal accounts; up to 6 % from organisations |
| **2. Now** | **Liberapay** | For people without GitHub, or who prefer a European non-profit; based in France under EU rules | No cut; the payment processor's fee (it reports an average of 3 % with Stripe, 5.1 % with PayPal). Recurring donations only |
| **3. When an organisation asks for an invoice** | **Open Collective** with a fiscal host (e.g. Open Source Collective) | The host issues invoices, holds the money and publishes a transparent ledger, so a company can pay a project that is not a company | The host's fee (not verified here) and, since 15 Oct 2026, an optional tip asked of donors on OSC-hosted collectives |
| Not for now | Ko-fi, Patreon, Polar | Ko-fi charges a 5 % service fee on the free plan; Patreon is built for creators' content; Polar is a merchant of record for selling software, not a donation service | — |

One link for the web and the README: the **GitHub Sponsors page**, the one with
no fee. Liberapay goes in FUNDING.yml, where GitHub lists it under the same
Sponsor button. Two buttons next to each other on the web split attention.

**The project does not change for money.** No paid tier of test cases, no
priority for sponsors in what the TCK checks, no sponsor logos in reports. A
report has to mean the same thing for everyone. If an organisation wants work
done (a new case, a private instance, support), that is a separate contract, and
the case still goes into the open repository under the same rules (AGENTS.md §4).

## Switching it on

The link is already wired into `overlays/prod`, the Ansible defaults and the
README, pointing at `https://github.com/sponsors/teo-devops`. Merge that change
only once step 1 is done: until then the URL redirects to the GitHub profile.

1. **GitHub Sponsors**: <https://github.com/sponsors> → join as an individual →
   payout account, tax form, profile text. Suggested tiers: three small monthly
   amounts (for example 3, 10 and 50), each with a short sentence on
   what the money pays for: the server, and time to keep up with DSP and DCP
   versions.
2. **Liberapay**: create `liberapay.com/<you>`, connect Stripe and/or PayPal.
3. **FUNDING.yml**: add `liberapay: <you>` next to `github: [teo-devops]`. Keys
   and limits: one name per platform, up to four custom URLs.
4. **The web**: set the Sponsors page in the deployment:
   - Compose: `TCK_SUPPORT_URL=https://github.com/sponsors/teo-devops` in `.env`
   - Ansible: `tck_support_url` in `deploy/ansible/group_vars/all/main.yml`, then
     `make configure TAILNET=1 ARGS="--tags tck"`
   - Kubernetes: add `-support-url=…` to the args in `overlays/prod`.
5. **README**: a short «Support» section with the same link, and one line at the
   end of each blog post.
6. **Taxes**: donations are income for whoever receives them. Ask a tax adviser in
   Spain how to declare them before the first payout; this document does not cover it.

## Sources

- GitHub Sponsors, fees and regions:
  <https://docs.github.com/en/sponsors/getting-started-with-github-sponsors/about-github-sponsors>
- FUNDING.yml keys and limits:
  <https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/displaying-a-sponsor-button-in-your-repository>
- Liberapay FAQ: <https://liberapay.com/about/faq>
- Open Source Collective: <https://opencollective.com/opensource>,
  <https://docs.oscollective.org/what-we-offer> and
  <https://opencollective.com/opensource/updates/why-osc-is-moving-forward-with-optional-tips>
- Ko-fi pricing: <https://ko-fi.com/pricing>
- Polar: <https://polar.sh>
