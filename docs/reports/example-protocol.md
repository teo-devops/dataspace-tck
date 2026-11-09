# dataspace-tck — kind-mvd · DSP probe of the provider

**PASSED for what was run** · 6 passed · 0 failed · 0 skipped · 0 TCK errors · 48ms · TCK v0.4.0-dev

| Case | Level | Result | Title | Detail |
|---|---|---|---|---|
| `PRO:01-01` | protocol | ✅ pass | Publishes its DSP versions at /.well-known/dspace-version |  |
| `PRO:01-02` | protocol | ✅ pass | Announces version 2025-1 at the configured path |  |
| `PRO:02-01` | protocol | ✅ pass | Does not hand out the catalog to a request without identity |  |
| `PRO:02-02` | protocol | ✅ pass | Rejects a token it cannot verify |  |
| `PRO:03-01` | protocol | ✅ pass | Does not reveal whether someone else's negotiation exists |  |
| `PRO:03-02` | protocol | ✅ pass | Protocol errors are DSP messages, not HTML pages |  |

## Evidence

<details><summary><code>PRO:01-01</code> Publishes its DSP versions at /.well-known/dspace-version</summary>

Reference: DSP 2025-1 §Exposure of Dataspace Protocol Versions

- `GET http://provider-controlplane:8082/api/dsp/.well-known/dspace-version` -> 200 {"protocolVersions":[{"version":"2025-1","path":"/2025-1","binding":"HTTPS"}]} \| sent: 

</details>

<details><summary><code>PRO:01-02</code> Announces version 2025-1 at the configured path</summary>

Reference: DSP 2025-1 §Exposure of Dataspace Protocol Versions

- `GET http://provider-controlplane:8082/api/dsp/.well-known/dspace-version` -> 200 {"protocolVersions":[{"version":"2025-1","path":"/2025-1","binding":"HTTPS"}]} \| sent: 

</details>

<details><summary><code>PRO:02-01</code> Does not hand out the catalog to a request without identity</summary>

Reference: DSP 2025-1 §Catalog Protocol; DCP (the consumer identifies itself with a token)

- `POST http://provider-controlplane:8082/api/dsp/2025-1/catalog/request` -> 401 {"@type":"CatalogError","code":"401","reason":["Unauthorized."],"@context":["https://w3id.org/dspace/2025/1/context.jsonld","https://w3id.org/edc/dspace/v0.0.1"]} \| sent: {"@context":["https://w3id.org/dspace/2025/1/context.jsonld"],"@type":"CatalogRequestMessage"}

</details>

<details><summary><code>PRO:02-02</code> Rejects a token it cannot verify</summary>

Reference: DCP §Verifiable Presentation Protocol (consumer self-issued token)

- `POST http://provider-controlplane:8082/api/dsp/2025-1/catalog/request` -> 401 {"@type":"CatalogError","code":"401","reason":["Unauthorized"],"@context":["https://w3id.org/dspace/2025/1/context.jsonld","https://w3id.org/edc/dspace/v0.0.1"]} \| sent: {"@context":["https://w3id.org/dspace/2025/1/context.jsonld"],"@type":"CatalogRequestMessage"}

</details>

<details><summary><code>PRO:03-01</code> Does not reveal whether someone else's negotiation exists</summary>

Reference: DSP 2025-1 §Contract Negotiation Protocol (GET /negotiations/:providerPid)

- `GET http://provider-controlplane:8082/api/dsp/2025-1/negotiations/urn:uuid:tck-e9d9acd795929768` -> 401 {"@type":"ContractNegotiationError","code":"401","reason":["Unauthorized."],"@context":["https://w3id.org/dspace/2025/1/context.jsonld","https://w3id.org/edc/dspace/v0.0.1"]} \| sent: 

</details>

## Configuration (redacted)

```
identity.did_http = true
network.search_domain = dataspace-mvd
provider.dsp = http://provider-controlplane:8082/api/dsp/2025-1
provider.id = did:web:provider-identityhub%3A7083:provider
tck.public = http://dataspace-tck.dataspace-tck.svc:8080
```
