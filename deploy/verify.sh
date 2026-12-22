#!/usr/bin/env bash
# Checks a deployed service from outside, whichever provider hosts it.
#   verify.sh <domain> <host IP>             DNS, redirect, TLS, version, headers, ports
#   verify.sh <domain> <host IP> --pre-dns   what can be checked before moving DNS
set -uo pipefail
domain=${1:?domain}; ip=${2:?host IP}; mode=${3:-}
want=${TCK_VERSION:-$(sed -nE 's/^tck_version: *([^ ]+).*/\1/p' "$(dirname "$0")/ansible/group_vars/all/main.yml")}
failures=0
ok() { echo "✓ $*"; }
bad() { echo "✗ $*"; failures=$((failures + 1)); }
open() { timeout 5 bash -c "exec 3<>/dev/tcp/$ip/$1" 2>/dev/null; }

to=$(curl -sS -m 10 -o /dev/null -w '%{redirect_url}' --resolve "$domain:80:$ip" "http://$domain/" 2>/dev/null)
[[ $to == "https://$domain/" ]] && ok "port 80 redirects to https" || bad "port 80: expected a redirect to https://$domain/, saw '${to:-no answer}'"
open 443 && ok "port 443 open" || bad "port 443 closed"
for p in 8080 2375; do open "$p" && bad "port $p is open to the internet" || ok "port $p closed"; done
open 22 && echo "· port 22 reachable from here" || ok "port 22 closed from here"

if [[ $mode != --pre-dns ]]; then
  seen=$(getent ahostsv4 "$domain" | awk '{print $1; exit}')
  [[ $seen == "$ip" ]] && ok "DNS points at $ip" || bad "DNS: expected $ip, saw ${seen:-nothing}"
  # --resolve: the host is checked even while a resolver still has the old address.
  get() { curl -sS -m 10 --resolve "$domain:443:$ip" "$@" 2>&1; }
  h=$(get "https://$domain/healthz")
  [[ $h == ok ]] && ok "healthz, with a valid certificate" || bad "healthz: expected ok, saw '${h:0:160}'"
  v=$(get "https://$domain/api/v1/service" | sed -nE 's/.*"version":"([^"]+)".*/\1/p')
  [[ $v == "$want" ]] && ok "version $v" || bad "version: expected $want, saw '${v:-none}'"
  headers=$(get -I "https://$domain/")
  for k in strict-transport-security content-security-policy x-frame-options; do
    grep -qi "^$k:" <<<"$headers" && ok "$k" || bad "header $k missing"
  done
fi
((failures == 0)) || { echo "✗ $failures check(s) failed"; exit 1; }
echo "✓ service OK"
