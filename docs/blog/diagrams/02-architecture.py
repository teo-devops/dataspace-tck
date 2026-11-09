from ks import node, path, label, zone, legend, page

body = "\n".join([
    zone(200, 176, 792, 312, "ONE PROCESS · NOTHING WRITTEN TO DISK"),
    # front-ends -> plan (fan-in on the plan's left edge)
    path("M 168,180 H 176 Q 184,180 184,188 V 248 Q 184,256 192,256 H 224"),
    path("M 168,276 H 224"),
    path("M 168,372 H 176 Q 184,372 184,364 V 304 Q 184,296 192,296 H 224"),
    # pipeline
    path("M 376,276 H 408"),
    path("M 560,276 H 592"),
    path("M 776,276 H 808"),
    path("M 968,276 H 1032", color="accent", width=1.6),
    # engine -> report
    path("M 484,316 V 392"),
    label(532, 346, "IN MEMORY"),
    # nodes
    node(40, 152, 128, 56, "dstck run", tag=None),
    node(40, 248, 128, 56, "dstck serve"),
    node(40, 344, 128, 56, "JSON API"),
    node(224, 236, 152, 80, "Plan", ["keys · aliases", "secrets marked"]),
    node(408, 236, 152, 80, "Engine", ["ordering · deps", "live events"]),
    node(592, 212, 184, 128, "Cases", ["PRO IDN CON PRV", "SBX INT DAT", "did:web · drivers"], tag="7 GROUPS"),
    node(808, 236, 160, 80, "Network guard", ["anti-SSRF", "redacted evidence"], style="focal"),
    node(1032, 236, 136, 80, "Data space", ["connectors", "issuers"], style="soft"),
    node(408, 392, 152, 72, "Report", ["md · json · junit"]),
    legend([("box", "accent", "The only way out"), ("dash", "#000000", "Process boundary"), ("line", "muted", "Call or result")]),
])

page(__file__, "architecture", "dataspace-tck · architecture",
     "One Go binary, zero dependencies, nothing retained",
     "One binary, nothing retained",
     "Three front-ends (CLI, web, JSON API) feed one plan and one engine that runs seven groups of cases; every request leaves through a single network guard that blocks private addresses and redacts evidence, and the report lives only in memory.",
     body)
