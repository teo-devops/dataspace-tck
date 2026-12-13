# deploy/compose — the TCK as a public service on one VM

Caddy (TLS, security headers) in front of the TCK, on any Linux VM with Docker.
A free one is enough: the TCK is a single static binary that needs a few MiB of RAM.

The TCK must run as **one always-on process**: runs, its `did:web` identity and
the sandbox issuer key live in memory, and run notices stream over SSE. Serverless
platforms (functions with time limits that scale to zero or to several instances)
cannot host it.

## Deploy on a free VM (example: Oracle Cloud Always Free)

Step-by-step procedure, operations and incidents: [docs/runbook-oracle.md](../../docs/runbook-oracle.md).

1. **VM**: Ubuntu 24.04, shape `VM.Standard.A1.Flex` (ARM; the image builds for it).
   Upload your SSH public key; no password login.
2. **Network** (VCN Security List or NSG), ingress only:
   - `80/tcp` and `443/tcp` from `0.0.0.0/0`
   - `22/tcp` from **your IP only**, and only until private access works: the
     runbook moves SSH to a Tailscale network and then deletes this rule
3. **DNS**: an `A` record for your domain to the VM's public IP. The domain *is*
   the TCK's identity (`did:web:<domain>`): keep it stable and protect the account
   that controls it with 2FA.
4. **On the VM**:

   ```sh
   # Docker
   curl -fsSL https://get.docker.com | sudo sh
   sudo usermod -aG docker "$USER" && newgrp docker

   # Oracle's Ubuntu images ship iptables rules that block everything but 22
   sudo iptables -I INPUT 5 -p tcp -m multiport --dports 80,443 -j ACCEPT
   sudo netfilter-persistent save

   # Host hardening (see the checklist below)
   sudo apt-get install -y unattended-upgrades fail2ban
   sudo sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/; s/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
   sudo systemctl restart ssh

   # The TCK
   git clone https://github.com/teo-devops/dataspace-tck.git && cd dataspace-tck/deploy/compose
   cp .env.example .env        # set TCK_DOMAIN
   docker compose pull tck || true   # the published image, if you can read it
   docker compose up -d              # otherwise it is built here
   ```

5. **Upgrade**: change `TCK_VERSION` in `.env`, then `docker compose pull && docker compose up -d`.

## Security checklist

The TCK keeps no customer data: transferred data is hashed and discarded, secrets
are redacted, runs live in memory and expire. What is left to protect is the host,
its availability and the identity behind the domain. Proportionate measures:

| Layer | Measure | Where |
|---|---|---|
| Application | Anti-SSRF guard (no `-private-network`), proof of DID control, redacted evidence, request bodies capped, `-concurrency 4`, CSP with `frame-ancestors 'none'` | the TCK itself |
| Network | Only 80/443 open to the world; SSH only over a Tailscale network, with port 22 closed in the cloud firewall; the TCK's `:8080` never published | cloud firewall + host iptables + Tailscale |
| Host | SSH keys only, no root login, `unattended-upgrades`, `fail2ban` | VM |
| Containers | Distroless non-root TCK, read-only filesystem, all capabilities dropped, `no-new-privileges`, memory/CPU/PID limits | `compose.yaml` |
| Transport | Automatic HTTPS, HSTS, `X-Frame-Options`, `Permissions-Policy`, `nosniff` | `Caddyfile` |
| Identity | 2FA on the DNS/registrar account and on the cloud account | accounts |
| Operations | Rotated logs (10 MiB × 3); a budget alert at 0 so nothing leaves the free tier | `compose.yaml`, cloud console |

No request-size limit is set in Caddy on purpose: PUSH transfers deliver test
data to the TCK, and the TCK already caps the bodies it parses.

## Check it

```sh
curl -I https://<domain>/            # 200, with HSTS, CSP, X-Frame-Options
curl https://<domain>/api/v1/service # the public URL and the sandbox issuer DID
curl https://<domain>/healthz        # ok
```
