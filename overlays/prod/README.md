# overlays/prod — the TCK as a public service with Argo CD

This is the `path` read by the `dataspace-tck` Application in a GitOps control
plane (for example [Argo-cd-Labs](https://github.com/teo-devops/Argo-cd-Labs),
archetype `stateless`). Nothing here is applied with `kubectl`: it changes through
a PR and Argo CD converges.

```
1 workload = 1 namespace (dataspace-tck) = 1 AppProject = 1 Application = this repo
```

## What it deploys

| Object | Purpose |
|---|---|
| `Deployment` `dataspace-tck` | 1 replica, `Recreate`: identities live in memory and there can never be two pods |
| `Service` `dataspace-tck` | `:8080` inside the namespace |
| `Gateway` `dataspace-tck` | `http` and `https` listeners, TLS terminated with a cert-manager certificate |
| `HTTPRoute` `dataspace-tck` | https → TCK, with the security headers from the Caddyfile |
| `HTTPRoute` `dataspace-tck-redireccion` | http → https |

Public service mode: no `-private-network` (the anti-SSRF guard rejects private
IPs), proof of DID control required, `did:web` over https and `-sandbox`. Lab flags
are forbidden here and CI checks it (`scripts/check-manifests.sh`).

## The domain

It is written in **one place**: the `hostname` of the `https` listener in
`gateway.yaml`. The `replacements` in `kustomization.yaml` copy it to the `http`
listener, the routes and `-public`. It is also the TCK's identity:
`did:web:<domain>`. Changing it changes the DID connectors know it by.

While it is `tck.example.org`, the CI check `prod-ready` fails and the Argo CD
registration is not merged. It runs on pull requests that touch this overlay, and
on demand from the Actions tab (`prod-ready` workflow); it does not run on `main`.

## Target prerequisites

The workload does not bring them: they belong to the platform. Before the first sync:

1. **Gateway API** (`v1` CRDs) and the **`traefik` GatewayClass**, with Traefik
   listening on the `web` (8000) and `websecure` (8443) entrypoints and the latter
   exposed. The listeners' `port` values must be **the entrypoints of the target's
   Traefik**: the chart uses 8000/8443, but some installations use `:80`/`:443`.
   If they do not match, the Gateway serves no traffic.
2. **cert-manager** with Gateway API enabled (`--enable-gateway-api` /
   `config.enableGatewayAPI: true`) and a **`letsencrypt` ClusterIssuer** (or
   whatever it is called, changing the annotation in `gateway.yaml`).
3. **DNS**: the domain points to Traefik's LoadBalancer. With HTTP-01 the `http`
   listener has to be reachable from outside.
4. **`ghcr-pull` Secret** in the namespace, only while the image package is
   private, created by hand **before merging the registration**. It never goes in Git:

   ```sh
   kubectl create namespace dataspace-tck
   kubectl -n dataspace-tck create secret docker-registry ghcr-pull \
     --docker-server=ghcr.io --docker-username=<user> --docker-password=<PAT with read:packages>
   ```

5. **Egress to the Internet** from the pod: the TCK calls the connectors under
   test and resolves their `did:web`.

## Releasing a version

1. Tag `vX.Y.Z` in this repo: CI builds and publishes `ghcr.io/teo-devops/dataspace-tck:vX.Y.Z`.
2. A PR that changes `newTag` in `kustomization.yaml`. Once merged, Argo CD deploys it.

Rollback: revert that PR.
