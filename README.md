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
barnacle -c config.yaml serve               # web UI to review the audit log and correct mistakes
```

### Correcting mistakes

`barnacle serve` starts a web UI on <http://127.0.0.1:8080> (change it with `--listen`). It shows every run from the
audit log and lets you fix what barnacle got wrong:

- **Fix** a moved or trashed file by saying what it is, e.g. "the show Severance, season 2". The destination is computed
  with the same naming rules as a run, reusing an existing library folder if one matches. Subtitles that were renamed
  to match the file move along.
- **Return to loot** puts a file back where it came from, so the next run sorts it again.

Every correction is recorded in a new audit file. Corrections never overwrite files, and they wait while a run holds
the lock. `--read-only` (or `dry_run: true`) only allows browsing. The UI has no authentication: it only answers
requests for localhost by default, put it behind an authenticating reverse proxy before listening on other addresses.

Behind a reverse proxy, serve it under a sub path with `--base-path` and pass its public host name with
`--allowed-host` (add the port if it is not 80/443). It does not matter whether the proxy strips the prefix or rewrites
the `Host` header:

```sh
barnacle -c config.yaml serve --base-path /barnacle --allowed-host media.example.com
```

All flags can also be set in the `serve` section of the config file, see
[config.example.yaml](config.example.yaml); flags that are given take precedence. `GET /healthz` (below the base
path, if one is set) answers `200` with `{"status":"ok",...}`, or `503` if the audit log can not be read, e.g. for
container health checks.

```
# Caddy
handle /barnacle* {
    reverse_proxy 127.0.0.1:8080
}

# nginx
location /barnacle/ {
    proxy_pass http://127.0.0.1:8080;
}
```

### JSON API

`serve` also offers a JSON API that can do everything the web UI does, described by an OpenAPI 3.0 document at
`/api/openapi.yaml`. Like the UI, it has no authentication and lives below the base path, if one is set. The spec,
[internal/web/apiserver/openapi.yaml](internal/web/apiserver/openapi.yaml), is the source of truth: the server code is
generated from it with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) (strict server, `net/http` only),
so run `make generate` after changing it.

| Endpoint | What it does |
|---|---|
| `GET /api/v1/audits` | What barnacle did, newest first; filter with `since`, `year`, `month` and `q`, page with `limit`/`offset` |
| `GET /api/v1/audits/{id}` | A single audit |
| `GET /api/v1/audits/{id}/operations` | Its operations: where files are now and which corrections they offer |
| `GET …/operations/{kind}/{index}/reclassification` | A suggestion to prefill a reclassification, from the file name |
| `POST …/operations/{kind}/{index}/reclassification/preview` | Where a reclassification would move the file, without moving it |
| `POST …/operations/{kind}/{index}/reclassify` | Move the file as the given movie or show, e.g. a show sorted as a movie |
| `POST …/operations/{kind}/{index}/restore` | Return the file to the loot dir, so the next run sorts it again |
| `GET /api/v1/library` | The movies and shows in the library |
| `GET /api/v1/stats` | Totals across all audits |

Corrections follow the same rules as the web UI: destinations come from barnacle's naming rules, existing files are
never overwritten, related files such as subtitles move along, and every correction is recorded in a new audit. They
answer `403` if the server is read-only and `409` while barnacle runs or if the file changed since.

```sh
# what barnacle did in the last 100 runs and corrections, newest first
curl 'http://127.0.0.1:8080/api/v1/audits'
# ... in November 2026; use limit and offset to page
curl 'http://127.0.0.1:8080/api/v1/audits?year=2026&month=11'
# reclassify a show that was sorted as a movie
curl -X POST -H 'Content-Type: application/json' \
  -d '{"type":"show","title":"Severance","season":2,"filename":"Severance.S02E05.mkv"}' \
  'http://127.0.0.1:8080/api/v1/audits/20261128_201500/operations/moved/0/reclassify'
```

Every audit gets a sequence number `seq`, which, unlike its id and timestamp, is not affected by clock changes. A
replica can use it to sync the library only when barnacle changed something:

```sh
api=http://127.0.0.1:8080/api/v1/audits
state=/var/lib/replica/barnacle-seq
if [ -f "$state" ]; then
  # the newest audit written since the last sync, if any
  seq=$(curl -fsS "$api?since=$(cat "$state")&limit=1" | jq -r '.items[0].seq // empty')
else
  # first sync; audits of older versions have no seq
  seq=$(curl -fsS "$api?limit=1" | jq -r '.items[0].seq // 0')
fi
if [ -n "$seq" ]; then
  rsync -a --delete media:/media/ /media/ && echo "$seq" > "$state"
fi
```

A Go client and the models it shares with the server are generated from the same spec in [pkg/api](pkg/api):

```go
c, err := api.NewClientWithResponses("https://media.example.com/barnacle")
if err != nil {
    return err
}
year, month := int32(2026), int32(11)
resp, err := c.ListAuditsWithResponse(ctx, &api.ListAuditsParams{Year: &year, Month: &month})
if err != nil {
    return err
}
if resp.JSON200 == nil {
    return fmt.Errorf("listing audits: %s", resp.Status())
}
for _, a := range resp.JSON200.Items {
    fmt.Println(a.Id, len(a.FilesMoved), "moved")
}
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
