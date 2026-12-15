// Procedural ground for Earth-2: colour, elevation and vector tiles.
//
// The world simulation runs on a coarse geodesic grid (~200 km cells in the
// lab world). This worker produces Web Mercator tiles at any zoom by
//   1. interpolating the per-cell fields (height, sea-level temperature,
//      precipitation, land fraction, mountain belt) with Gaussian weights, and
//   2. adding seeded fractal noise whose octave count grows with zoom, with
//      ridged noise along plate-collision belts so ranges read as mountains.
// From one cached height field per tile it renders
//   - colour tiles: a continuous temperature x precipitation palette
//     (Whittaker), lapse-rate snow lines, rock on steep high ground, sea ice,
//     ocean depth and hillshading;
//   - elevation tiles (terrarium encoding) for MapLibre 3D terrain;
//   - vector tiles (MVT) with trees, buildings and streets.
// All randomness is addressed: hash(seed, kind, entity, index), so a tile is
// the same whichever order tiles load in, and nothing shifts when another
// system draws more random numbers.
(() => {
    const ctx = self;
    // ---------- hashing / addressed randomness ----------
    let seedHash = 0;
    function hash32(...parts) {
        let h = seedHash ^ 0x9e3779b9;
        for (const p of parts) {
            h = Math.imul(h ^ (p | 0), 0x85ebca6b);
            h ^= h >>> 13;
            h = Math.imul(h, 0xc2b2ae35);
            h ^= h >>> 16;
        }
        return h >>> 0;
    }
    const rand = (...parts) => hash32(...parts) / 4294967296;
    const KIND_TREE = 1, KIND_TOWN = 2, KIND_LOT = 3, KIND_BLOCK = 4;
    // ---------- noise (improved Perlin, 3D, seeded) ----------
    const perm = new Uint8Array(512);
    function seedNoise(seed) {
        let h = 2166136261 >>> 0;
        for (let i = 0; i < seed.length; i++) {
            h ^= seed.charCodeAt(i);
            h = Math.imul(h, 16777619) >>> 0;
        }
        seedHash = h;
        const p = new Uint8Array(256);
        for (let i = 0; i < 256; i++)
            p[i] = i;
        for (let i = 255; i > 0; i--) {
            h = (Math.imul(h, 1664525) + 1013904223) >>> 0;
            const j = h % (i + 1);
            const t = p[i];
            p[i] = p[j];
            p[j] = t;
        }
        for (let i = 0; i < 512; i++)
            perm[i] = p[i & 255];
    }
    const fade = (t) => t * t * t * (t * (t * 6 - 15) + 10);
    function grad(hash, x, y, z) {
        const h = hash & 15;
        const u = h < 8 ? x : y;
        const v = h < 4 ? y : (h === 12 || h === 14 ? x : z);
        return ((h & 1) ? -u : u) + ((h & 2) ? -v : v);
    }
    function perlin(x, y, z) {
        const xf = Math.floor(x), yf = Math.floor(y), zf = Math.floor(z);
        const X = xf & 255, Y = yf & 255, Z = zf & 255;
        x -= xf;
        y -= yf;
        z -= zf;
        const u = fade(x), v = fade(y), w = fade(z);
        const A = perm[X] + Y, AA = perm[A] + Z, AB = perm[A + 1] + Z;
        const B = perm[X + 1] + Y, BA = perm[B] + Z, BB = perm[B + 1] + Z;
        const l = (a, b, t) => a + t * (b - a);
        return l(l(l(grad(perm[AA], x, y, z), grad(perm[BA], x - 1, y, z), u), l(grad(perm[AB], x, y - 1, z), grad(perm[BB], x - 1, y - 1, z), u), v), l(l(grad(perm[AA + 1], x, y, z - 1), grad(perm[BA + 1], x - 1, y, z - 1), u), l(grad(perm[AB + 1], x, y - 1, z - 1), grad(perm[BB + 1], x - 1, y - 1, z - 1), u), v), w);
    }
    // Returns [fbm, ridged] in roughly [-1, 1] and [0, 1]. Fine octaves are
    // weaker than coarse ones (gain 0.4 after the third), as on real terrain.
    const RIDGE_GAIN = 0.72, RIDGE_OCT = 7, MTN_AMP = 1.8;
    function fractal(x, y, z, f0, oct, off) {
        let f = f0, a = 1, ar = 1, sum = 0, norm = 0, ridge = 0, rnorm = 0, prev = 1;
        for (let i = 0; i < oct; i++) {
            const n = perlin(x * f + off, y * f + off * 1.7, z * f - off);
            sum += a * n;
            norm += a;
            // ridged multifractal: each octave is weighted by the ridge above it,
            // so detail gathers on crests and valleys stay smoother
            let r = 1 - Math.abs(n * 1.4);
            r *= r;
            ridge += ar * r * prev;
            rnorm += ar;
            prev = Math.min(1, r * 1.6);
            // ridges keep more fine-scale energy than lowland noise: mountains
            // have ~1.5 km of relief over ~8 km, plains do not
            f *= 2.03;
            a *= i < 3 ? 0.5 : 0.4;
            ar *= i < RIDGE_OCT ? RIDGE_GAIN : 0.4; // octave i is ~186/2^i km
        }
        return [sum / norm, ridge / rnorm];
    }
    // ---------- terrain data ----------
    let N = 0;
    let px, py, pz;
    let H, T, R, LAND, MT;
    let neigh = [];
    let lapse = 6.5, cellRad = 0.035;
    const coarse = new Int32Array(36 * 72);
    let towns = [];
    function init(t, seed) {
        seedNoise(seed);
        N = t.lat.length;
        px = new Float64Array(N);
        py = new Float64Array(N);
        pz = new Float64Array(N);
        H = new Float32Array(t.height);
        T = new Float32Array(t.temp_sea);
        R = new Float32Array(t.rain);
        LAND = new Float32Array(N);
        MT = new Float32Array(t.mountain || new Array(N).fill(0));
        neigh = t.neigh.map((a) => Int32Array.from(a));
        for (let i = 0; i < N; i++) {
            const la = t.lat[i] * Math.PI / 180, lo = t.lon[i] * Math.PI / 180;
            px[i] = Math.cos(la) * Math.cos(lo);
            py[i] = Math.cos(la) * Math.sin(lo);
            pz[i] = Math.sin(la);
            LAND[i] = t.height[i] > 0 ? 1 : 0;
        }
        lapse = t.lapse_rate || 6.5;
        cellRad = (t.cell_km || 200) / 6371;
        for (let a = 0; a < 36; a++)
            for (let b = 0; b < 72; b++) {
                const la = ((a + 0.5) * 5 - 90) * Math.PI / 180, lo = ((b + 0.5) * 5 - 180) * Math.PI / 180;
                const x = Math.cos(la) * Math.cos(lo), y = Math.cos(la) * Math.sin(lo), z = Math.sin(la);
                let best = 0, bd = -2;
                for (let i = 0; i < N; i++) {
                    const d = x * px[i] + y * py[i] + z * pz[i];
                    if (d > bd) {
                        bd = d;
                        best = i;
                    }
                }
                coarse[a * 72 + b] = best;
            }
        towns = (t.towns || []).map((w, idx) => ({
            lon: w.lon, lat: w.lat, pop: w.pop, rank: w.rank, idx,
            // urban radius grows with the cube root of population (density rises
            // with size), 0.4 km for a hamlet up to ~9 km for the largest city
            radius: Math.max(400, Math.min(9000, 60 * Math.cbrt(w.pop || 1000))),
        }));
        cache.clear();
    }
    function nearest(x, y, z, guess) {
        let c = guess, cd = x * px[c] + y * py[c] + z * pz[c];
        for (;;) {
            let moved = false;
            const nb = neigh[c];
            for (let k = 0; k < nb.length; k++) {
                const j = nb[k], d = x * px[j] + y * py[j] + z * pz[j];
                if (d > cd) {
                    cd = d;
                    c = j;
                    moved = true;
                }
            }
            if (!moved)
                return c;
        }
    }
    // Smooth fields at a point: [height, tempSea, rain, landFraction, mountain].
    const base = new Float64Array(5);
    function sampleBase(x, y, z, c) {
        const s2 = (cellRad * 0.6) ** 2;
        let w = 0, h = 0, t = 0, r = 0, l = 0, m = 0;
        const add = (j) => {
            const dx = x - px[j], dy = y - py[j], dz = z - pz[j];
            const wj = Math.exp(-(dx * dx + dy * dy + dz * dz) / s2);
            w += wj;
            h += wj * H[j];
            t += wj * T[j];
            r += wj * R[j];
            l += wj * LAND[j];
            m += wj * MT[j];
        };
        add(c);
        const nb = neigh[c];
        for (let k = 0; k < nb.length; k++)
            add(nb[k]);
        base[0] = h / w;
        base[1] = t / w;
        base[2] = r / w;
        base[3] = l / w;
        base[4] = m / w;
    }
    const smooth = (e0, e1, x) => { const t = Math.min(1, Math.max(0, (x - e0) / (e1 - e0))); return t * t * (3 - 2 * t); };
    // ---------- the shared per-tile field ----------
    const W = 256, S = 4, G = W / S + 3, E = W + 2;
    const cache = new Map();
    function tileLat(z, ty, j) {
        return Math.atan(Math.sinh(Math.PI * (1 - 2 * (ty + (j + 0.5) / W) / 2 ** z)));
    }
    function tileLon(z, tx, i) {
        return ((tx + (i + 0.5) / W) / 2 ** z) * 2 * Math.PI - Math.PI;
    }
    function field(z, tx, ty) {
        const key = z + '/' + tx + '/' + ty;
        const hit = cache.get(key);
        if (hit) {
            cache.delete(key);
            cache.set(key, hit);
            return hit;
        }
        const n = 2 ** z;
        const pixRad = 2 * Math.PI / (W * n);
        const oct = Math.max(2, Math.min(15, Math.ceil(Math.log2(cellRad / pixRad)) + 2));
        const f0 = 1.2 / cellRad;
        const vec = (i, j) => {
            const lon = tileLon(z, tx, i), lat = tileLat(z, ty, j);
            return [Math.cos(lat) * Math.cos(lon), Math.cos(lat) * Math.sin(lon), Math.sin(lat), lat];
        };
        const bh = new Float64Array(G * G), bt = new Float64Array(G * G), br = new Float64Array(G * G), bl = new Float64Array(G * G), bm = new Float64Array(G * G);
        let guess = -1;
        for (let gj = 0; gj < G; gj++)
            for (let gi = 0; gi < G; gi++) {
                const [x, y, zz, lat] = vec((gi - 1) * S, (gj - 1) * S);
                if (guess < 0) {
                    const lonD = Math.atan2(y, x) * 180 / Math.PI, latD = lat * 180 / Math.PI;
                    const a = Math.min(35, Math.max(0, Math.floor((latD + 90) / 5))), b = Math.min(71, Math.max(0, Math.floor((lonD + 180) / 5)));
                    guess = coarse[a * 72 + b];
                }
                guess = nearest(x, y, zz, guess);
                sampleBase(x, y, zz, guess);
                const k = gj * G + gi;
                bh[k] = base[0];
                bt[k] = base[1];
                br[k] = base[2];
                bl[k] = base[3];
                bm[k] = base[4];
            }
        const lerpGrid = (g, i, j) => {
            const fi = i / S + 1, fj = j / S + 1;
            const i0 = Math.floor(fi), j0 = Math.floor(fj), u = fi - i0, v = fj - j0;
            const a = g[j0 * G + i0], b = g[j0 * G + i0 + 1], c = g[(j0 + 1) * G + i0], d = g[(j0 + 1) * G + i0 + 1];
            return (a * (1 - u) + b * u) * (1 - v) + (c * (1 - u) + d * u) * v;
        };
        const f = { hf: new Float32Array(E * E), land: new Uint8Array(E * E), tp: new Float32Array(E * E), rp: new Float32Array(E * E), patch: new Float32Array(E * E), z, x: tx, y: ty };
        const patchF = 1 / (900 / 6371000); // woodland patches ~1 km across
        for (let j = -1; j <= W; j++) {
            for (let i = -1; i <= W; i++) {
                const [x, y, zz] = vec(i, j);
                const hb = lerpGrid(bh, i, j), lf = lerpGrid(bl, i, j), mt = lerpGrid(bm, i, j);
                const [fb, rg] = fractal(x, y, zz, f0, oct, 0);
                const [cn] = fractal(x, y, zz, f0 * 1.7, oct, 37.1);
                const k = (j + 1) * E + (i + 1);
                const land = (lf - 0.5) + 0.32 * cn > 0;
                f.land[k] = land ? 1 : 0;
                if (land) {
                    // ridges where the ground is high or a plate collision is near
                    const m = Math.min(1, Math.max(smooth(0.5, 2.0, hb), 1.3 * mt));
                    const relief = (1 - m) * fb + m * (rg * 1.8 - 0.75); // ridges up, valleys cut below the base
                    const amp = 0.12 + 0.3 * Math.max(hb, 0) + MTN_AMP * mt;
                    f.hf[k] = Math.max(0.003, Math.max(hb, 0.02) + amp * relief);
                }
                else {
                    f.hf[k] = Math.min(-0.005, hb + 0.35 * fb);
                }
                f.tp[k] = lerpGrid(bt, i, j);
                f.rp[k] = Math.max(0, lerpGrid(br, i, j) * (1 + 0.35 * cn));
                f.patch[k] = z >= 11 ? perlin(x * patchF + 5.3, y * patchF, zz * patchF) + 0.5 * perlin(x * patchF * 3, y * patchF * 3 + 2.1, zz * patchF * 3) : 0;
            }
        }
        cache.set(key, f);
        if (cache.size > 48)
            cache.delete(cache.keys().next().value);
        return f;
    }
    // ---------- colour ----------
    const TA = [-20, -10, 0, 10, 18, 27];
    const RA = [0.0, 0.07, 0.16, 0.30, 0.55];
    const TABLE = [
        [[236, 240, 244], [236, 240, 244], [236, 240, 244], [236, 240, 244], [236, 240, 244]],
        [[168, 160, 140], [150, 148, 122], [128, 132, 104], [118, 126, 98], [110, 122, 96]],
        [[182, 170, 138], [150, 148, 108], [92, 110, 72], [62, 88, 58], [52, 80, 54]],
        [[196, 180, 140], [170, 162, 112], [128, 146, 84], [74, 108, 56], [56, 96, 48]],
        [[214, 190, 146], [190, 168, 116], [158, 154, 90], [104, 128, 62], [56, 100, 44]],
        [[222, 196, 150], [200, 172, 118], [164, 156, 86], [96, 128, 56], [36, 84, 36]], //  27 hot
    ];
    function axisPos(a, v) {
        if (v <= a[0])
            return [0, 0];
        for (let i = 0; i < a.length - 1; i++)
            if (v < a[i + 1])
                return [i, (v - a[i]) / (a[i + 1] - a[i])];
        return [a.length - 2, 1];
    }
    const col = [0, 0, 0];
    function landColour(tempC, rain) {
        const [ti, tf] = axisPos(TA, tempC), [ri, rf] = axisPos(RA, rain);
        for (let k = 0; k < 3; k++) {
            const a = TABLE[ti][ri][k] * (1 - rf) + TABLE[ti][ri + 1][k] * rf;
            const b = TABLE[ti + 1][ri][k] * (1 - rf) + TABLE[ti + 1][ri + 1][k] * rf;
            col[k] = a * (1 - tf) + b * tf;
        }
    }
    // Height gradient (km per km, east and south) at pixel (i, j).
    function gradient(f, i, j, gs) {
        const k = (j + 1) * E + (i + 1);
        return [(f.hf[k + 1] - f.hf[k - 1]) / (2 * gs), (f.hf[k + E] - f.hf[k - E]) / (2 * gs)];
    }
    const kmPerPx = (z, lat) => 40075 * Math.cos(lat) / (W * 2 ** z);
    // Tree cover 0..1: needs rain, warmth (treeline), not bare rock, in patches.
    function canopy(f, i, j, gs) {
        const k = (j + 1) * E + (i + 1);
        if (!f.land[k])
            return 0;
        const h = f.hf[k], tempHere = f.tp[k] - lapse * h;
        const [dx, dy] = gradient(f, i, j, gs);
        const slope = Math.sqrt(dx * dx + dy * dy);
        const wet = smooth(0.04, 0.22, f.rp[k]);
        const warm = smooth(-9, -2, tempHere);
        const rock = smooth(0.25, 0.7, slope) * smooth(0.6, 1.8, h);
        const patchy = smooth(-0.35, 0.25, f.patch[k] + (wet - 0.5) * 0.6);
        return wet * warm * (1 - rock) * patchy;
    }
    function renderColour(z, tx, ty) {
        const f = field(z, tx, ty);
        const out = new Uint8ClampedArray(W * W * 4);
        const ex = Math.max(1.5, Math.min(28, 2 ** ((9 - z) * 0.55)));
        const lx = -0.5, ly = 0.5, lz = 0.7071;
        for (let j = 0; j < W; j++) {
            const gs = kmPerPx(z, tileLat(z, ty, j));
            for (let i = 0; i < W; i++) {
                const k = (j + 1) * E + (i + 1);
                const o = (j * W + i) * 4;
                const h = f.hf[k];
                if (!f.land[k]) {
                    const d = smooth(0, 4.5, -h);
                    let r = 70 * (1 - d) + 14 * d, g = 150 * (1 - d) + 42 * d, b = 186 * (1 - d) + 92 * d;
                    const ice = smooth(-11, -18, f.tp[k]);
                    r = r * (1 - ice) + 228 * ice;
                    g = g * (1 - ice) + 234 * ice;
                    b = b * (1 - ice) + 240 * ice;
                    out[o] = r;
                    out[o + 1] = g;
                    out[o + 2] = b;
                    out[o + 3] = 255;
                    continue;
                }
                const tempHere = f.tp[k] - lapse * h;
                landColour(tempHere, f.rp[k]);
                // woodland darkens the ground (close up the trees are 3D objects)
                if (z >= 9) {
                    const c = canopy(f, i, j, gs);
                    col[0] *= 1 - 0.35 * c;
                    col[1] *= 1 - 0.22 * c;
                    col[2] *= 1 - 0.35 * c;
                }
                const [gx, gy] = gradient(f, i, j, gs);
                const slope = Math.sqrt(gx * gx + gy * gy);
                const rock = smooth(0.2, 0.6, slope) * smooth(0.8, 2.2, h);
                col[0] = col[0] * (1 - rock) + 128 * rock;
                col[1] = col[1] * (1 - rock) + 118 * rock;
                col[2] = col[2] * (1 - rock) + 108 * rock;
                const snow = smooth(-9, -16, tempHere) * (1 - 0.6 * smooth(0.7, 1.2, slope));
                col[0] = col[0] * (1 - snow) + 242 * snow;
                col[1] = col[1] * (1 - snow) + 245 * snow;
                col[2] = col[2] * (1 - snow) + 250 * snow;
                const nx = -gx * ex, ny = gy * ex, nl = Math.sqrt(nx * nx + ny * ny + 1);
                const shade = Math.max(0, (nx * lx + ny * ly + lz) / nl);
                const fct = 0.45 + 0.78 * shade;
                out[o] = col[0] * fct;
                out[o + 1] = col[1] * fct;
                out[o + 2] = col[2] * fct;
                out[o + 3] = 255;
            }
        }
        return out;
    }
    // Terrarium elevation: height = R*256 + G + B/256 - 32768 (metres).
    // The sea surface is flat at 0 m; the sea floor shows only in colour.
    function renderDem(z, tx, ty) {
        const f = field(z, tx, ty);
        const out = new Uint8ClampedArray(W * W * 4);
        for (let j = 0; j < W; j++)
            for (let i = 0; i < W; i++) {
                const k = (j + 1) * E + (i + 1);
                const m = (f.land[k] ? Math.max(1, f.hf[k] * 1000) : 0) + 32768;
                const o = (j * W + i) * 4;
                out[o] = Math.floor(m / 256);
                out[o + 1] = Math.floor(m) % 256;
                out[o + 2] = Math.floor((m % 1) * 256);
                out[o + 3] = 255;
            }
        return out;
    }
    // ---------- MVT encoder (Mapbox Vector Tile spec v2) ----------
    class Pbf {
        constructor() {
            this.b = [];
        }
        varint(v) { v = Math.floor(v); while (v > 0x7f) {
            this.b.push((v & 0x7f) | 0x80);
            v = Math.floor(v / 128);
        } this.b.push(v); }
        tag(field, wire) { this.varint((field << 3) | wire); }
        bytes(field, data) { this.tag(field, 2); this.varint(data.length); for (const x of data)
            this.b.push(x); }
        string(field, s) { this.bytes(field, Array.from(new TextEncoder().encode(s))); }
        packed(field, vals) { const p = new Pbf(); for (const v of vals)
            p.varint(v); this.bytes(field, p.b); }
    }
    const zigzag = (n) => ((n << 1) ^ (n >> 31)) >>> 0;
    const EXT = 4096;
    function encodeTile(layers) {
        const tile = new Pbf();
        for (const name of Object.keys(layers)) {
            const feats = layers[name];
            if (!feats.length)
                continue;
            const L = new Pbf();
            L.tag(15, 0);
            L.varint(2);
            L.string(1, name);
            const keys = [], vals = [];
            const keyIdx = new Map(), valIdx = new Map();
            for (const ft of feats) {
                const F = new Pbf();
                const tags = [];
                for (const [k, v] of Object.entries(ft.props)) {
                    if (!keyIdx.has(k)) {
                        keyIdx.set(k, keys.length);
                        keys.push(k);
                    }
                    const vk = typeof v + ':' + v;
                    if (!valIdx.has(vk)) {
                        valIdx.set(vk, vals.length);
                        vals.push(v);
                    }
                    tags.push(keyIdx.get(k), valIdx.get(vk));
                }
                F.packed(2, tags);
                F.tag(3, 0);
                F.varint(ft.type);
                const geom = [];
                let cx = 0, cy = 0;
                for (let ring of ft.rings) {
                    if (ft.type === 3) {
                        // exterior rings: positive area in tile coordinates (y down)
                        let a = 0;
                        for (let i = 0; i < ring.length; i++) {
                            const p = ring[i], q = ring[(i + 1) % ring.length];
                            a += p[0] * q[1] - q[0] * p[1];
                        }
                        if (a < 0)
                            ring = ring.slice().reverse();
                    }
                    geom.push(1 | (1 << 3), zigzag(ring[0][0] - cx), zigzag(ring[0][1] - cy));
                    cx = ring[0][0];
                    cy = ring[0][1];
                    geom.push(2 | ((ring.length - 1) << 3));
                    for (let i = 1; i < ring.length; i++) {
                        geom.push(zigzag(ring[i][0] - cx), zigzag(ring[i][1] - cy));
                        cx = ring[i][0];
                        cy = ring[i][1];
                    }
                    if (ft.type === 3)
                        geom.push(7 | (1 << 3));
                }
                F.packed(4, geom);
                L.bytes(2, F.b);
            }
            for (const k of keys)
                L.string(3, k);
            for (const v of vals) {
                const V = new Pbf();
                if (typeof v === 'string')
                    V.string(1, v);
                else {
                    V.tag(5, 0);
                    V.varint(Math.max(0, Math.round(v)));
                }
                L.bytes(4, V.b);
            }
            L.tag(5, 0);
            L.varint(EXT);
            tile.bytes(3, L.b);
        }
        return new Uint8Array(tile.b);
    }
    // Integer tile-extent points without repeats; null if degenerate.
    function cleanRing(pts, closed) {
        const out = [];
        for (const p of pts) {
            const q = [Math.round(p[0]), Math.round(p[1])];
            const l = out[out.length - 1];
            if (!l || l[0] !== q[0] || l[1] !== q[1])
                out.push(q);
        }
        if (closed && out.length > 1 && out[0][0] === out[out.length - 1][0] && out[0][1] === out[out.length - 1][1])
            out.pop();
        return out.length >= (closed ? 3 : 2) ? out : null;
    }
    // ---------- vector content: trees, towns ----------
    const M_PER_DEG_LAT = 110574;
    function renderVector(z, tx, ty) {
        const f = field(z, tx, ty);
        const n = 2 ** z;
        const lonOf = (u) => (tx + u / EXT) / n * 360 - 180;
        const latOf = (v) => Math.atan(Math.sinh(Math.PI * (1 - 2 * (ty + v / EXT) / n))) * 180 / Math.PI;
        const toU = (lon) => ((lon + 180) / 360 * n - tx) * EXT;
        const toV = (lat) => { const r = lat * Math.PI / 180; return ((1 - Math.log(Math.tan(r) + 1 / Math.cos(r)) / Math.PI) / 2 * n - ty) * EXT; };
        const latC = latOf(EXT / 2), lonC = lonOf(EXT / 2);
        const mPerUnit = 40075016 * Math.cos(latC * Math.PI / 180) / (n * EXT);
        const gsKm = kmPerPx(z, latC * Math.PI / 180);
        const pixOf = (u, v) => [Math.min(W - 1, Math.max(0, Math.floor(u / EXT * W))), Math.min(W - 1, Math.max(0, Math.floor(v / EXT * W)))];
        const layers = { trees: [], buildings: [], streets: [] };
        const tileHalfM = EXT / 2 * mPerUnit * 1.5;
        const near = [];
        for (const t of towns) {
            const de = (t.lon - lonC) * Math.cos(latC * Math.PI / 180) * 111320, dn = (t.lat - latC) * M_PER_DEG_LAT;
            if (Math.abs(de) < tileHalfM + t.radius && Math.abs(dn) < tileHalfM + t.radius)
                near.push(t);
        }
        const urban = (lon, lat) => {
            let u = 0;
            for (const t of near) {
                const de = (lon - t.lon) * Math.cos(t.lat * Math.PI / 180) * 111320, dn = (lat - t.lat) * M_PER_DEG_LAT;
                u = Math.max(u, 1 - smooth(0.7, 1.15, Math.sqrt(de * de + dn * dn) / t.radius));
            }
            return u;
        };
        // trees: jittered grid, density from the canopy model; box crowns
        if (z >= 13) {
            const spacingM = z >= 14 ? 22 : 44;
            const step = spacingM / mPerUnit;
            const cells = Math.ceil(EXT / step);
            for (let gj = 0; gj < cells; gj++)
                for (let gi = 0; gi < cells; gi++) {
                    const gx = tx * cells + gi, gy = ty * cells + gj; // global address
                    const r1 = rand(KIND_TREE, z, gx, gy), r2 = rand(KIND_TREE, z, gy, gx, 7), r3 = rand(KIND_TREE, z, gx ^ 0x5bd1, gy);
                    const u = (gi + 0.15 + 0.7 * r1) * step, v = (gj + 0.15 + 0.7 * r2) * step;
                    if (u >= EXT || v >= EXT)
                        continue;
                    const [pi, pj] = pixOf(u, v);
                    const c = canopy(f, pi, pj, gsKm);
                    if (c <= 0.02 || r3 > c)
                        continue;
                    if (urban(lonOf(u), latOf(v)) > 0.15)
                        continue;
                    const k = (pj + 1) * E + (pi + 1);
                    const tempHere = f.tp[k] - lapse * f.hf[k];
                    const tall = 8 + 22 * smooth(0, 26, tempHere) * smooth(0.08, 0.4, f.rp[k]); // boreal ~8-12 m .. rainforest 30 m
                    const sz = (0.45 + 0.3 * r1) * spacingM / mPerUnit;
                    const ring = cleanRing([[u - sz / 2, v - sz / 2], [u + sz / 2, v - sz / 2], [u + sz / 2, v + sz / 2], [u - sz / 2, v + sz / 2]], true);
                    if (!ring)
                        continue;
                    const shadeIdx = Math.floor(r2 * 3);
                    const colour = tempHere < 6 ? ['#2f4a35', '#365640', '#2a4230'][shadeIdx] : ['#3f6b2f', '#4a7a35', '#365d29'][shadeIdx];
                    layers.trees.push({ type: 3, rings: [ring], props: { h: Math.round(tall * (0.7 + 0.6 * r3)), base: Math.round(tall * 0.25), c: colour } });
                }
        }
        // towns: a warped street grid per town, blocks split into lots, one
        // building per lot; heights fall off from the centre
        if (z >= 12) {
            for (const t of near) {
                const cosLat = Math.cos(t.lat * Math.PI / 180);
                const theta = rand(KIND_TOWN, t.idx, 1) * Math.PI;
                const block = 85 + 45 * rand(KIND_TOWN, t.idx, 2);
                const maxFloors = 3 + Math.round(42 * Math.pow(Math.max(0, 1 - t.rank / 150), 3));
                const warpL = 650, warpA = block * 0.7, off = t.idx * 17.31;
                const ct = Math.cos(theta), st = Math.sin(theta);
                // grid (a, b) metres -> world east/north metres, with an organic warp
                const toWorld = (a, b) => {
                    const e = a * ct - b * st, nn = a * st + b * ct;
                    return [e + warpA * perlin(e / warpL, nn / warpL, off), nn + warpA * perlin(e / warpL + 31.7, nn / warpL, off)];
                };
                const uv = (e, nn) => [toU(t.lon + e / (111320 * cosLat)), toV(t.lat + nn / M_PER_DEG_LAT)];
                const corners = [[0, 0], [EXT, 0], [0, EXT], [EXT, EXT]].map(([u, v]) => {
                    const e = (lonOf(u) - t.lon) * 111320 * cosLat, nn = (latOf(v) - t.lat) * M_PER_DEG_LAT;
                    return [e * ct + nn * st, -e * st + nn * ct];
                });
                const lim = t.radius * 1.1;
                const a0 = Math.max(-lim, Math.min(...corners.map(c => c[0])) - 2 * warpA), a1 = Math.min(lim, Math.max(...corners.map(c => c[0])) + 2 * warpA);
                const b0 = Math.max(-lim, Math.min(...corners.map(c => c[1])) - 2 * warpA), b1 = Math.min(lim, Math.max(...corners.map(c => c[1])) + 2 * warpA);
                if (a0 >= a1 || b0 >= b1)
                    continue;
                const inTile = (u, v) => u >= 0 && u < EXT && v >= 0 && v < EXT;
                const onLand = (u, v) => { const [pi, pj] = pixOf(u, v); return f.land[(pj + 1) * E + (pi + 1)] === 1; };
                const steep = (u, v) => { const [pi, pj] = pixOf(u, v); const [gx, gy] = gradient(f, pi, pj, gsKm); return Math.sqrt(gx * gx + gy * gy) > 0.35; };
                for (let bi = Math.floor(a0 / block); bi <= Math.ceil(a1 / block); bi++) {
                    for (let bj = Math.floor(b0 / block); bj <= Math.ceil(b1 / block); bj++) {
                        const ca = (bi + 0.5) * block, cb = (bj + 0.5) * block;
                        const r = Math.sqrt(ca * ca + cb * cb) / t.radius;
                        if (r > 1.05)
                            continue;
                        const fill = 1 - smooth(0.45, 1.05, r);
                        if (rand(KIND_BLOCK, t.idx, bi, bj) > 0.25 + 0.75 * fill)
                            continue; // parks, gaps
                        const core = Math.exp(-((r / 0.28) ** 2));
                        const lots = core > 0.5 ? 2 : 3;
                        const street = core > 0.3 ? 9 : 6;
                        const lw = (block - 2 * street) / lots;
                        for (let li = 0; li < lots; li++)
                            for (let lj = 0; lj < lots; lj++) {
                                const lot = li * 8 + lj;
                                if (rand(KIND_LOT, t.idx, bi, bj, lot) > 0.35 + 0.6 * fill)
                                    continue;
                                const set = 1.5 + 4 * rand(KIND_LOT, t.idx, bi, bj, lot, 1) * (1 - core);
                                const xa = bi * block + street + li * lw + set, xb = bi * block + street + (li + 1) * lw - set;
                                const ya = bj * block + street + lj * lw + set, yb = bj * block + street + (lj + 1) * lw - set;
                                if (xb - xa < 4 || yb - ya < 4)
                                    continue;
                                const [ce, cn] = toWorld((xa + xb) / 2, (ya + yb) / 2);
                                const [cu, cv] = uv(ce, cn);
                                if (!inTile(cu, cv) || !onLand(cu, cv) || steep(cu, cv))
                                    continue;
                                const ring = cleanRing([[xa, ya], [xb, ya], [xb, yb], [xa, yb]].map(([a, b]) => { const [e, nn] = toWorld(a, b); return uv(e, nn); }), true);
                                if (!ring)
                                    continue;
                                const rh = rand(KIND_LOT, t.idx, bi, bj, lot, 2);
                                const floors = 1 + Math.round((maxFloors - 1) * core * Math.pow(rh, 1.6) + 2 * rand(KIND_LOT, t.idx, bi, bj, lot, 3));
                                const pal = floors > 8 ? ['#c9d1d8', '#aeb8c2', '#d8d4cc', '#9aa7b3'] : ['#e8dfd0', '#d9c7ad', '#c98d6b', '#efe9e1', '#cfb79a'];
                                const colour = pal[Math.floor(rand(KIND_LOT, t.idx, bi, bj, lot, 4) * pal.length)];
                                layers.buildings.push({ type: 3, rings: [ring], props: { h: Math.round(floors * 3.2), c: colour } });
                            }
                    }
                }
                // streets: the grid lines, sampled every 15 m, kept where on land
                if (z >= 13) {
                    const stepM = 15;
                    const line = (fixed, from, to, alongA, cls) => {
                        let cur = [];
                        const flush = () => { const r = cleanRing(cur, false); if (r)
                            layers.streets.push({ type: 2, rings: [r], props: { cls } }); cur = []; };
                        for (let s = from; s <= to; s += stepM) {
                            const a = alongA ? s : fixed, b = alongA ? fixed : s;
                            const rr = Math.sqrt(a * a + b * b) / t.radius;
                            const [e, nn] = toWorld(a, b);
                            const [u, v] = uv(e, nn);
                            const ok = rr < 0.98 && u > -64 && u < EXT + 64 && v > -64 && v < EXT + 64 && onLand(Math.min(EXT - 1, Math.max(0, u)), Math.min(EXT - 1, Math.max(0, v)));
                            if (ok)
                                cur.push([u, v]);
                            else if (cur.length)
                                flush();
                        }
                        flush();
                    };
                    for (let bi = Math.ceil(a0 / block); bi <= Math.floor(a1 / block); bi++)
                        line(bi * block, b0, b1, false, bi % 4 === 0 ? 'main' : 'minor');
                    for (let bj = Math.ceil(b0 / block); bj <= Math.floor(b1 / block); bj++)
                        line(bj * block, a0, a1, true, bj % 4 === 0 ? 'main' : 'minor');
                }
            }
        }
        return encodeTile(layers);
    }
    // ---------- messages ----------
    let canvas = null;
    async function png(px8) {
        if (!canvas)
            canvas = new OffscreenCanvas(W, W);
        canvas.getContext('2d').putImageData(new ImageData(px8, W, W), 0, 0);
        const blob = await canvas.convertToBlob({ type: 'image/png' });
        return blob.arrayBuffer();
    }
    ctx.onmessage = async (e) => {
        const m = e.data;
        if (m.type === 'init') {
            init(m.terrain, m.seed);
            ctx.postMessage({ type: 'ready' });
            return;
        }
        try {
            let buf;
            if (m.type === 'tile')
                buf = await png(renderColour(m.z, m.x, m.y));
            else if (m.type === 'dem')
                buf = await png(renderDem(m.z, m.x, m.y));
            else if (m.type === 'vec') {
                const u8 = renderVector(m.z, m.x, m.y);
                buf = u8.buffer.slice(u8.byteOffset, u8.byteOffset + u8.byteLength);
            }
            else
                return;
            ctx.postMessage({ type: 'tile', id: m.id, buf }, [buf]);
        }
        catch (err) {
            ctx.postMessage({ type: 'tile', id: m.id, error: String(err?.stack || err) });
        }
    };
})();
