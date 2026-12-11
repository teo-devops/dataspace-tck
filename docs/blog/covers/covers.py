"""LinkedIn covers (1200x627) for the dataspace-tck series, in the kubespace.es brand.

Writes one HTML file per cover next to this script; render them to PNG with Chrome
headless (see docs/blog/README.md). Every island line is a real excerpt of the
product (CLI output, case titles, plan keys, manifests), shortened to fit, never an
invented figure.
"""
from html import escape
from pathlib import Path

FONTS = ("https://fonts.googleapis.com/css2?family=Inter:wght@400;500&family=Geist:wght@500;600"
         "&family=Geist+Mono:wght@400;500&display=block")

# (slug, eyebrow, title, subtitle, island lines). Island markup: [c]..[/c] lavender
# (contract), [d]..[/d] blue (data), [m]..[/m] muted, [ok]..[/ok] pass.
COVERS = [
    ("00-announcement", "Open source · Apache-2.0",
     "An open interoperability check for data space connectors",
     "Point it at your connector. It joins the data space and plays the other side.",
     ["$ dstck cases", "", "[m]*[/m] PRO:01-01  protocol   DSP versions",
      "[m]*[/m] IDN:01-01  identity   own did:web", "[m]*[/m] CON:02-01  consumer   [c]negotiate[/c]",
      "[m]*[/m] CON:03-02  consumer   [d]data, complete[/d]", "[m]*[/m] PRV:03-01  provider   [d]transfer[/d]",
      "[m]*[/m] DAT:01-03  integrity  token revoked", "", "[m]drivers: edc-mgmt-v4[/m]"]),
    ("01-one-connector-is-enough", "Part 1 · The approach",
     "Testing a connector without building a second one",
     "The TCK becomes the other participant, with a real identity.",
     ["[m]# your connector ⇄ dataspace-tck[/m]", "", "[c]DSP · contract[/c]   ⇄", "[d]data transfer[/d]   ⇄",
      "", "[m]identity[/m]  did:web:tck.example.org:tck:…", "[m]creds[/m]     from the data space issuer",
      "", "[ok]✓[/ok] PASSED for what was run"]),
    ("02-architecture", "Part 2 · Architecture",
     "One Go binary. Zero dependencies. Nothing retained.",
     "Data hashed on the fly, secrets redacted, reports in memory only.",
     ["[m]// go.mod[/m]", "module github.com/teo-devops/dataspace-tck", "", "go 1.26.10", "",
      "[m]// no require block[/m]", "", "[m]$[/m] docker run …dataspace-tck:v0.4.0", "[m]  distroless · non-root · read-only fs[/m]"]),
    ("03-identity", "Part 3 · Identity",
     "Joining a data space as a participant",
     "did:web, DCP credentials, and a sandbox issuer for your first test.",
     ["[m]IDN:01-01[/m]  publish did:web", "[m]IDN:02-01[/m]  register as holder", "[m]IDN:03-01[/m]  [c]CredentialRequestMessage[/c]",
      "", "[m]CON:01-01[/m]  [c]catalog/request[/c] + self-issued token", "           ← [c]presentations/query[/c]",
      "[m]CON:01-02[/m]  no credentials → [ok]no dataset[/ok]"]),
    ("04-the-other-side", "Part 4 · DSP, both sides",
     "Negotiation, transfer and revocation, case by case",
     "And what testing real connectors taught me.",
     ["[c]REQUESTED → AGREED → VERIFIED → FINALIZED[/c]", "", "[d]TransferRequest → STARTED · EDR[/d]",
      "[d]GET + token[/d]  → 200 · sha256 ✓", "", "TERMINATED", "[d]GET + same token[/d] → [ok]refused[/ok]"]),
    ("05-web-to-ci", "Part 5 · Usage",
     "From a guided web to a CI gate",
     "The same plan in the browser and in your pipeline.",
     ["[m]# .github/workflows/connector.yml[/m]", "- run: |", "    dstck run -plan plans/staging.json \\",
      "      -format junit -output tck.xml", "", "[m]exit 0[/m]  [ok]passed[/ok]", "[m]exit 1[/m]  a case failed",
      "[m]exit 2[/m]  the TCK could not start"]),
    ("06-gitops", "Part 6 · Operations",
     "Production-ready with GitOps",
     "Kubernetes, Gateway API, cert-manager and Argo CD.",
     ["[m]# overlays/prod/kustomization.yaml[/m]", "namespace: dataspace-tck", "images:",
      "  - name: ghcr.io/teo-devops/dataspace-tck", "    newTag: [d]v0.4.0[/d]", "",
      "[m]1 replica · Recreate · TLS on the Gateway[/m]", "[m]only Argo CD writes[/m]"]),
    ("07-the-product", "Part 7 · The product",
     "Four questions about your connector, one report",
     "Who it is for, what a session looks like, and what you take away.",
     ["[m]# what do you want to check?[/m]", "", "probe      does it speak DSP?",
      "[c]sandbox[/c]    can it get credentials?", "[d]provider[/d]   is my provider right?",
      "[d]consumer[/d]   is my consumer right?", "", "[m]→[/m] pass · fail · skipped", "[m]  evidence, secrets redacted[/m]"]),
]


