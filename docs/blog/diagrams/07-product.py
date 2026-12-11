from ks import node, path, label, zone, legend, page

# three columns: who comes to it, the question they ask, what they leave with
L, M, R = 64, 444, 864          # column x
LW, MW, RW = 296, 312, 272

body = "\n".join([
    zone(40, 72, 344, 460, "WHO COMES TO IT"),
    zone(420, 72, 360, 460, "THE QUESTION · ONE MODE EACH"),
    zone(840, 72, 320, 460, "WHAT THEY LEAVE WITH"),
    # who
    node(L, 116, LW, 112, "Connector developer", ["before a release:", "does it still interoperate?"], tag="BUILD"),
    node(L, 252, LW, 112, "New participant", ["first day in a data space:", "identity, credentials, data"], tag="JOIN"),
    node(L, 388, LW, 112, "Platform team", ["every commit, in CI:", "a gate, not a meeting"], tag="OPERATE"),
    # questions (contract = lavender, data = blue)
    node(M, 112, MW, 80, "Does it speak DSP?", ["probe · 6 cases · no identity"], tag="PRO"),
    node(M, 212, MW, 80, "Can it get credentials?", ["sandbox issuer · 1 case"], tag="SBX", style="contract"),
    node(M, 312, MW, 80, "Is my provider right?", ["TCK as consumer · 9 cases"], tag="CON", style="data"),
    node(M, 412, MW, 80, "Is my consumer right?", ["TCK as provider · 8 cases"], tag="PRV", style="data"),
    # arrows who -> questions -> outcome
    path(f"M {L + LW},172 C 402,172 402,152 {M - 2},152"),
    path(f"M {L + LW},308 C 402,308 402,252 {M - 2},252"),
    path(f"M {L + LW},308 C 402,308 402,352 {M - 2},352"),
    path(f"M {L + LW},444 C 402,444 402,452 {M - 2},452"),
    *[path(f"M {M + MW},{y} C 822,{y} 822,300 {R - 2},300", color="accent") for y in (152, 252, 352, 452)],
    # outcome
    node(R, 236, RW, 128, "A verdict with evidence", ["pass · fail · skipped", "request, status, response", "secrets redacted"], tag="REPORT", style="focal"),
    node(R, 116, RW, 88, "Live conversation", ["your connector ⇄ the TCK"], tag="WEB"),
    node(R, 396, RW, 104, "A file for your pipeline", ["markdown · json · junit", "exit 0 · 1 · 2"], tag="CI"),
    path(f"M {R + RW / 2},236 V 206", dashed=True),
    path(f"M {R + RW / 2},364 V 394", dashed=True),
    legend([("box", "contract", "Contract and identity"), ("box", "link", "Data travels"), ("box", "accent", "What you read")]),
])

page(__file__, "product", "dataspace-tck · the product",
     "Who comes to it, what they ask, what they leave with",
     "dataspace-tck on one page",
     "Three kinds of user (a connector developer, a new data space participant, a platform team) each ask one question, which maps to one mode: the DSP probe, sandbox credentials, testing a provider, or testing a consumer. Every mode ends in the same thing: a verdict per case with redacted evidence, shown live in the web and saved as Markdown, JSON or JUnit for a pipeline.",
     body)
