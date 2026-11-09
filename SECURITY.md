# Security

This service calls URLs written by strangers, so a flaw here matters more than in
a local tool. Of special interest is anything that bypasses the guard in
`internal/red`, retains data, or reads another run's data.

**Do not open a public issue.** Use
[Report a vulnerability](https://github.com/teo-devops/dataspace-tck/security/advisories/new)
in the Security tab. It is answered as soon as possible: it is maintained by one
person, with no SLA.

Only the latest released version is fixed.
