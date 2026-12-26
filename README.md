# midgard-react

The Midgard realm's React flavor: implementer prompt, devcontainer stack layer, templates and checks for
web frontends.

Part of [Yggdrasil](https://github.com/ouroboric-dev/yggdrasil), the agentic factory by
[Ouroboric](https://github.com/ouroboric-dev/ouroboric). Work on it from the Yggdrasil umbrella,
which holds every component as a submodule and builds them together through `go.work`.

## Build and test

```bash
go test ./...
go vet ./...
```

The required check `test` runs `gofmt`, `go vet`, `go test -race` as a non-root user, and `govulncheck`.

## What it holds

The realm of a React web leaf: the implementer prompt, a stack image with the check ladder's tools, the
ladder's scripts and the web app template. A project pins it for its web leaf. The graph and the stage
prompts are Voluspa's `software` graph. See [the architecture](docs/architecture.md).

A web leaf that consumes no leaf is standalone: another template (`templates/web-standalone/`), no store, a page of
HTML for each address, and a ladder that also reads each page with scripts off. See
[the standalone shape](docs/architecture.md#the-standalone-shape).

**Update `ygg` before you pin 0.4.0.** From 0.4.0 the acceptance check is told which website it checks. An older `ygg`
runs it once, on `repos/web`, and says nothing about a second website of the project, which then goes unchecked.

The template carries a `Containerfile` and a `.dockerignore`: two stages on the dev container's Node image, the
first running `release.sh`, the second serving the bundle with `run.sh` as user `node` on port 3000. `pack.yaml`
lists the leaf's runtime settings (`PORT`, `HOST`, `API_URL`, `S3_ENDPOINT`, `S3_BUCKET`), all read by `serve.mjs`,
and the `make lint` and `make test` commands, which equal the steps of the template's `ci.yml`.

## Docs

- Architecture: [docs/architecture.md](docs/architecture.md)
- Engineering spec: <https://github.com/ouroboric-dev/yggdrasil/blob/main/docs/2-engineering/specs/2026-10-11-yggdrasil-v0-spec.md>

## Contributing

Run `uvx pre-commit install` once after cloning, so `gitleaks` checks each commit for secrets.

## Licence

Code is AGPL-3.0-only. `docs/`, this README and `AGENTS.md` are CC-BY-4.0. See `REUSE.toml`.
