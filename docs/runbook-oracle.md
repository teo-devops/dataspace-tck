# Runbook: the TCK as a public service on Oracle Cloud Always Free

One VM, Docker Compose, Caddy in front. The service is **stateless across
restarts** (runs live in memory and expire): if the VM is lost, rebuilding it from
this runbook is the recovery. Nothing needs a backup except `.env`.

The files and the security checklist are in
[`deploy/compose/README.md`](../deploy/compose/README.md); this runbook is the
operator's procedure around them.

**No SSH on the internet.** The operator reaches the VM over a private
[Tailscale](https://tailscale.com) network (a *tailnet*). Port 22 is opened to the
operator's IP only while the VM is first set up (§2–§5), and closed in §6. From
then on, the only ports open to the world are 80 and 443, and the operator's IP no
longer matters.

| | |
|---|---|
| Owner | the operator of the public instance |
| Target | 1 VM, Ubuntu 24.04, home region of the tenancy |
| Exposed | `80/tcp`, `443/tcp` (world); SSH only over the tailnet |
| Identity | `did:web:<domain>`: the domain must not change |
| Time to rebuild | ~20 minutes |

> **Automated version:** [`deploy/`](../deploy/README.md) does §2 to §8 with
> Terraform and Ansible, and can rebuild or move the host to another cloud. This
> runbook stays as the manual path and explains each piece.

## 0. Before you start

- A domain or subdomain you control, with 2FA on the account that manages its DNS.
- An SSH key pair on your machine, **with a passphrase**. One personal key for all
  your servers is easier to manage than one per server:
  `ssh-keygen -t ed25519 -C personal -f ~/.ssh/personal_ed25519`.
- A **Tailscale account** with 2FA on the identity provider you sign in with, and
  Tailscale installed and logged in on your machine (`tailscale status` lists it).
- Your public IP (`curl -s https://ifconfig.me`), for the temporary SSH rule.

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
   | `<your IP>/32` | TCP | 22 | SSH for setup only, **removed in §6** (replace the wizard's `0.0.0.0/0` rule) |

   Keep the ICMP rules the wizard adds (path MTU). Egress stays open: the TCK has
   to reach the connectors under test and resolve their `did:web`, and Tailscale
   needs it too. Tailscale needs **no ingress rule**: it connects outwards and
   traverses NAT on its own.

## 3. The VM

Compute → Instances → **Create instance**:

| Field | Value |
|---|---|
| Name | `tck` |
| Image | Canonical Ubuntu 24.04 |
| Shape | `VM.Standard.A1.Flex` (Ampere), **1 OCPU, 6 GB** — or `VM.Standard.E2.1.Micro` (1 GB) if A1 has no capacity |
| Network | `tck-vcn`, public subnet, **assign a public IPv4 address** |
| SSH keys | paste `~/.ssh/personal_ed25519.pub` |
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
ssh -i ~/.ssh/personal_ed25519 ubuntu@<public IP>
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

## 6. Private access with Tailscale, then close port 22

Still connected over the public IP:

```sh
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up --hostname=tck
```

`tailscale up` prints a login URL: open it on your machine and approve the VM in
your tailnet. No auth key is created, so there is nothing to store.

In the Tailscale admin console (Machines → `tck`):

1. **Disable key expiry.** A node's key expires after 180 days by default; on a
   server that means losing access without warning.
2. Check that **MagicDNS** is on (DNS tab), so the VM is reachable as `tck`.

On your machine, add the VM to `~/.ssh/config`:

```
Host tck
    HostName tck
    User ubuntu
    IdentityFile ~/.ssh/personal_ed25519
    IdentitiesOnly yes
```

**Check before closing anything:** `ssh tck` must work and `tailscale status` on
the VM must list your machine. Only then, in the Security List, **delete the
ingress rule for port 22**. From your machine, `ssh ubuntu@<public IP>` must now
time out, while `ssh tck` still works.

SSH stays the plain OpenSSH server with your key, carried over the tailnet; Tailscale
SSH is not used, so access does not depend on Tailscale's own SSH policies. `sshd`
keeps listening on all interfaces: binding it to the tailnet address alone breaks
if `tailscaled` starts after it, and the Security List already keeps 22 closed to
the world.

**Break-glass**, if the tailnet is unreachable (Tailscale outage, node logged out):
add the `<your IP>/32` rule for port 22 back to the Security List, connect with
`ssh -i ~/.ssh/personal_ed25519 ubuntu@<public IP>`, fix it, and delete the rule
again.

## 7. Deploy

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

## 8. Verify

```sh
curl -I https://<domain>/              # 200; HSTS, CSP, X-Frame-Options, Permissions-Policy
curl https://<domain>/healthz          # ok
curl https://<domain>/api/v1/service   # "public": "https://<domain>", sandbox issuer DID
```

Then, in the browser: run the DSP probe against a public connector and watch the
cases arrive live. From outside the tailnet, `nmap -Pn <public IP>` shows only 80
and 443: no 22.

## Operations

| Task | Procedure |
|---|---|
| SSH in | `ssh tck`, from any machine in your tailnet |
| Upgrade | set `TCK_VERSION=vX.Y.Z` in `.env`; `docker compose pull && docker compose up -d`; verify (§8) |
| Rollback | set the previous `TCK_VERSION`; same commands |
| Logs | `docker compose logs --tail 200 tck` (counts of runs only, never their content) |
| Restart | `docker compose restart tck` — ends runs in progress and **rotates the sandbox issuer key**: credentials it issued stop verifying |
| Host reboot | containers and `tailscaled` come back on their own; verify (§8) |
| A new machine of yours needs access | install Tailscale on it and log in; add the `Host tck` entry and its key to the VM's `authorized_keys` |
| A machine of yours is lost | remove it from the tailnet (admin console) and its key from `authorized_keys` |
| Rebuild from scratch | §3 to §8 with the same domain; point DNS at the new IP if it changed; remove the old `tck` machine from the tailnet first, or the new one gets another name |

## Incidents

| Symptom | Check | Action |
|---|---|---|
| Site unreachable | instance state in the console; `dig +short <domain>` | start the instance; fix DNS |
| `ssh tck` fails | `tailscale status` on your machine; the VM's entry in the admin console (expired? logged out?) | break-glass (§6) |
| Certificate errors | `docker compose logs proxy` | port 80 reachable from the internet? DNS correct? |
| Instance gone or stopped | Oracle e-mail about idle reclamation | rebuild (§3–§8); see note below |
| Abuse or a run hogging resources | `docker stats` | `docker compose restart tck`; limits in `compose.yaml` keep the host alive |
| Suspected compromise | `last`, `journalctl -u ssh`, unknown containers or tailnet machines | stop the instance, remove it from the tailnet, rebuild from scratch, rotate the SSH key |

**Idle reclamation.** Oracle may reclaim Always Free instances that stay idle for 7
days (95th percentile of CPU and network, and memory on A1, below 20%). A quiet
TCK can meet that. Do not generate artificial load to dodge the policy: keep this
runbook current so a rebuild is routine, and use a reserved IP so DNS survives it.
For an instance that must not disappear, use a paid shape.
