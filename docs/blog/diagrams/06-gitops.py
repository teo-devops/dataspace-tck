from ks import node, path, label, zone, legend, page

body = "\n".join([
    zone(560, 96, 456, 432, "KUBERNETES CLUSTER"),
    # workload repo -> registry (CI builds the image on a tag)
    path("M 272,180 H 342"),
    # workload repo -> Argo CD (reads overlays/prod)
    path("M 156,224 V 344 Q 156,352 164,352 H 582"),
    label(368, 358, "READS"),
    # platform repo -> Argo CD (AppProject + Application)
    path("M 272,468 H 540 Q 548,468 548,460 V 408 Q 548,400 556,400 H 582"),
    label(404, 446, "APP + PROJECT"),
    # Argo CD -> TCK
    path("M 760,376 H 814", color="ink", width=1.6),
    label(788, 346, "SYNC", "ink"),
    # internet -> gateway -> TCK
    path("M 1032,184 H 986", color="link"),
    path("M 900,232 V 326", color="link"),
    label(936, 272, "HTTPS", "link"),
    # nodes
    node(40, 136, 232, 88, "dataspace-tck repo", ["overlays/prod"], tag="GIT"),
    node(344, 136, 192, 88, "ghcr.io image", ["built by CI on a tag"], tag="REGISTRY"),
    node(40, 424, 232, 88, "GitOps control plane", ["AppProject · Application"], tag="GIT"),
    node(584, 328, 176, 96, "Argo CD", ["selfHeal on", "prune off"], style="dark"),
    node(816, 136, 168, 96, "Gateway", ["TLS · cert-manager"], tag="GATEWAY API", style="data"),
    node(816, 328, 168, 96, "dataspace-tck", ["1 replica", "Recreate"], tag="POD", style="focal"),
    node(1032, 136, 136, 96, "Connectors", ["did:web", "over https"], style="soft"),
    legend([("line", "ink", "Only Argo CD writes"), ("line", "link", "Public traffic"), ("line", "muted", "Read or build")]),
])

page(__file__, "gitops", "dataspace-tck · deployment",
     "Production-ready with GitOps: Kubernetes, Gateway API and Argo CD",
     "GitOps deployment",
     "CI builds a versioned image from the dataspace-tck repository; Argo CD reads overlays/prod and the AppProject and Application from the GitOps control plane and is the only one that writes to the cluster, where a Gateway with a cert-manager certificate routes connectors over https to a single TCK pod.",
     body)
