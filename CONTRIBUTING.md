# Contributing to Earth-2

Thank you for helping. Please read the [manifesto](MANIFESTO.md) first: it explains what this project will and won't accept, and why.

## Set up

You need Go (the version in `go.mod`) and, for the globe, Node with TypeScript.

```
git clone https://github.com/ChakshuGautam/earth2
cd earth2
go build ./...
go test ./core/
```

Build a world and check it:

```
go run ./cmd/earth2 build --settings worlds/published.json --out world
go run ./cmd/earth2 check --pack world
```

Run the API locally:

```
go run ./api   # serves the world in ./world on :8080
               # env: EARTH2_PACK_DIR, EARTH2_FIT_DIR (default ./fits), PORT
```

Work on the globe:

```
npx tsc -p web                                          # main.ts -> main.js
GOOS=js GOARCH=wasm go build -o web/earth2.wasm ./wasm  # only if core/ changed
```

The public site is served from `docs/`. Copy changed files from `web/` into `docs/` as part of your change: `docs/index.html` has its own paths, so edit that one by hand.

## Where things live

| Folder | What it is |
|---|---|
| `core/` | The generator: grid, planet, languages, names, roads, fit. Most changes go here. |
| `cmd/earth2/` | The command-line tool: `build`, `check`, `publish`, `fit`, `fit-sample`. |
| `api/` | The API server and `openapi.yaml`, which is the source of truth for the API. |
| `schema/` | JSON Schemas for the world pack. |
| `wasm/`, `web/` | The in-browser Lab and the MapLibre globe. |
| `docs/` | The GitHub Pages site. Pushed to `main` means live. |
| `FIT.md` | The spec for fitting real boundary trees. |

## Before you open a pull request

1. **Tests pass:** `go test ./...` and `go vet ./...`.
2. **The world still passes its checks:** `earth2 check` on a world built from `worlds/published.json`.
3. **It is still deterministic.** Build twice and compare, and run the tests that feed input in reverse order. If you add randomness, draw it from the seeded RNG in `core/rng.go`, never from `math/rand` with a clock, and never depend on Go map order.
4. **It is formatted:** `gofmt -w` on the files you touched.
5. **Contracts are updated together.** If you change the API, update `api/openapi.yaml` and copy it to `docs/api/`. If you change a pack or fit format, update `schema/` or `FIT.md`, and regenerate `testvectors.json` only if the change is meant to alter outputs. Say so in the PR.
6. **You can show it.** For anything visible, attach a before and after screenshot from the same seed. For a tuning change, give the numbers you compared.

## Pull requests

- Keep each PR to one idea. Two small PRs get merged faster than one large one.
- Write the title as what the change does: "Rivers: carve valleys before erosion", not "updates".
- In the description, say why, what you measured, and anything a reviewer should look at closely.
- Breaking changes to a published format or API need a version bump and a line in the description that starts with **Breaking:**.

## Issues

- **Bugs:** give the seed and settings, the command you ran, what you expected and what you got.
- **Ideas:** describe what should change on the planet and how we would know it worked.
- **Never paste real personal data, real boundary exports, keys or passwords** into an issue, a PR, a test or a fixture. Make a synthetic example with `earth2 fit-sample` instead.

## Licence

By contributing you agree that your code is released under Apache-2.0 and any world data under CC BY 4.0, the same as the rest of the project.
