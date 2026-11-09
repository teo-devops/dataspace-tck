---
title: "Production-ready with GitOps: Kubernetes, Gateway API and Argo CD"
series: dataspace-tck
part: 6
cover: covers/06-gitops.png
---

# Production-ready with GitOps: Kubernetes, Gateway API and Argo CD

*Part 6 of the dataspace-tck series.*

A test service for data spaces is itself a small piece of infrastructure: it needs a
stable public identity, TLS, and an operating model where nobody changes production
by hand. dataspace-tck ships its Kubernetes deployment in the repository, ready to be
managed by Argo CD.

![GitOps deployment](img/06-gitops.png)

## One base, three overlays

```
base/                   Deployment + Service, shared by every target
overlays/kind           lab inside a KinD data space (private network, no proof of control)
overlays/kind-demo      the same lab against another scenario
overlays/prod           the public service, read by Argo CD
```

The production overlay is the `path` of an Argo CD Application, following a simple
model: **one workload = one namespace = one AppProject = one Application = one
repository**. CI builds and publishes the image; only Argo CD writes to the cluster.

## The details that matter

- **One replica, `Recreate`.** The TCK keeps its ephemeral identities in memory, so a
  DSP callback must always reach the pod that started the run. Two pods —even
  briefly, during a rolling update— would break that. A few seconds of downtime on
  upgrade is the honest price.
- **The domain is the identity.** The public URL is also the TCK's `did:web`. It is
  written in exactly one place —the `https` listener of the Gateway— and Kustomize
  `replacements` copy it to the HTTP redirect, the routes and the `-public` flag.
- **Gateway API with cert-manager.** TLS is terminated on a Gateway with a
  certificate issued by cert-manager; plain HTTP redirects to HTTPS, because
  `did:web` only resolves over HTTPS. Security headers (HSTS, `nosniff`,
  `Referrer-Policy`) are set on the route.
- **Hardened pod.** Non-root, read-only root filesystem, no capabilities,
  `RuntimeDefault` seccomp, no service account token, requests and limits set.
- **Pinned versions.** The image tag is semver, never `latest`. Releasing is a tag in
  the repository and a one-line pull request bumping `newTag`; rolling back is
  reverting it.

## Guard rails in CI

`scripts/check-manifests.sh` renders every overlay, validates the schemas with
kubeconform, and fails the build if the production render:

- declares a `Namespace`, `Role` or `RoleBinding` (those belong to the platform and
  to Argo CD);
- uses an image without a semver tag;
- carries any lab flag (`-private-network`, `-no-control`, `-did-http`,
  `-search-domain`).

A separate, non-blocking job stays red while the production domain is still the
placeholder: the Argo CD registration is not merged until it is green.

## Outside Kubernetes

For a single VM, `deploy/compose` runs the same image behind Caddy, which obtains the
TLS certificate automatically. Same flags, same guarantees.

## Why it matters if you are adopting a data space

- **Run it where your data space runs.** The same manifests serve a lab next to your
  connectors and a public service.
- **Operable by design.** Declarative, reviewed in pull requests, reconciled by Argo
  CD, with no manual changes in production.
- **A template for your own components.** The same patterns —single source of truth
  for identity, Gateway API with TLS, CI guard rails— apply to connectors, data
  planes and issuers.

This closes the series. dataspace-tck is open source under Apache-2.0; issues,
pull requests and especially **drivers for other connector families** are welcome.

Repository: <https://github.com/teo-devops/dataspace-tck>
