# Deploying dataspace-tck on a VM

Three ways to run the online service, from most manual to most automated:

| Way | Where | When |
|---|---|---|
| [`compose/`](compose/README.md) | any host with Docker | by hand; what the other two install |
| [`docs/runbook-oracle.md`](../docs/runbook-oracle.md) | Oracle Cloud, step by step in the console | to understand every piece once |
| **this directory**: Terraform + Ansible | Oracle Cloud Always Free today; any cloud or a machine at home tomorrow | to build, rebuild or move the host with one procedure |

Kubernetes (`overlays/prod` with Argo CD) is a separate path and does not use this.

## Design

```
terraform/                         one job: a reachable Ubuntu host with a firewall
  cloud-init/host.yaml             first boot, the same on every cloud
  modules/oci-host/                VCN, subnet, security list, instance (+ reserved IP)
  stacks/oci-state/                once: the Object Storage bucket for state
  stacks/oci-free/                 the host, with state in that bucket
  stacks/oci-guardrails/           tenancy quotas: only free resources can be created
ansible/                           one job: turn any such host into the service
  roles/base       updates, unattended-upgrades, fail2ban, SSH keys only, extra CAs
  roles/swap       swap on hosts with < 2 GB (E2.1.Micro), or the image build fails
  roles/firewall   OCI images: 80/443 before their iptables REJECT rule;
                   any other host: its own nftables table (80, 443, SSH)
  roles/docker     Docker Engine + Compose from Docker's apt repository, rotated logs
  roles/tailscale  Tailscale from its apt repository; joins with TS_AUTHKEY, tag:cloud
  roles/tck        deploy/compose at the pinned tag: pull the image or build it here
```

The line between the two is the **host contract**: Terraform hands Ansible a
public IP, an SSH user and a provider name; Ansible needs nothing else. That line
is what makes a migration cheap:

- **Nothing cloud-specific in Ansible** except one role that looks at the host
  before acting (`firewall`). No role reads the provider's name.
- **Nothing configured in Terraform** beyond the first boot: no software, no
  service files. Rebuilding is `apply` + `configure`.
- **No state on the host.** The TCK keeps nothing between runs (AGENTS.md §1);
  Caddy's certificates are re-issued on their own. A rebuild loses nothing.

Choices that make it robust, and why:

| Choice | Why |
|---|---|
| State in OCI Object Storage, versioned, with locking (`backend "oci"`, Terraform ≥ 1.12) | A lost laptop does not lose the state; two applies cannot run at once; a bad apply can be rolled back to the previous version |
| `make apply` only applies a saved plan | What is applied is exactly what was read |
| `ignore_changes` on the image and cloud-init | A newer Ubuntu image never rebuilds a running host; rebuilding is `terraform apply -replace` |
| Validations on inputs | `admin_cidrs` refuses `0.0.0.0/0`; `ssh_public_key` refuses anything that is not a public key |
| Only `ansible.builtin` modules | Nothing to install from Galaxy, nothing that breaks with a collection release |
| The source is shipped as a `git archive` of the tag | The host needs no GitHub credentials while the repository is private (`tck_source: clone` when it is public) |
| Idempotent playbook | A second run changes nothing; a build happens only if the image could not be pulled and the source changed |
| Provider and Terraform versions pinned (`~> 9.16`, lock file for four platforms) | The same plan on any machine |

## Procedure (Oracle Cloud Always Free)

Prerequisites: the account steps of the runbook (§0 and §1: home region, MFA,
budget alert), Terraform ≥ 1.12, ansible-core ≥ 2.18, the OCI CLI configured
(`~/.oci/config`, API key or `oci session authenticate`) and your SSH key.

```sh
cd deploy

# 1. Once per tenancy: the state bucket. Paste its output into backend.hcl.
cp terraform/stacks/oci-free/terraform.tfvars.example terraform/stacks/oci-free/terraform.tfvars
$EDITOR terraform/stacks/oci-free/terraform.tfvars   # region, tenancy, domain, admin_cidrs = ["<your IP>/32"]
TF_VAR_region=… TF_VAR_compartment_ocid=… make state-bucket
$EDITOR terraform/stacks/oci-free/backend.hcl

# 2. The host. Read the plan before applying it.
make init plan
make apply            # prints the DNS record: create it at your DNS provider

# 3. Configure it. With a tagged, one-off Tailscale auth key it joins the tailnet.
make inventory
TS_AUTHKEY=tskey-auth-… make configure

# 4. From now on over the tailnet; close port 22 to the internet.
ssh tck true                                   # must work first
$EDITOR terraform/stacks/oci-free/terraform.tfvars   # admin_cidrs = []
make plan apply

# 5. Once DNS resolves, check from outside.
make configure TAILNET=1 ARGS="--tags tck -e tck_check_public=true"
```

Upgrade: `make configure TAILNET=1 ARGS="--tags tck -e tck_version=vX.Y.Z"`, or
change `tck_version` in `ansible/group_vars/all/main.yml` and commit it.
Rollback is the same with the previous tag.

*Out of host capacity* on A1 is common: set `availability_domain_index = 1` (or
2), or `shape = "VM.Standard.E2.1.Micro"` (the `swap` role then makes the build
possible), and `make plan apply` again.

