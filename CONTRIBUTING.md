# Contributing

Thanks for helping. Before opening a pull request, read [`AGENTS.md`](AGENTS.md):
those are the repository rules. The three that weigh most:

- No external dependencies.
- A published case never changes meaning.
- Every failure says what it expected and what it saw.

```sh
gofmt -l .
go vet ./...
go test ./...
scripts/check-manifests.sh
```

A new or changed case is also run against a real connector (a KinD data space
works), and the PR says against what and with which result.

## Language

Everything users see —CLI, API, web, reports, plans, docs— is in English. The Go
package names, identifiers and code comments are in Spanish, because that is how
the project started. New code may use English comments; please do not rename
existing identifiers in unrelated PRs.

## Sign-off

Every commit carries `Signed-off-by` (`git commit -s`). With it you certify the
[Developer Certificate of Origin](https://developercertificate.org/): that you have
the right to contribute that code under the project's license, Apache-2.0. If you
write it during working hours or with your employer's material, check first that
you are allowed to.

Add yourself to [`AUTHORS`](AUTHORS) in your first PR.
