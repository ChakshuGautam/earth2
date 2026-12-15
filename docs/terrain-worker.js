// Procedural terrain tiles for Earth-2.
//
// The world simulation runs on a coarse geodesic grid (~200 km cells in the
// lab world). This worker renders Web Mercator raster tiles at any zoom by
//   1. interpolating the per-cell fields (height, sea-level temperature,
//      precipitation, land fraction) with Gaussian weights, and
//   2. adding fractal noise whose octave count grows with zoom, so coastlines,
//      ridges and valleys keep gaining detail as you zoom in.
// Colour follows the approach used for Earth's own vegetation: a continuous
// function of temperature and precipitation (Whittaker biome diagram), with
// temperature lapsed by the detailed elevation so snow lines and tree lines
// follow every mountain. Relief is shown with hillshading.
(() => {
    const ctx = self;
    // ---------- noise (improved Perlin, 3D, seeded) ----------
    const perm = new Uint8Array(512);
    function seedNoise(seed) {
        let h = 2166136261 >>> 0;
        for (let i = 0; i < seed.length; i++) {
            h ^= seed.charCodeAt(i);
            h = Math.imul(h, 16777619) >>> 0;
        }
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
    // Returns [fbm, ridged] in roughly [-1, 1] and [0, 1].
    function fractal(x, y, z, f0, oct, off) {
        let f = f0, a = 1, sum = 0, norm = 0, ridge = 0, rnorm = 0;
        for (let i = 0; i < oct; i++) {
            const n = perlin(x * f + off, y * f + off * 1.7, z * f - off);
            sum += a * n;
            norm += a;
            const r = 1 - Math.abs(n * 1.4);
            ridge += a * r * r;
            rnorm += a;
            // Earth-like roughness: fine scales are smoother than coarse ones
            // (gain < 0.5 past the first octaves), so terrain does not look
            // crumpled when zoomed in.
            f *= 2.03;
            a *= i < 3 ? 0.5 : 0.4;
        }
        return [sum / norm, ridge / rnorm];
    }
    // ---------- terrain data ----------
    let N = 0;
    let px, py, pz;
    let H, T, R, LAND;
    let neigh = [];
    let lapse = 6.5, cellRad = 0.035;
    const coarse = new Int32Array(36 * 72);
    function init(t, seed) {
        N = t.lat.length;
        px = new Float64Array(N);
        py = new Float64Array(N);
        pz = new Float64Array(N);
        H = new Float32Array(t.height);
        T = new Float32Array(t.temp_sea);
        R = new Float32Array(t.rain);
        LAND = new Float32Array(N);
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
        seedNoise(seed);
    }
    // Greedy walk to the nearest cell centre (exact on a Voronoi-like grid).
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
    // Smooth fields at a point: [height, tempSea, rain, landFraction].
    const base = new Float64Array(4);
    function sampleBase(x, y, z, c) {
        const s2 = (cellRad * 0.6) ** 2;
        let w = 0, h = 0, t = 0, r = 0, l = 0;
        const add = (j) => {
            const dx = x - px[j], dy = y - py[j], dz = z - pz[j];
            const wj = Math.exp(-(dx * dx + dy * dy + dz * dz) / s2);
            w += wj;
            h += wj * H[j];
            t += wj * T[j];
            r += wj * R[j];
            l += wj * LAND[j];
        };
        add(c);
        const nb = neigh[c];
        for (let k = 0; k < nb.length; k++)
            add(nb[k]);
        base[0] = h / w;
        base[1] = t / w;
        base[2] = r / w;
        base[3] = l / w;
    }
    // ---------- colour ----------
    // Whittaker-style table: rows = sea-level-lapsed temperature anchors (C),
    // cols = precipitation anchors (the simulation's own biome thresholds).
    // Tones sampled to match Earth's true-colour appearance from orbit.
    const TA = [-20, -10, 0, 10, 18, 27];
    const RA = [0.0, 0.07, 0.16, 0.30, 0.55];
    const TABLE = [
        // -20: ice sheet
        [[236, 240, 244], [236, 240, 244], [236, 240, 244], [236, 240, 244], [236, 240, 244]],
        // -10: tundra
        [[168, 160, 140], [150, 148, 122], [128, 132, 104], [118, 126, 98], [110, 122, 96]],
        // 0: cold steppe / boreal
        [[182, 170, 138], [150, 148, 108], [92, 110, 72], [62, 88, 58], [52, 80, 54]],
        // 10: temperate steppe / grassland / forest
        [[196, 180, 140], [170, 162, 112], [128, 146, 84], [74, 108, 56], [56, 96, 48]],
        // 18: warm desert / shrub / savanna / seasonal forest
        [[214, 190, 146], [190, 168, 116], [158, 154, 90], [104, 128, 62], [56, 100, 44]],
        // 27: hot desert / savanna / rainforest
        [[222, 196, 150], [200, 172, 118], [164, 156, 86], [96, 128, 56], [36, 84, 36]],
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
    const smooth = (e0, e1, x) => { const t = Math.min(1, Math.max(0, (x - e0) / (e1 - e0))); return t * t * (3 - 2 * t); };
    // ---------- tile ----------
    const W = 256, S = 4, G = W / S + 3; // base grid stride and size (with border)
    function renderTile(z, tx, ty) {
        const n = 2 ** z;
        const pixRad = 2 * Math.PI / (W * n);
        const oct = Math.max(2, Math.min(15, Math.ceil(Math.log2(cellRad / pixRad)) + 2));
        const f0 = 1.2 / cellRad;
        // unit vector for a pixel coordinate (fractional pixel index, may be -1..W)
        const vec = (i, j) => {
            const X = (tx + (i + 0.5) / W) / n, Y = (ty + (j + 0.5) / W) / n;
            const lon = X * 2 * Math.PI - Math.PI;
            const lat = Math.atan(Math.sinh(Math.PI * (1 - 2 * Y)));
            return [Math.cos(lat) * Math.cos(lon), Math.cos(lat) * Math.sin(lon), Math.sin(lat), lat];
        };
        // coarse base grid
        const bh = new Float64Array(G * G), bt = new Float64Array(G * G), br = new Float64Array(G * G), bl = new Float64Array(G * G);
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
            }
        const lerpGrid = (g, i, j) => {
            const fi = i / S + 1, fj = j / S + 1;
            const i0 = Math.floor(fi), j0 = Math.floor(fj), u = fi - i0, v = fj - j0;
            const a = g[j0 * G + i0], b = g[j0 * G + i0 + 1], c = g[(j0 + 1) * G + i0], d = g[(j0 + 1) * G + i0 + 1];
            return (a * (1 - u) + b * u) * (1 - v) + (c * (1 - u) + d * u) * v;
        };
        // detailed height for (W+2)^2 pixels, plus per-pixel fields for colour
        const E = W + 2;
        const hf = new Float32Array(E * E);
        const isLand = new Uint8Array(E * E);
        const tp = new Float32Array(E * E), rp = new Float32Array(E * E);
        for (let j = -1; j <= W; j++) {
            for (let i = -1; i <= W; i++) {
                const [x, y, zz] = vec(i, j);
                const hb = lerpGrid(bh, i, j), lf = lerpGrid(bl, i, j);
                const [fb, rg] = fractal(x, y, zz, f0, oct, 0);
                const [cn] = fractal(x, y, zz, f0 * 1.7, oct, 37.1);
                const k = (j + 1) * E + (i + 1);
                // coastline from the smooth land fraction, jittered by its own noise
                const land = (lf - 0.5) + 0.32 * cn > 0;
                isLand[k] = land ? 1 : 0;
                if (land) {
                    const m = smooth(0.5, 2.0, hb);
                    const relief = (1 - m) * fb + m * (rg * 1.6 - 0.5);
                    const amp = 0.12 + 0.55 * Math.max(hb, 0);
                    hf[k] = Math.max(0.003, Math.max(hb, 0.02) + amp * relief);
                }
                else {
                    hf[k] = Math.min(-0.005, hb + 0.35 * fb);
                }
                tp[k] = lerpGrid(bt, i, j);
                rp[k] = Math.max(0, lerpGrid(br, i, j) * (1 + 0.35 * cn));
            }
        }
        // shade + colour
        const out = new Uint8ClampedArray(W * W * 4);
        const ex = Math.max(1.5, Math.min(28, 2 ** ((9 - z) * 0.55)));
        const lx = -0.5, ly = 0.5, lz = 0.7071; // light from the north-west, 45 deg
        for (let j = 0; j < W; j++) {
            const lat = Math.atan(Math.sinh(Math.PI * (1 - 2 * (ty + (j + 0.5) / W) / n)));
            const gs = 40075 * Math.cos(lat) / (W * n); // km per pixel
            for (let i = 0; i < W; i++) {
                const k = (j + 1) * E + (i + 1);
                const o = (j * W + i) * 4;
                const h = hf[k];
                if (!isLand[k]) {
                    const d = smooth(0, 4.5, -h);
                    // shallow shelf -> deep ocean
                    let r = 70 * (1 - d) + 14 * d, g = 150 * (1 - d) + 42 * d, b = 186 * (1 - d) + 92 * d;
                    const ice = smooth(-11, -18, tp[k]); // sea ice in polar seas
                    r = r * (1 - ice) + 228 * ice;
                    g = g * (1 - ice) + 234 * ice;
                    b = b * (1 - ice) + 240 * ice;
                    out[o] = r;
                    out[o + 1] = g;
                    out[o + 2] = b;
                    out[o + 3] = 255;
                    continue;
                }
                const tempHere = tp[k] - lapse * h;
                landColour(tempHere, rp[k]);
                // bare rock on high, steep ground; permanent snow where it is cold
                const hl = (dxh, dyh) => hf[(j + 1 + dyh) * E + (i + 1 + dxh)];
                const dzdx = (hl(1, 0) - hl(-1, 0)) / (2 * gs) * ex;
                const dzdy = (hl(0, 1) - hl(0, -1)) / (2 * gs) * ex;
                const slope = Math.sqrt(dzdx * dzdx + dzdy * dzdy) / ex;
                const rock = smooth(0.015, 0.06, slope) * smooth(0.8, 2.2, h);
                col[0] = col[0] * (1 - rock) + 128 * rock;
                col[1] = col[1] * (1 - rock) + 118 * rock;
                col[2] = col[2] * (1 - rock) + 108 * rock;
                const snow = smooth(-9, -16, tempHere);
                col[0] = col[0] * (1 - snow) + 242 * snow;
                col[1] = col[1] * (1 - snow) + 245 * snow;
                col[2] = col[2] * (1 - snow) + 250 * snow;
                // hillshade (image y grows southward, so north is -dzdy)
                const nx = -dzdx, ny = dzdy, nz = 1, nl = Math.sqrt(nx * nx + ny * ny + nz * nz);
                const shade = Math.max(0, (nx * lx + ny * ly + nz * lz) / nl);
                const f = 0.45 + 0.78 * shade;
                out[o] = col[0] * f;
                out[o + 1] = col[1] * f;
                out[o + 2] = col[2] * f;
                out[o + 3] = 255;
            }
        }
        return out;
    }
    let canvas = null;
    ctx.onmessage = async (e) => {
        const m = e.data;
        if (m.type === 'init') {
            init(m.terrain, m.seed);
            ctx.postMessage({ type: 'ready' });
            return;
        }
        if (m.type === 'tile') {
            try {
                const px8 = renderTile(m.z, m.x, m.y);
                if (!canvas)
                    canvas = new OffscreenCanvas(W, W);
                const c2 = canvas.getContext('2d');
                c2.putImageData(new ImageData(px8, W, W), 0, 0);
                const blob = await canvas.convertToBlob({ type: 'image/png' });
                const buf = await blob.arrayBuffer();
                ctx.postMessage({ type: 'tile', id: m.id, buf }, [buf]);
            }
            catch (err) {
                ctx.postMessage({ type: 'tile', id: m.id, error: String(err) });
            }
        }
    };
})();
