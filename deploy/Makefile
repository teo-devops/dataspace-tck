# dataspace-tck on a VM: Terraform builds the host, Ansible configures it.
# Full procedure and the reasons behind it: deploy/README.md.
#
#   make state-bucket      once per tenancy: the bucket for Terraform state (oci-state)
#   make init plan apply   the host (stack in STACK, default oci-free)
#   make inventory         Terraform output → ansible/inventory/hosts.yml
#   make configure         Ansible: hardening, Docker, Tailscale, the TCK
#   make check             what CI runs: fmt, validate, terraform test, ansible syntax
#
# The first configure goes over the public IP (admin_cidrs = your IP/32). After it:
#   make configure TAILNET=1     same playbook over the tailnet (host `tck`)
# and set admin_cidrs = [] + make apply to close port 22.
SHELL := /bin/bash
.DEFAULT_GOAL := help
.PHONY: help state-bucket init plan apply inventory configure check tf-check ansible-check destroy

STACK ?= oci-free
TF_DIR := terraform/stacks/$(STACK)
TF := terraform -chdir=$(TF_DIR)
ANSIBLE := cd ansible && ansible-playbook site.yml
EXTRA := $(if $(TAILNET),-e ansible_host=tck)

help:
	@sed -n '2,13p' Makefile | sed 's/^# \{0,1\}//'

state-bucket:
	terraform -chdir=terraform/stacks/oci-state init -input=false
	terraform -chdir=terraform/stacks/oci-state apply
	@echo "→ paste this into $(TF_DIR)/backend.hcl:"; terraform -chdir=terraform/stacks/oci-state output -raw backend_config

init:
	@test -f $(TF_DIR)/backend.hcl || { echo "✗ $(TF_DIR)/backend.hcl missing (make state-bucket, or copy backend.hcl.example)"; exit 1; }
	$(TF) init -input=false -backend-config=backend.hcl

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
