# Runbook: the TCK as a public service on Oracle Cloud Always Free

One VM, Docker Compose, Caddy in front. The service is **stateless across
restarts** (runs live in memory and expire): if the VM is lost, rebuilding it from
this runbook is the recovery. Nothing needs a backup except `.env`.

This runbook is the operator procedure; the files and the security checklist are in
[`deploy/compose/README.md`](../deploy/compose/README.md); this runbook is the
operator's procedure around them.

| | |
|---|---|
| Owner | the operator of the public instance |
| Target | 1 VM, Ubuntu 24.04, home region of the tenancy |
| Exposed | `80/tcp`, `443/tcp` (world); `22/tcp` (operator's IP only) |
| Identity | `did:web:<domain>`: the domain must not change |
| Time to rebuild | ~20 minutes |

## 0. Before you start

- A domain or subdomain you control, with 2FA on the account that manages its DNS.
- An SSH key pair on your machine (`ssh-keygen -t ed25519 -f ~/.ssh/tck-oci`).
- Your public IP (`curl -s https://ifconfig.me`), for the SSH rule.

## 1. Oracle Cloud account

1. Sign up for Oracle Cloud Free Tier. A card is asked for verification.
2. **Choose the home region carefully: it cannot be changed**, and Always Free
   compute and block volumes only exist in the home region. Pick one close to
   the connectors you will test.
3. Enable MFA on the account (Profile → Security → Multi-factor authentication).
4. Create a **budget alert** (Billing → Budgets) at a small amount, e.g. 1 €, so
   anything leaving the free tier is noticed at once.

## 2. Network (VCN)

1. Networking → Virtual Cloud Networks → **Start VCN Wizard** → *Create VCN with
   Internet Connectivity*. Name it `tck-vcn`; defaults for the rest.
2. Open the **public subnet's Security List** (`Default Security List for tck-vcn`)
   and leave exactly these **ingress** rules:

   | Source | Protocol | Port | Purpose |
   |---|---|---|---|
   | `0.0.0.0/0` | TCP | 80 | certificate issuance and redirect to https |
   | `0.0.0.0/0` | TCP | 443 | the service |
   | `<your IP>/32` | TCP | 22 | SSH (replace the wizard's `0.0.0.0/0` rule) |

   Keep the ICMP rules the wizard adds (path MTU). Egress stays open: the TCK has
   to reach the connectors under test and resolve their `did:web`.

## 3. The VM

Compute → Instances → **Create instance**:

| Field | Value |
|---|---|
| Name | `tck` |
| Image | Canonical Ubuntu 24.04 |
| Shape | `VM.Standard.A1.Flex` (Ampere), **1 OCPU, 6 GB** — or `VM.Standard.E2.1.Micro` (1 GB) if A1 has no capacity |
| Network | `tck-vcn`, public subnet, **assign a public IPv4 address** |
| SSH keys | paste `~/.ssh/tck-oci.pub` |
| Boot volume | default size |

Notes:

- Always Free covers up to 2 OCPUs and 12 GB on A1 in total, two E2.1.Micro
  instances, 200 GB of block storage and 10 TB/month of outbound data. The TCK
  needs a fraction of the smallest shape.
- *Out of host capacity* on A1 is common: retry later, try another availability
  domain, or use E2.1.Micro.
- **Stable IP**: the default public IP is ephemeral and lost if the instance is
  re-created. To keep DNS unchanged across rebuilds, use a *reserved* public IP
  (Networking → IP Management); check its cost in your tenancy first.

## 4. DNS

Create an `A` record `<domain> → <public IP>` and wait until it resolves:

```sh
dig +short <domain>
```

Caddy cannot obtain the certificate until it does.

## 5. Host setup

```sh
ssh -i ~/.ssh/tck-oci ubuntu@<public IP>
```

```sh
sudo apt-get update && sudo apt-get -y full-upgrade

# Oracle's Ubuntu images ship iptables rules that only allow 22: open 80/443
sudo iptables -I INPUT 5 -p tcp -m multiport --dports 80,443 -m state --state NEW -j ACCEPT
sudo netfilter-persistent save

# SSH: keys only, no root
sudo sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/; s/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
sudo systemctl restart ssh

# Security updates and brute-force protection
sudo apt-get install -y unattended-upgrades fail2ban
sudo dpkg-reconfigure -f noninteractive unattended-upgrades

# Docker
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker ubuntu && newgrp docker
```

Check: from another terminal, `ssh -o PreferredAuthentications=password ubuntu@<IP>`
must be refused.

## 6. Deploy

```sh
git clone https://github.com/teo-devops/dataspace-tck.git
cd dataspace-tck/deploy/compose
cp .env.example .env
sed -i 's/^TCK_DOMAIN=.*/TCK_DOMAIN=<domain>/' .env

docker compose pull tck || true   # the published image, if readable
docker compose up -d              # otherwise it is built here (a few minutes on A1)
docker compose ps
```

If the repository is private, clone with a read-only deploy key instead.

## 7. Verify

```sh
curl -I https://<domain>/              # 200; HSTS, CSP, X-Frame-Options, Permissions-Policy
curl https://<domain>/healthz          # ok
curl https://<domain>/api/v1/service   # "public": "https://<domain>", sandbox issuer DID
```

Then, in the browser: run the DSP probe against a public connector and watch the
cases arrive live. From outside your IP, `nmap -Pn <public IP>` shows only 80 and 443.

## Operations

| Task | Procedure |
|---|---|
| Upgrade | set `TCK_VERSION=vX.Y.Z` in `.env`; `docker compose pull && docker compose up -d`; verify (§7) |
| Rollback | set the previous `TCK_VERSION`; same commands |
| Logs | `docker compose logs --tail 200 tck` (counts of runs only, never their content) |
| Restart | `docker compose restart tck` — ends runs in progress and **rotates the sandbox issuer key**: credentials it issued stop verifying |
| Host reboot | containers come back on their own (`restart: unless-stopped`); verify (§7) |
| Change your SSH IP | edit the port 22 rule in the Security List |
| Rebuild from scratch | §3 to §7 with the same domain; point DNS at the new IP if it changed |

## Incidents

| Symptom | Check | Action |
|---|---|---|
| Site unreachable | instance state in the console; `dig +short <domain>` | start the instance; fix DNS |
| Certificate errors | `docker compose logs proxy` | port 80 reachable from the internet? DNS correct? |
| Instance gone or stopped | Oracle e-mail about idle reclamation | rebuild (§3–§7); see note below |
| Abuse or a run hogging resources | `docker stats` | `docker compose restart tck`; limits in `compose.yaml` keep the host alive |
| Suspected compromise | `last`, `journalctl -u ssh`, unknown containers | stop the instance, rebuild from scratch, rotate the SSH key |

**Idle reclamation.** Oracle may reclaim Always Free instances that stay idle for 7
days (95th percentile of CPU and network, and memory on A1, below 20%). A quiet
TCK can meet that. Do not generate artificial load to dodge the policy: keep this
runbook current so a rebuild is routine, and use a reserved IP so DNS survives it.
For an instance that must not disappear, use a paid shape.
