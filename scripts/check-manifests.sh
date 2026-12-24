#!/usr/bin/env bash
# Renders the overlays and checks what Argo CD and the public service require.
#
#   scripts/check-manifests.sh           # render, schemas and guards
#   scripts/check-manifests.sh --domain  # also fails if prod still uses example.org
#
# Needs kubectl (it ships kustomize). If kubeconform is on PATH, schemas are validated too.
set -euo pipefail
cd "$(dirname "$0")/.."

failures=0
bad() { echo "✗ $*" >&2; failures=$((failures + 1)); }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

for o in kind kind-demo kind-edc100 prod; do
  kubectl kustomize "overlays/$o" > "$tmp/$o.yaml" || { bad "overlays/$o does not render"; continue; }
  echo "✓ overlays/$o renders"
done

if command -v kubeconform >/dev/null; then
  kubeconform -strict -summary \
    -schema-location default \
    -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
    "$tmp"/*.yaml || bad "kubeconform"
else
  echo "· kubeconform not on PATH: skipping schema validation"
fi

prod="$tmp/prod.yaml"
# What the AppProject rejects, or what a workload repo must not declare.
grep -nE '^kind: (Namespace|Role|RoleBinding|ClusterRole|ClusterRoleBinding)$' "$prod" \
  && bad "prod declares resources that belong to the platform or to Argo CD"
grep -nE 'image: ' "$prod" | grep -vE ':v[0-9]+\.[0-9]+\.[0-9]+(@sha256:[0-9a-f]{64})?$' \
  && bad "prod uses an image without a semver tag"
# Lab flags, with their v0.3 aliases.
grep -nE -- '-(private-network|no-control|did-http|search-domain|red-privada|sin-control|dominio-busqueda)' "$prod" \
  && bad "prod carries lab flags"
grep -q 'imagePullPolicy: Never' "$prod" && bad "prod with imagePullPolicy: Never"

if [[ "${1:-}" == "--domain" ]]; then
  grep -n 'example\.org' "$prod" && bad "prod still uses the example domain: change the https hostname in overlays/prod/gateway.yaml"
fi

if ((failures)); then
  echo "✗ $failures check(s) failed" >&2
  exit 1
fi
echo "✓ manifests OK"
