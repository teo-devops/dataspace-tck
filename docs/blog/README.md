# The dataspace-tck series

| # | Post | Image |
|---|---|---|
| 0 | [An open interoperability check for data space connectors](00-announcement.md) | [cover](covers/00-announcement.png) |
| 1 | [Testing a connector without building a second one](01-one-connector-is-enough.md) | [context](img/01-context.png) |
| 2 | [One Go binary, zero dependencies, nothing retained](02-architecture.md) | [architecture](img/02-architecture.png) |
| 3 | [Joining a data space as a participant](03-identity.md) | [identity](img/03-identity.png) |
| 4 | [Playing the other side: negotiation, transfer and revocation](04-the-other-side.md) | [consumer](img/04-consumer.png) |
| 5 | [From a guided web to a CI gate](05-web-to-ci.md) | [usage](img/05-usage.png) |
| 6 | [Production-ready with GitOps](06-gitops.md) | [GitOps](img/06-gitops.png) |
| 7 | [Four questions about your connector, one report](07-the-product.md) | [cover](covers/07-the-product.png) · [product](img/07-product.png) |

Short LinkedIn announcements for each part: [`linkedin.md`](linkedin.md).

## Regenerating the images

- **Diagrams**: `diagrams/*.py` (with the shared `diagrams/ks.py`) write the HTML
  sources; `01-context.html` is hand-written. Each is exported to `img/<name>.svg`
  and rasterised to `img/<name>.png` at 2× (1200×632 → 2400×1264).
- **Covers**: `covers/covers.py` writes one HTML page per cover; render each at
  1200×627 with 2× scale.

```sh
cd docs/blog && python3 -m http.server 18110 &
cd diagrams && python3 02-architecture.py      # and the others
google-chrome --headless=new --force-device-scale-factor=2 --window-size=1200,627 \
  --screenshot=covers/00-announcement.png http://127.0.0.1:18110/covers/00-announcement.html
```

Visual style: parchment ground, black ink, one cobalt accent for the focal element,
lavender for contract and identity, blue for data. Fonts: Inter, Geist, Geist Mono.
