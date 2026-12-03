# VKS signer OpenAPI

[Apache-2.0 license](LICENSE) · [Security reporting](SECURITY.md)

HTTP contract sources and generated Go bindings for the VKS signer.
The Go module is `github.com/vilna-io/vks-openapi/signer`.

## Development

Install [mise](https://mise.jdx.dev/), then run from this directory:

```sh
mise install
mise run generate
mise run check
```

`generate` updates bundles and Go bindings. `verify` regenerates in a temporary
directory and compares outputs without modifying the checkout. `lint` checks
OpenAPI and Go sources. `test` runs real compatibility failure probes;
`mise run -C signer test` runs the signer behavioral suite.

## Contract ownership

Edit [`signer/contract/`](signer/contract/), not generated files. The internal
bundle generates the Go server/client package; the public bundle is the input
for browser-client generation. Neither path depends on another API repository.
See the [signer reference](signer/README.md).

## Compatibility

The signer module retains Go 1.26.6 as its consumer minimum; owner checks use
the pinned Go 1.27.4 toolchain. Compatibility exception: ogen's generator and
runtime remain together on 1.26.0. The evaluated latest candidate, 1.27.0,
changes generated HTTP error handling, so this refresh retains the baseline
transport and binding API rather than adding compatibility shims. Redocly
2.87.0 remains selected for bundling and linting.

A future transport migration must qualify request/response and error behavior
with every consumer before advancing ogen. After changing generator dependencies,
run root `mise run generate`, then `mise run check` to qualify the regenerated
bindings before publication.

`BASELINE_REF` selects a locally available full commit SHA for compatibility checks.
A missing requested base or a Git/diff failure is fatal. The optional base argument
to `mise run -C signer version:gate -- <base>` takes precedence. Without either
input, the gate uses the latest `signer/v*` release tag, or the initial commit before
the first release. Fetch full history and tags when using a shallow clone.
Contract versions live in `signer/contract/VERSION`; released Go modules use
`signer/v*` tags. No release is performed by development checks.

## Release qualification

Qualification requires a clean checkout, including untracked files, and rejects
source changes during checks. It reports the commit captured before checks.

The release unit is `signer`. Install root and signer tools with `mise install`
and `mise install -C signer`, then run:

```sh
VERSION=v0.1.0 mise run release:qualify
```

Qualification runs the existing isolated generation verification, tests, lint,
compatibility probes and contract-version gate without creating a tag. It
rejects an existing candidate tag. To override the default compatibility baseline,
fetch the full commit SHA first and set `BASELINE_REF`; an unavailable requested
baseline remains fatal. Do not change `signer/contract/VERSION` merely to match a
Go module version.

The manual **Release** workflow qualifies the dispatch commit (`github.sha`).
Publication defaults to false. Only successful qualification on the default
branch can enable the separate write-permission job, which creates
`signer/<version>` at that same commit without overwriting an existing tag.
Module source is the release artifact: publication does not regenerate, commit
or rebuild it. The manual **Check** workflow also accepts an optional baseline
SHA; pull-request path selection is unchanged.