**A stale state lock** (`Error acquiring the state lock`) is what an `apply` cut
short by a reboot leaves behind. Check that `Who` in the message is your machine
and that no Terraform is running, then `terraform -chdir=terraform/stacks/oci-free
force-unlock <ID>`. List the instances before applying again: one created by the
interrupted run may be missing from the state.

**Break-glass** (tailnet unreachable): `admin_cidrs = ["<your IP>/32"]`, `make
plan apply`, `make configure` over the public IP, then back to `[]`.

## Adding a provider

1. `terraform/modules/<cloud>-host/` with the same inputs (`name`,
   `ssh_public_key`, `admin_cidrs`, `user_data`, `labels`) and outputs
   (`public_ip`, `ssh_user`, `instance_id`, `provider`), see
   `modules/oci-host/variables.tf`. Its firewall opens 80 and 443 to the world
   and 22 only to `admin_cidrs`.
2. Tests in `modules/<cloud>-host/tests/` with a mocked provider, at least the
   firewall ones in `modules/oci-host/tests/host.tftest.hcl`.
3. `terraform/stacks/<name>/` calling it, with its own remote state.
4. Ansible: nothing, unless the image has a quirk like OCI's iptables rules. Then
   a role that detects the quirk, never one that asks which cloud it is.

A VPS bought by hand, a machine at home or any existing server skips Terraform:
see the next section.

## Moving to another provider

The TCK keeps nothing, so moving is building the new host and pointing DNS at it.
The old one keeps serving until then.

```sh
make existing HOST=<new IP> DOMAIN=dataspacetck.eu   # Ubuntu 22.04+, a user with sudo
make configure                                       # the same playbook as on Oracle
make verify ARGS=--pre-dns                           # ports and redirect, before DNS
# change the A record, wait for it, and then:
make verify                                          # certificate, version, headers
```

Then remove the old host (`make destroy` for the Oracle one). To go back, restore
`ansible/inventory/hosts.yml.previous` and the A record.

Outside OCI there may be no firewall in front of the server, so the `firewall`
role gives it one. `SSH_FROM='["203.0.113.7/32"]'` limits SSH; the default is
anywhere, with keys only and fail2ban. If the rules would keep you out, the role
puts the previous ones back and fails.

## Not paying by accident (Oracle)

| Layer | What it does | Where |
|---|---|---|
| `paid_until` | A shape outside Always Free is refused without a date; from that day OCI's Resource Scheduler stops the instance every morning (05:00 UTC) | `modules/oci-host/cost-guard.tf` |
| Quotas | Nothing but Always Free compute and 200 GB of disk can be created; no load balancers or databases | `make guardrails-plan guardrails-apply` |
| Budget | E-mail when the month reaches the amount. It warns, it does not stop anything | by hand, runbook §1 |

- The stop goes through OCI's API and does not depend on your computer. A
  shutdown from inside the VM would keep billing.
- Quotas do not stop what already runs. With them at zero, a paid instance that
  was stopped cannot be created again: to do it on purpose,
  `make guardrails-plan ARGS="-var allow_paid_e5=true"`.
- They cover compute, block storage, load balancers and databases, not every OCI
  service. The guarantee against charges is not upgrading a trial account.

## What was validated, and how

- `make check` (also in CI): `terraform fmt`, `validate` of every module and
  stack, **9 `terraform test` runs** with a mocked OCI provider (only 80/443 open
  by default; 22 only to `admin_cidrs`; `0.0.0.0/0` and a private key refused;
  Flex vs fixed shapes; ephemeral vs reserved IP; availability domain bounds),
  and the playbook's syntax. Changing the module to open 22 to an extra range
  makes 2 of them fail.
- Provider argument names come from the provider's own schema
  (`terraform providers schema`, oracle/oci 9.16.0), not from memory.
- The playbook ran end to end on an **Ubuntu 24.04 VM (QEMU) booted with the
  same `cloud-init/host.yaml`**: 0 failures; the second run changed nothing;
  the service answered `/healthz` and `/` over HTTPS with HSTS, CSP and
  `X-Frame-Options`; SSH with a password was refused.
- The `firewall` role on the same VM with OCI's iptables layout recreated
  (accept 22, then `REJECT`): the rule lands before the `REJECT`, is saved to
  `rules.v4`, and a second run changes nothing. Measured there: the TCK
  answered **before** the rule too, because ports published by Docker go
  through DNAT and `FORWARD`, not `INPUT`. The rule stays for anything that is
  not behind Docker.
- The host firewall on an **Ubuntu 24.04 VM (QEMU) without OCI's rules**: a port
  opened on the host is not reachable, the service is, both survive a reboot, a
  second run changes nothing, and rules that shut SSH out are undone.
- **Against a real OCI tenancy** (eu-madrid-1, December 2026): the state bucket
  with its lock, the network and the security list were created, and a change to
  `admin_cidrs` was applied. A1.Flex and E2.1.Micro had no capacity (more than
  400 attempts), so the host is an E5.Flex paid by the trial credit, configured by
  the playbook and serving <https://dataspacetck.eu>. Its scheduled stop was
  brought forward once to see it work: OCI stopped the instance.
