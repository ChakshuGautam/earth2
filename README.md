# Earth-2

An invented planet with its own countries, languages and names. Earth-2 is a place to learn how land shapes language: change the planet, and watch one ancestor language split into families. It is also a public API and a private PII-replacement engine.

## Layout

- `core/` — Go world generator: grid, planet, languages, world, pack, checks.
- `cmd/earth2/` — CLI: `build`, `check`, `publish`.
- `api/` — OpenAPI spec and Go API server.
- `schema/` — JSON Schemas for the world pack.
- `wasm/` — Go compiled to WASM for the in-browser Lab.
- `web/` — TypeScript/MapLibre globe (Atlas + Lab).
- `worlds/` — settings files.
- `deploy/` — Docker, systemd, Caddy, deploy notes.

## Build

```
go build ./...
go test ./core/
go run ./cmd/earth2 build --settings worlds/published.json --out world
go run ./cmd/earth2 check --pack world
```

## License

Code: Apache-2.0. World data: CC BY 4.0.
