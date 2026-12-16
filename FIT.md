# Fitting a real boundary tree onto Earth-2

`earth2 fit` makes a fictional country with exactly the shape of a real
administrative tree, such as a DIGIT HCM boundary hierarchy. A transform
(kept in its own repository) can then rewrite real records into Earth-2:
every real boundary gets a fictional twin with the same parent, level and
relative size, and every household, facility and person can be given a
fictional location, name, phone number or ID that is the same on every run.

Earth-2 only ever sees anonymous keys. Real names, codes and the key → real
boundary map stay in the transform repository.

## 1. Export the tree (transform repo)

One JSON object per line:

```json
{"key":"<opaque>","parent":"<opaque or empty for the root>","level":"State","weight":1}
```

- `key`: an opaque token per boundary, e.g. `HMAC-SHA256(secret, boundary_code)`.
  Never the real code or name.
- `parent`: the parent's key; exactly one row has an empty parent.
- `level`: the boundary type (`Country`, `State`, `LGA`, `Ward`, `Settlement`, …).
  Every level must sit at one depth.
- `weight` (optional, leaves): relative land area. Default 1. Passing
  something like `sqrt(households)` makes busy places bigger.
- `population` (optional): carried through and summed up the tree.

## 2. Fit

```
go run ./cmd/earth2 fit -tree tree.jsonl -out fits/ng -name ng \
  -area-km2 923768 -tenant ng -hierarchy ADMIN -locale en_NG -preview ng.png
```

| flag | meaning |
|---|---|
| `-area-km2` | land area of the fitted country (Nigeria: 923,768). 0 = a whole Earth-2 country |
| `-country` | Earth-2 country to carve from; default: the smallest that holds the area |
| `-pixel-km` | pixel size; default about 24 pixels per leaf |
| `-name` | short name, used in ids (`e2:ng3:…`) and codes (`E2_NG3_…`) |
| `-tenant`, `-hierarchy`, `-locale` | written into the DIGIT files |

The same tree and flags always give the same fit; the order of the input rows
does not matter. A Nigeria-sized tree (37 states, 800 LGAs, 9k wards, 90k
settlements) fits in about 20 s and 1 GB of memory.

`earth2 fit-sample -out tree.jsonl` writes an anonymous Nigeria-shaped tree
for testing.

### How it works

A region of land of the requested size is grown from the capital of an
Earth-2 country. It is cut into pixels (0.65 km for Nigeria), and the pixels
are split down the tree by recursive bisection along each piece's long axis.
Cut lines are bent with noise so borders look drawn rather than ruled. Every
node gets exactly its share of land: at least one pixel per leaf, the rest in
proportion to `weight`. Stray fragments are then merged into their
neighbours. Names come from the language spoken nearest each boundary in
Earth-2, with consonant clusters broken up so they can be read.

## 3. Output

| file | contents |
|---|---|
| `fit.json` | levels, counts, area, pixel size, projection, languages |
| `nodes.jsonl` | per boundary: `key`, `id`, `code`, `name`, `level`, `parent`, `parent_id`, `language`, `centre` (a point inside), `area_km2`, `start`, `end`; parents before children |
| `pixels.bin` | float32 little-endian `lon, lat` pixel centres. A node's pixels are entries `[start, end)` |
| `geometry/<level>.geojson` | polygons for each level |
| `digit/hierarchy.json` | body for `boundary-service/boundary-hierarchy-definition/_create` |
| `digit/boundaries.jsonl` | items for `boundary-service/boundary/_create` (Point geometry, `additionalDetails.name`) |
| `digit/relationships.jsonl` | items for `boundary-service/boundary-relationships/_create`, parents first |
| `digit/localization.jsonl` | boundary names for module `hcm-boundary-<hierarchy>` |
| `names/<language>.jsonl` | given names and surnames with frequencies |
| `testvectors.json` | expected outputs of the pick functions below |

## 4. Picks (run them in the transform)

Everything is keyed by a **token**: an opaque, stable string per real record
and purpose, e.g. `HMAC-SHA256(secret, "household:" + clientReferenceId)`.
Same token, same result, in any language. `scripts/fitpick.py` is a Python
port that checks itself against `testvectors.json`.

```
H(purpose, token) = first 8 bytes, big-endian, of SHA-256(purpose ‖ 0x00 ‖ token)

pick_weighted(weights, h): r = h mod sum(weights); walk the list subtracting
  weights until r < weight.

point in node n:
  p      = n.start + H("point", token) mod (n.end - n.start)
  lon,lat = pixels[p]
  j      = H("point-jitter", token)
  fx     = (j >> 32) / 2^32 - 0.5 ;  fy = (j & 0xffffffff) / 2^32 - 0.5
  dlat   = pixel_km / 111.195
  lat   += fy * dlat ;  lon += fx * dlat / cos(lat)
  round both to 6 decimals (half away from zero)

person name (language of the node):
  given   = given[pick_weighted(freqs, H("given", token))]
  surname = surnames[pick_weighted(freqs, H("surname", token))]

digits(purpose, token, n): concatenate "%019d" of H(purpose + "#" + i, token)
  mod 10^19 for i = 0, 1, …; take the first n.

pattern: replace each X with the next digit of digits("phone", token, count of X),
  e.g. "+234 9XX XXX XXXX".
```

## 5. Mapping HCM data (suggested)

| HCM field | Earth-2 value |
|---|---|
| boundary code, name | `nodes.jsonl` `code`, `name` (join on key) |
| household / individual address lat, lon | point in the address's locality, token from the household id |
| facility lat, lon | point in the facility's boundary, token from the facility id |
| individual given name, family name | person name in the locality's language, token from the individual id |
| mobile number | `pattern` with a fixed prefix; the token can be the stored cipher text, so nothing needs decrypting (DIGIT encryption is deterministic) |
| identifiers (national ID and similar) | `pattern` or `digits`, token from the identifier value or cipher |
| dates, quantities, statuses | unchanged or shifted by the transform; Earth-2 has no opinion |

Fake phone numbers and IDs follow real formats, so a generated number can
belong to a real person. Do not send messages to them.

## API

When a fit pack sits in `EARTH2_FIT_DIR/<name>/`, the API serves it:
`GET /v1/fits`, `/v1/fits/{name}`, `/v1/fits/{name}/nodes?level=&parent=&key=&id=&limit=&offset=`,
`/v1/fits/{name}/geometry/{level}`, `/v1/fits/{name}/digit/{file}`,
`/v1/fits/{name}/names/{file}`, `/v1/fits/{name}/pixels.bin`, and
`/v1/fits/{name}/pick` (GET one token, or POST up to 10,000) for spot checks.
For millions of records, run the picks locally from the files.
