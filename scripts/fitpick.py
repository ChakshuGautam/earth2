"""Reference Python port of the Earth-2 fit pick functions (see FIT.md).

Usage: python3 fitpick.py <fit-dir>   # checks testvectors.json
"""
import hashlib, json, math, struct, sys


def token_hash(purpose: str, token: str) -> int:
    d = hashlib.sha256((purpose + "\x00" + token).encode("utf-8")).digest()
    return int.from_bytes(d[:8], "big")


def pick_weighted(weights, h: int) -> int:
    total = sum(weights)
    if total == 0:
        return 0
    r = h % total
    for i, w in enumerate(weights):
        if r < w:
            return i
        r -= w
    return len(weights) - 1


def load_pixels(path):
    data = open(path, "rb").read()
    return struct.unpack("<%df" % (len(data) // 4), data)


def f32(x):
    return struct.unpack("<f", struct.pack("<f", x))[0]


def go_round(v, places=6):
    # Go's math.Round: half away from zero
    m = 10 ** places
    x = v * m
    return math.copysign(math.floor(abs(x) + 0.5), x) / m


def pick_point(pixels, start: int, end: int, pixel_km: float, token: str):
    h = token_hash("point", token)
    p = start + h % (end - start)
    lon, lat = pixels[2 * p], pixels[2 * p + 1]
    j = token_hash("point-jitter", token)
    fx = (j >> 32) / 4294967296.0 - 0.5
    fy = (j & 0xFFFFFFFF) / 4294967296.0 - 0.5
    dlat = pixel_km / 111.195
    lat += fy * dlat
    lon += fx * dlat / math.cos(lat * math.pi / 180)
    return go_round(lon), go_round(lat)


def pick_person_name(given, surnames, token: str):
    g = given[pick_weighted([f for _, f in given], token_hash("given", token))][0]
    s = surnames[pick_weighted([f for _, f in surnames], token_hash("surname", token))][0]
    return g, s


def pick_digits(purpose: str, token: str, n: int) -> str:
    out, blk = "", 0
    while len(out) < n:
        h = token_hash("%s#%d" % (purpose, blk), token)
        out += "%019d" % (h % 10000000000000000000)
        blk += 1
    return out[:n]


def fill_pattern(purpose: str, token: str, pattern: str) -> str:
    d = iter(pick_digits(purpose, token, pattern.count("X")))
    return "".join(next(d) if c == "X" else c for c in pattern)


def load_names(path):
    given, surnames = [], []
    for line in open(path, encoding="utf-8"):
        r = json.loads(line)
        (given if r["type"] == "given" else surnames).append((r["name"], r["freq"]))
    return given, surnames


if __name__ == "__main__":
    d = sys.argv[1]
    meta = json.load(open(d + "/fit.json"))
    pixels = load_pixels(d + "/pixels.bin")
    nodes = {}
    for line in open(d + "/nodes.jsonl", encoding="utf-8"):
        n = json.loads(line)
        nodes[n["key"]] = n
    bad = 0
    for v in json.load(open(d + "/testvectors.json", encoding="utf-8")):
        t = v["token"]
        n = nodes[v["point_node_key"]]
        given, surnames = load_names(d + "/names/" + v["name_language"].replace(":", "_") + ".jsonl")
        got = {
            "token_hash_point": "%016x" % token_hash("point", t),
            "point": list(pick_point(pixels, n["start"], n["end"], meta["pixel_km"], t)),
            "given": pick_person_name(given, surnames, t)[0],
            "surname": pick_person_name(given, surnames, t)[1],
            "digits_10": pick_digits("phone", t, 10),
            "pattern_filled": fill_pattern("phone", t, v["pattern"]),
        }
        for k, g in got.items():
            if g != v[k]:
                bad += 1
                print("MISMATCH", repr(t), k, "python", g, "go", v[k])
    print("all test vectors match" if bad == 0 else "%d mismatches" % bad)
    sys.exit(1 if bad else 0)
