# barnacle

Sorts finished downloads into a media library. barnacle looks at everything in a loot directory, tells movies,
shows, subtitles and samples apart (by file name, optionally OMDb/TVDB lookups and ffprobe runtime), and moves
them into the movie and show libraries. Every run can be reviewed as a plan first and is recorded in an audit log.

## Usage

```sh
barnacle -c config.yaml plan -p plan.json   # show what would happen, optionally save the plan
barnacle -c config.yaml apply -p plan.json  # apply a saved plan, asks for confirmation unless -a
barnacle -c config.yaml run                 # plan and apply in one step
barnacle -c config.yaml audit               # browse the audit log
```

See [config.example.yaml](config.example.yaml) for all options. `ffprobe` is optional; without it, barnacle falls
back to heuristics to tell movies from short videos.

## Installation

Download a binary for your platform from the [releases](https://github.com/soerenschneider/barnacle/releases), or
build it yourself with `make build`.

### Verifying a release

Every release ships `checksum.sha256`, signed keyless with [cosign](https://github.com/sigstore/cosign) by the
release workflow:

```sh
cosign verify-blob checksum.sha256 \
  --bundle checksum.sha256.sigstore.json \
  --certificate-identity "https://github.com/soerenschneider/barnacle/.github/workflows/release-please.yml@refs/heads/main" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com"
sha256sum -c checksum.sha256 --ignore-missing
```

The builds are reproducible: checking out the release tag and running `make release` yields the same checksums.

## Development

```sh
make tests   # race-enabled tests with coverage
make lint    # golangci-lint, same config as CI
make check   # formatting, vet and tests
make pre-commit-init
```

Releases are cut by [release-please](https://github.com/googleapis/release-please) from
[conventional commits](https://www.conventionalcommits.org/).