def mark(line):
    s = escape(line)
    for tag, cls in (("c", "c"), ("d", "d"), ("m", "m"), ("ok", "ok")):
        s = s.replace(f"[{tag}]", f'<span class="{cls}">').replace(f"[/{tag}]", "</span>")
    return s or "&nbsp;"


def html(eyebrow, title, subtitle, lines):
    island = "".join(f"<div>{mark(l)}</div>" for l in lines)
    return f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<link href="{FONTS}" rel="stylesheet">
<style>
html,body{{margin:0;padding:0;width:1200px;height:627px;overflow:hidden}}
body{{background:#f7f7f1;background-image:radial-gradient(rgba(0,0,0,.075) 0.9px,transparent 1.3px);
  background-size:14px 14px;font-family:Inter,system-ui,sans-serif;color:#000;
  font-feature-settings:'cv03','cv04','cv09','cv11';display:grid;grid-template-columns:1fr 520px;gap:48px;
  padding:64px 64px 56px;box-sizing:border-box}}
.l{{display:flex;flex-direction:column}}
.brand{{display:flex;align-items:center;gap:10px;font-size:18px;font-weight:500;letter-spacing:-0.01em}}
.eyebrow{{margin-top:56px;font-family:Geist,Inter,sans-serif;font-weight:600;font-size:16px;color:#244cff}}
h1{{margin:14px 0 0;font-size:50px;line-height:1.12;font-weight:400;letter-spacing:-0.02em}}
p{{margin:18px 0 0;font-size:19px;line-height:1.45;color:#2b2b2b;max-width:30ch}}
.foot{{margin-top:auto;font-family:'Geist Mono',monospace;font-size:13px;color:#5f5f5a}}
.island{{background:#1d1f21;border-radius:16px;padding:36px 34px;color:#fff;font-family:'Geist Mono',monospace;
  font-size:16px;line-height:1.75;white-space:pre;overflow:hidden;align-self:center;
  background-image:radial-gradient(rgba(255,255,255,.07) 0.8px,transparent 1.2px);background-size:10px 10px}}
.c{{color:#c3aeff}} .d{{color:#6aa8ff}} .m{{color:#9a9a9a}} .ok{{color:#ffffff;background:#244cff;padding:0 4px;border-radius:3px}}
.bar{{display:flex;gap:6px;margin-bottom:22px}} .bar i{{width:28px;height:4px;border-radius:2px;background:#c3aeff}} .bar i+i{{background:#6aa8ff}}
</style></head>
<body>
<div class="l">
  <div class="brand"><svg width="24" height="22" viewBox="0 0 32 30" aria-hidden="true"><circle cx="7" cy="15" r="5" fill="none" stroke="#000" stroke-width="2"/><circle cx="25" cy="15" r="5" fill="#244cff"/><path d="M12 13 H20 M12 17 H20" stroke="#000" stroke-width="2"/></svg>dataspace-tck</div>
  <div class="eyebrow">{escape(eyebrow)}</div>
  <h1>{escape(title)}</h1>
  <p>{escape(subtitle)}</p>
  <div class="foot">DSP 2025-1 · DCP 1.0 · not an official TCK</div>
</div>
<div class="island"><div class="bar"><i></i><i></i></div>{island}</div>
</body></html>
"""


if __name__ == "__main__":
    here = Path(__file__).parent
    for slug, eyebrow, title, subtitle, lines in COVERS:
        (here / f"{slug}.html").write_text(html(eyebrow, title, subtitle, lines), encoding="utf-8")
        print(slug)
