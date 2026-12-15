# Adding a tool to endoTools

endy knows a tool only through `manifest/manifest.json`, which is generated. Adding a tool means
adding one small file and re-running the generator. No Go code changes.

## Before you start

The tool must have a **GitHub release** under `007Style/<name>` with the assets the install
preset expects (the `go` preset: `<name>-<version>-<os>-<arch>.tar.gz` or `.zip`, plus
`SHA256SUMS.txt`). The `_factory` `ship.sh` script produces exactly this.

## Steps

```bash
cd endoTools

# 1. Scaffold the entry. It uses ../_factory/specs/<name>.json when that exists.
go run ./manifest/gen -new lsfoo -title "What lsfoo does" -category Utilities

# 2. Edit manifest/catalog.d/lsfoo.json. Set what the spec does not give you:
#    summary, usage, platforms, traits, examples. See the fields below.

# 3. No _factory spec? Save the tool's -h output and point the entry at it:
lsfoo -h > manifest/help/lsfoo.txt        # then add "help": ["lsfoo"] to the entry

# 4. Regenerate and check.
go run ./manifest/gen
go run ./cmd/endy lint
go test ./...
go build -o tmp/endy ./cmd/endy && ./tmp/endy info lsfoo

# 5. Commit manifest/catalog.d/lsfoo.json and manifest/manifest.json, then cut a new endy release.
```

`endy lint` refuses a tool that is missing a summary, usage, repo or checksum, that names a flag
it does not have, or whose repo is outside `007Style/`. A refused tool stops the generator, so a
half-finished entry cannot ship.

## The entry

| Field | Meaning |
|---|---|
| `name`, `title`, `category`, `lang`, `version` | Required. `name` must match the file name. `category` must be one of the categories in `catalog.json`. |
| `preset` | `go` (archive with checksums), `shell` (one script), `dmg` (macOS app). Anything else goes in `install`. |
| `spec` | `true` to read flags, examples and platforms from `_factory/specs/<name>.json`. |
| `help` | Names of files in `manifest/help/` whose `-h` text is parsed for flags. |
| `traits` | `readonly`, `needs_sudo`, `destructive`, `exit_nonzero_means_finding`. |
| `health` | Arguments for a dashboard health check. Allowed only with `traits.readonly`. |
| `modes` | Use when one tool does several jobs (see `qcrypt`, `brewwhy`). |
| `repo` | Defaults to `007Style/<name>`. |

A flag that is detected wrongly (a secret, a path) is fixed in `manifest/overrides/<name>.json`
rather than by editing the generated file.

## A new category

Add its name to `categories` in `manifest/catalog.json`. Order there is the order in the menu.

## A tool from a different owner

`repo` must be under `007Style/`. To allow another owner, add `allow_repo_owners = ["owner"]` to
`~/.endotools/config.toml`. `endy doctor` warns while it is set.

## Updating an existing tool

Bump `version` in its entry (in `catalog.json` or `catalog.d/<name>.json`), regenerate, release a
new endy. Users see the update banner and run `endy upgrade`.

*From the minds of IBM Bob & Daneyand*
