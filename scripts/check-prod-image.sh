#!/usr/bin/env bash
# Starts the image pinned in overlays/prod with the arguments prod gives it, and
# waits for /healthz. It catches a flag in the manifest that the pinned release
# does not have yet: the manifests are valid, but the container would exit.
#
# Needs kubectl, docker, curl and python3 with PyYAML.
set -euo pipefail
cd "$(dirname "$0")/.."

mapfile -t spec < <(kubectl kustomize overlays/prod | python3 -c '
import sys, yaml
for d in yaml.safe_load_all(sys.stdin):
    if d and d["kind"] == "Deployment":
        c = next(c for c in d["spec"]["template"]["spec"]["containers"] if c["name"] == "dstck")
        print(c["image"], *c["args"], sep="\n")
')
((${#spec[@]} > 1)) || { echo "✗ no dstck container in overlays/prod" >&2; exit 1; }
image=${spec[0]}
args=("${spec[@]:1}")
echo "· $image ${args[*]}"

docker pull -q "$image" >/dev/null
id=$(docker run -d --read-only --cap-drop ALL -p 127.0.0.1::8080 "$image" "${args[@]}")
trap 'docker rm -f "$id" >/dev/null' EXIT

for _ in $(seq 20); do
  [[ $(docker inspect -f '{{.State.Running}}' "$id") == true ]] || break
  addr=$(docker port "$id" 8080/tcp | head -1)
  if curl -fsS -m 2 "http://$addr/healthz" >/dev/null 2>&1; then
    echo "✓ the pinned image starts with prod's arguments"
    exit 0
  fi
  sleep 0.5
done
echo "✗ $image does not serve /healthz with prod's arguments:" >&2
docker logs "$id" 2>&1 | sed -n 1,5p >&2
exit 1
