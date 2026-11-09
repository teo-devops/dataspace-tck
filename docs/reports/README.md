# Example reports

These are **real** reports, unedited: they come from running the TCK against an
Eclipse Dataspace Components (EDC) Minimum Viable Dataspace on KinD.

| Report | Plan | Result |
|---|---|---|
| [`example-protocol.md`](example-protocol.md) | DSP probe of the provider (`levels: ["protocol"]`) | ✅ 6 of 6 |

More examples (full PULL and PUSH cycles, the TCK as consumer and as provider)
will be added as they are regenerated with v0.4. They need the connector's
management credentials, so they are produced in a lab, never on the public service.

## How to read one

- **The header** gives the verdict. «PASSED for what was run» means something
  was checked and nothing failed: it is not a certification, and skipped cases do
  not count as passed.
- **The table** lists every case. `skipped` says why it did not run, usually
  because it depends on another case.
- **The evidence** shows every request and what it answered. Of the data, only
  its SHA-256 is kept.
- **The configuration** comes last, with credentials shown as `«redacted»`.

## Producing one

```sh
kubectl --context kind-mvd apply -k overlays/kind
kubectl --context kind-mvd -n dataspace-tck port-forward svc/dataspace-tck 18090:8080

# With the ${TCK_*} of the plan already substituted: `serve` does not expand them.
curl -s -X POST localhost:18090/api/v1/runs -d @plan.json           # {"id": "…"}
curl -s "localhost:18090/api/v1/runs/<id>?format=md"                # md | junit | json
```

`dstck run -plan plan.json -format md` produces the same from the command line.
The service keeps the report in memory only and deletes it after 15 minutes.
