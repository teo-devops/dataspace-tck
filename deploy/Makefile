# dataspace-tck on a VM: Terraform builds the host, Ansible configures it.
# Full procedure and the reasons behind it: deploy/README.md.
#
#   make state-bucket      once per tenancy: the bucket for Terraform state (oci-state)
#   make init plan apply   the host (stack in STACK, default oci-free)
#   make guardrails-plan guardrails-apply   tenancy quotas: only free resources (oci-guardrails)
#   make existing HOST= DOMAIN=   a server Terraform did not make → the same inventory
#   make inventory         Terraform output → ansible/inventory/hosts.yml
#   make configure         Ansible: hardening, Docker, Tailscale, the TCK
#   make verify            the deployed service, from outside
#   make check             what CI runs: fmt, validate, terraform test, ansible syntax
#
# The first configure goes over the public IP (admin_cidrs = your IP/32). After it:
#   make configure TAILNET=1     same playbook over the tailnet (host `tck`)
# and set admin_cidrs = [] + make apply to close port 22.
SHELL := /bin/bash
.DEFAULT_GOAL := help
.PHONY: help state-bucket init plan apply guardrails-plan guardrails-apply inventory existing configure verify check tf-check ansible-check destroy

STACK ?= oci-free
TF_DIR := terraform/stacks/$(STACK)
TF := terraform -chdir=$(TF_DIR)
ANSIBLE := cd ansible && ansible-playbook site.yml
EXTRA := $(if $(TAILNET),-e ansible_host=tck)

help:
	@sed -n '2,15p' Makefile | sed 's/^# \{0,1\}//'

state-bucket:
	terraform -chdir=terraform/stacks/oci-state init -input=false
	terraform -chdir=terraform/stacks/oci-state apply
	@echo "→ paste this into $(TF_DIR)/backend.hcl:"; terraform -chdir=terraform/stacks/oci-state output -raw backend_config

init:
	@test -f $(TF_DIR)/backend.hcl || { echo "✗ $(TF_DIR)/backend.hcl missing (make state-bucket, or copy backend.hcl.example)"; exit 1; }
	$(TF) init -input=false -backend-config=backend.hcl

# Tenancy-wide quotas. Same backend and tfvars as the host, its own state key.
GUARD := terraform -chdir=terraform/stacks/oci-guardrails
guardrails-plan:
	@test -f terraform/stacks/oci-free/backend.hcl || { echo "✗ backend.hcl missing (make state-bucket)"; exit 1; }
	$(GUARD) init -input=false -backend-config=../oci-free/backend.hcl -backend-config=key=dataspace-tck/oci-guardrails.tfstate
	$(GUARD) plan -compact-warnings $(foreach v,region tenancy_ocid config_file_profile auth,-var '$(v)=$(shell sed -nE 's/^$(v) *= *"([^"]*)".*/\1/p' terraform/stacks/oci-free/terraform.tfvars 2>/dev/null)') $(ARGS) -out=tfplan

guardrails-apply:
	@test -f terraform/stacks/oci-guardrails/tfplan || { echo "✗ no saved plan: make guardrails-plan first, and read it"; exit 1; }
	$(GUARD) apply tfplan && rm -f terraform/stacks/oci-guardrails/tfplan

plan:
	$(TF) plan -out=tfplan

apply:
	@test -f $(TF_DIR)/tfplan || { echo "✗ no saved plan: make plan first, and read it"; exit 1; }
	$(TF) apply tfplan && rm -f $(TF_DIR)/tfplan
	@$(TF) output -raw dns_record; echo "   ← the DNS record to create"

inventory:
	@mkdir -p ansible/inventory
	@# Through a pipe: Terraform 1.17 (snap) writes nothing when -raw goes straight to a file.
	@$(TF) output -raw ansible_inventory | cat > ansible/inventory/hosts.yml
	@test -s ansible/inventory/hosts.yml || { echo "✗ empty inventory: is the host created? (terraform output)"; exit 1; }
	@echo "✓ ansible/inventory/hosts.yml"; cat ansible/inventory/hosts.yml

# Any server Terraform did not make: a VPS, a machine at home.
#   make existing HOST=203.0.113.10 DOMAIN=example.org [SSH_USER=ubuntu] [SSH_FROM='["203.0.113.7/32"]']
SSH_USER ?= ubuntu
SSH_FROM ?= ["any"]
existing:
	@test -n "$(HOST)" -a -n "$(DOMAIN)" || { echo "✗ usage: make existing HOST=<ip> DOMAIN=<domain>"; exit 1; }
	@mkdir -p ansible/inventory
	@test ! -f ansible/inventory/hosts.yml || cp ansible/inventory/hosts.yml ansible/inventory/hosts.yml.previous
	@printf 'all:\n  hosts:\n    tck:\n      ansible_host: "%s"\n      ansible_user: "%s"\n      host_provider: generic\n      tck_domain: "%s"\n      firewall_ssh_from: %s\n' '$(HOST)' '$(SSH_USER)' '$(DOMAIN)' '$(SSH_FROM)' > ansible/inventory/hosts.yml
	@echo "✓ ansible/inventory/hosts.yml (the previous one is in hosts.yml.previous)"; cat ansible/inventory/hosts.yml

# From outside. Before moving DNS: make verify ARGS=--pre-dns
inv = $(shell sed -nE 's/^ *"?$(1)"?: *"?([^" ]+)"?.*/\1/p' ansible/inventory/hosts.yml 2>/dev/null)
verify:
	@./verify.sh "$(call inv,tck_domain)" "$(call inv,ansible_host)" $(ARGS)

configure:
	@test -f ansible/inventory/hosts.yml || { echo "✗ no inventory: make inventory (or copy hosts.example.yml)"; exit 1; }
	$(ANSIBLE) $(EXTRA) $(ARGS)

check: tf-check ansible-check

tf-check:
	terraform fmt -recursive -check terraform
	@for d in terraform/modules/* terraform/stacks/*; do \
	  echo "validate $$d"; terraform -chdir=$$d init -backend=false -input=false >/dev/null && terraform -chdir=$$d validate -no-color || exit 1; done
	@for d in terraform/modules/*; do [ -d $$d/tests ] && { echo "test $$d"; terraform -chdir=$$d test -no-color || exit 1; }; done; true

ansible-check:
	cd ansible && ansible-playbook --syntax-check -i inventory/hosts.example.yml site.yml

# Never from a habit: it deletes the VM (the reserved IP too, if any).
destroy:
	@read -r -p "Destroy the $(STACK) host? Type the stack name: " a; [ "$$a" = "$(STACK)" ] || { echo aborted; exit 1; }
	$(TF) destroy
