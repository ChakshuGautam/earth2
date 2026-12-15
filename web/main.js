window.onerror = function (msg, url, line) { const d = document.createElement("div"); d.style.cssText = "position:fixed;top:0;left:0;background:red;color:white;padding:8px;z-index:9999;font-size:12px;"; d.textContent = msg + " at " + url + ":" + line; document.body.appendChild(d); };
const PACK = './world';
const map = new maplibregl.Map({
    container: 'map',
    // Globe projection: polar regions and the antimeridian render as on a real
    // sphere instead of being stretched/clipped by Web Mercator.
    style: { version: 8, projection: { type: 'globe' }, sources: {}, layers: [{ id: 'bg', type: 'background', paint: { 'background-color': '#0e2a5c' } }] },
    center: [0, 20],
    zoom: 2.2,
    maxZoom: 13
});
window.__map = map;
map.addControl(new maplibregl.NavigationControl({ visualizePitch: true }), 'top-right');
if (maplibregl.GlobeControl)
    map.addControl(new maplibregl.GlobeControl(), 'top-right');
map.addControl(new maplibregl.ScaleControl({ unit: 'metric' }), 'bottom-right');
// ---- procedural terrain tiles (rendered in workers, see terrain-worker.ts) ----
const terrainWorkers = [];
let terrainReady = null;
let terrainVersion = 0;
let tileSeq = 0;
const tileWaiters = new Map();
function loadTerrain(terrain, seed) {
    if (!terrainWorkers.length) {
        const n = Math.max(2, Math.min(6, (navigator.hardwareConcurrency || 4) - 1));
        for (let i = 0; i < n; i++) {
            const w = new Worker('./terrain-worker.js?v=1');
            w.onmessage = (e) => {
                const m = e.data;
                if (m.type === 'tile' && tileWaiters.has(m.id)) {
                    tileWaiters.get(m.id)(m);
                    tileWaiters.delete(m.id);
                }
            };
            terrainWorkers.push(w);
        }
    }
    terrainVersion++;
    terrainReady = Promise.all(terrainWorkers.map(w => new Promise(resolve => {
        const prev = w.onmessage;
        w.onmessage = (e) => {
            if (e.data.type === 'ready') {
                w.onmessage = prev;
                resolve();
            }
            else if (prev)
                prev(e);
        };
        w.postMessage({ type: 'init', terrain, seed });
    }))).then(() => undefined);
    return terrainReady;
}
maplibregl.addProtocol('e2terrain', async (params) => {
    // e2terrain://<version>/<z>/<x>/<y>
    const [, , , z, x, y] = params.url.split('/');
    if (terrainReady)
        await terrainReady;
    const id = ++tileSeq;
    const w = terrainWorkers[id % terrainWorkers.length];
    const m = await new Promise(resolve => { tileWaiters.set(id, resolve); w.postMessage({ type: 'tile', id, z: +z, x: +x, y: +y }); });
    if (m.error)
        throw new Error(m.error);
    return { data: m.buf };
});
function riversGeoJSON(terrain) {
    return { type: 'FeatureCollection', features: (terrain.rivers || []).map((r) => ({
            type: 'Feature', properties: { flow: r.flow }, geometry: { type: 'LineString', coordinates: r.coords }
        })) };
}
function setStatus(msg) {
    const el = document.getElementById('status');
    if (el)
        el.textContent = msg;
}
// Sources/layers may only be added once the style has loaded; data fetches
// that come back from cache can beat it ("Style is not done loading").
const mapLoaded = new Promise(resolve => map.once('load', () => resolve()));
let countryData = null;
let languageData = null;
let climateData = null;
let wordsByLang = {};
let changesByLang = {};
let currentRootIdx = 0;
function colorFor(prop) {
    let h = 0;
    for (let i = 0; i < prop.length; i++)
        h = (h * 31 + prop.charCodeAt(i)) >>> 0;
    return `hsl(${h % 360}, 60%, 55%)`;
}
function climateColor(lat) {
    const a = Math.abs(lat);
    if (a < 15)
        return '#2e8b57';
    if (a < 35)
        return '#9acd32';
    if (a < 55)
        return '#deb887';
    if (a < 70)
        return '#a9a9a9';
    return '#f0f8ff';
}
function addClimate(data) {
    const out = JSON.parse(JSON.stringify(data));
    out.features.forEach((f) => {
        let lat = 0, n = 0;
        const g = f.geometry;
        const coords = g.type === 'Polygon' ? g.coordinates[0] : (g.coordinates[0] || [])[0] || [];
        coords.forEach((c) => { lat += c[1]; n++; });
        const clat = n ? lat / n : 0;
        f.properties = f.properties || {};
        f.properties._color = climateColor(clat);
    });
    return out;
}
function colourLanguagesByRoot(rootIdx) {
    if (!languageData)
        return;
    languageData.features.forEach((f) => {
        const lang = f.properties && f.properties.language;
        const wr = lang ? wordsByLang[lang] : null;
        let label = lang || '';
        if (wr && wr.words && wr.words[rootIdx]) {
            label = wr.words[rootIdx];
        }
        f.properties = f.properties || {};
        f.properties._color = colorFor(String(label));
        f.properties._root = label;
    });
    if (map.getSource('languages'))
        map.getSource('languages').setData(languageData);
}
function showPrediction(lang) {
    const box = document.getElementById('pred');
    if (!box)
        return;
    const wr = wordsByLang[lang];
    if (!wr) {
        box.textContent = 'No word data for ' + lang;
        return;
    }
    const changes = changesByLang[lang] || [];
    let html = '<b>' + lang + '</b><br/>';
    html += 'Sound changes: ' + (changes.length ? changes.slice(0, 6).join(', ') : 'none') + '<br/>';
    html += '<table style="font-size:11px">';
    for (let i = 0; i < Math.min(8, wr.concepts.length); i++) {
        html += '<tr><td>' + wr.concepts[i] + '</td><td>' + (wr.ancestor[i] || '') + '</td><td>→</td><td>' + (wr.words[i] || '') + '</td></tr>';
    }
    html += '</table>';
    box.innerHTML = html;
}
function showCard(props) {
    const card = document.getElementById('card');
    if (!card)
        return;
    card.style.display = 'block';
    const keys = Object.keys(props).filter((k) => !k.startsWith('_'));
    card.innerHTML = '<b>' + (props.name || props.id || props.language || 'Region') + '</b><br/>' +
        keys.map((k) => k + ': ' + props[k]).join('<br/>');
    if (props.language)
        showPrediction(props.language);
}
async function initMap() {
    countryData = await (await fetch(PACK + '/geometry/country.geojson?v=6')).json();
    try {
        languageData = await (await fetch(PACK + '/history/0.geojson?v=6')).json();
    }
    catch (e) {
        console.warn(e);
    }
    if (countryData) {
        countryData.features.forEach((f) => {
            const id = (f.properties && (f.properties.id || f.properties.name)) || Math.random();
            f.properties = f.properties || {};
            f.properties._color = colorFor(String(id));
        });
    }
    if (languageData) {
        languageData.features.forEach((f) => {
            const id = (f.properties && f.properties.language) || Math.random();
            f.properties = f.properties || {};
            f.properties._color = colorFor(String(id));
        });
    }
    climateData = countryData ? addClimate(countryData) : null;
    // load words.jsonl
    try {
        const txt = await (await fetch(PACK + '/words.jsonl')).text();
        txt.split('\n').filter(Boolean).forEach((line) => {
            const o = JSON.parse(line);
            wordsByLang[o.language] = o;
        });
    }
    catch (e) {
        console.warn(e);
    }
    // load changes.jsonl (collect rule ids per language)
    try {
        const txt = await (await fetch(PACK + '/changes.jsonl')).text();
        txt.split('\n').filter(Boolean).forEach((line) => {
            const o = JSON.parse(line);
            const lang = o.language;
            if (!lang)
                return;
            if (!changesByLang[lang])
                changesByLang[lang] = [];
            if (o.type === 'change' && o.rule && changesByLang[lang].indexOf(o.rule) < 0) {
                changesByLang[lang].push(o.rule);
            }
        });
    }
    catch (e) {
        console.warn(e);
    }
    // populate root select
    const rootSelect = document.getElementById('rootSelect');
    if (rootSelect) {
        const firstLang = Object.keys(wordsByLang)[0];
        const concepts = firstLang ? wordsByLang[firstLang].concepts : [];
        concepts.forEach((c, i) => {
            const opt = document.createElement('option');
            opt.value = String(i);
            opt.textContent = c;
            rootSelect.appendChild(opt);
        });
    }
    let terrain = null;
    try {
        terrain = await (await fetch(PACK + '/terrain.json?v=7')).json();
    }
    catch (e) {
        console.warn(e);
    }
    let seed = 'earth2';
    try {
        seed = (await (await fetch(PACK + '/settings.json?v=7')).json()).seed || seed;
    }
    catch (e) { /* default */ }
    if (terrain)
        loadTerrain(terrain, seed);
    await mapLoaded;
    if (terrain) {
        map.addSource('terrain', { type: 'raster', tiles: ['e2terrain://' + terrainVersion + '/{z}/{x}/{y}'], tileSize: 256, maxzoom: 13 });
        map.addLayer({ id: 'terrain', type: 'raster', source: 'terrain', paint: { 'raster-fade-duration': 150 } });
        map.addSource('rivers', { type: 'geojson', data: riversGeoJSON(terrain) });
        map.addLayer({ id: 'rivers', type: 'line', source: 'rivers', layout: { 'line-cap': 'round', 'line-join': 'round' },
            paint: { 'line-color': '#4a86b8', 'line-width': ['interpolate', ['linear'], ['zoom'], 1, ['+', 0.4, ['*', 1.2, ['get', 'flow']]], 6, ['+', 1.2, ['*', 4, ['get', 'flow']]]] } });
    }
    map.addSource('countries', { type: 'geojson', data: countryData });
    map.addLayer({ id: 'countries', type: 'fill', source: 'countries',
        paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity': 0.45 } });
    map.addLayer({ id: 'country-borders', type: 'line', source: 'countries',
        paint: { 'line-color': '#5a4a5a', 'line-width': ['interpolate', ['linear'], ['zoom'], 1, 0.6, 6, 1.6], 'line-opacity': 0.8 } });
    if (languageData) {
        map.addSource('languages', { type: 'geojson', data: languageData });
        map.addLayer({ id: 'languages', type: 'fill', source: 'languages',
            paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity': 0.45 },
            layout: { visibility: 'none' } });
    }
    if (climateData) {
        map.addSource('climate', { type: 'geojson', data: climateData });
        map.addLayer({ id: 'climate', type: 'fill', source: 'climate',
            paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity': 0.45 },
            layout: { visibility: 'none' } });
    }
    map.on('click', 'countries', (e) => showCard(e.features[0].properties));
    if (map.getLayer('languages'))
        map.on('click', 'languages', (e) => showCard(e.features[0].properties));
    if (map.getLayer('climate'))
        map.on('click', 'climate', (e) => showCard(e.features[0].properties));
}
initMap().then(() => setMode(initMode)).catch(e => { console.error('INITMAP_FAIL', e); const d = document.createElement('div'); d.style.cssText = 'position:fixed;top:0;right:0;background:red;color:#fff;padding:6px;font-size:11px;z-index:9999;'; d.textContent = 'initMap ERROR: ' + e.message; document.body.appendChild(d); });
function setMode(m) {
    if (map.getLayer('countries'))
        map.setLayoutProperty('countries', 'visibility', m === 'country' ? 'visible' : 'none');
    if (map.getLayer('country-borders'))
        map.setLayoutProperty('country-borders', 'visibility', m === 'terrain' || m === 'country' ? 'visible' : 'none');
    if (map.getLayer('languages'))
        map.setLayoutProperty('languages', 'visibility', m === 'language' ? 'visible' : 'none');
    if (map.getLayer('climate'))
        map.setLayoutProperty('climate', 'visibility', m === 'climate' ? 'visible' : 'none');
    const url = new URL(location.href);
    url.searchParams.set('mode', m);
    history.replaceState(null, '', url);
}
const modeEl = document.getElementById('mode');
modeEl.addEventListener('change', (e) => setMode(e.target.value));
const yearEl = document.getElementById('year');
const yearVal = document.getElementById('yearVal');
yearEl.addEventListener('input', async (e) => {
    const y = e.target.value;
    yearVal.textContent = y;
    try {
        const data = await (await fetch(PACK + '/history/' + y + '.geojson?v=6')).json();
        data.features.forEach((f) => {
            const id = (f.properties && f.properties.language) || Math.random();
            f.properties = f.properties || {};
            f.properties._color = colorFor(String(id));
        });
        if (map.getSource('languages'))
            map.getSource('languages').setData(data);
    }
    catch (err) {
        console.warn(err);
    }
});
const initMode = new URLSearchParams(location.search).get('mode') || 'terrain';
modeEl.value = initMode;
// search
const searchEl = document.getElementById('search');
searchEl.addEventListener('input', async (e) => {
    const q = e.target.value.trim().toLowerCase();
    const box = document.getElementById('searchResults');
    box.innerHTML = '';
    if (q.length < 2)
        return;
    try {
        const rows = await (await fetch(PACK + '/places.jsonl')).text();
        const lines = rows.split('\n').filter(Boolean);
        const matches = [];
        for (const ln of lines) {
            const o = JSON.parse(ln);
            if (String(o.name || '').toLowerCase().includes(q))
                matches.push(o);
            if (matches.length >= 8)
                break;
        }
        matches.forEach((o) => {
            const div = document.createElement('div');
            div.textContent = o.name + ' (' + o.level + ')';
            div.style.cursor = 'pointer';
            div.onclick = () => { map.flyTo({ center: o.centre, zoom: 6 }); showCard(o); };
            box.appendChild(div);
        });
    }
    catch (err) {
        console.warn(err);
    }
});
// root-word colouring
const rootBox = document.createElement('div');
rootBox.style.cssText = 'position:absolute;bottom:12px;left:12px;background:rgba(255,255,255,.9);padding:8px;border-radius:8px;max-width:320px;z-index:10;';
rootBox.innerHTML = '<select id="rootSelect" style="width:140px"></select> <button id="colourRoot">Colour by root</button><div id="pred" style="font-size:12px;margin-top:4px"></div>';
document.body.appendChild(rootBox);
const colourBtn = document.getElementById('colourRoot');
colourBtn.addEventListener('click', () => {
    const sel = document.getElementById('rootSelect');
    currentRootIdx = parseInt(sel.value || '0');
    colourLanguagesByRoot(currentRootIdx);
    setMode('language');
    document.getElementById('mode').value = 'language';
});
// WASM Lab
let wasmReady = false;
async function loadWasm() {
    if (wasmReady)
        return true;
    try {
        const GoCtor = globalThis.Go || window.Go;
        const go = new GoCtor();
        const res = await WebAssembly.instantiateStreaming(fetch('./earth2.wasm?v=3'), go.importObject);
        go.run(res.instance);
        wasmReady = true;
        return true;
    }
    catch (e) {
        console.warn('WASM load failed:', e);
        return false;
    }
}
const runLabBtn = document.getElementById('runLab');
runLabBtn.addEventListener('click', async () => {
    const ok = await loadWasm();
    if (!ok) {
        setStatus('WASM not available');
        return;
    }
    setStatus('Generating…');
    const settings = {
        cells_freq: parseInt(document.getElementById('labCells').value),
        settlements: parseInt(document.getElementById('labSettle').value),
        plates: parseInt(document.getElementById('labPlates').value),
        land_share: parseFloat(document.getElementById('labSea').value),
        origin_lon: parseFloat(document.getElementById('labOriginLon').value),
        origin_lat: parseFloat(document.getElementById('labOriginLat').value),
        change_rate: parseFloat(document.getElementById('labChange').value),
        contact_rate: parseFloat(document.getElementById('labContact').value),
    };
    const seed = document.getElementById('labSeed').value;
    const gen = window.earth2Generate;
    const result = gen(JSON.stringify(settings), seed);
    if (result.error) {
        setStatus('Error: ' + result.error);
        return;
    }
    const cdata = JSON.parse(result.countryGeoJSON);
    const ldata = JSON.parse(result.languageGeoJSON);
    cdata.features.forEach((f) => {
        const id = (f.properties && (f.properties.id || f.properties.name)) || Math.random();
        f.properties = f.properties || {};
        f.properties._color = colorFor(String(id));
    });
    ldata.features.forEach((f) => {
        const id = (f.properties && f.properties.language) || Math.random();
        f.properties = f.properties || {};
        f.properties._color = colorFor(String(id));
    });
    if (map.getSource('countries'))
        map.getSource('countries').setData(cdata);
    if (result.terrainJSON && map.getSource('terrain')) {
        const t = JSON.parse(result.terrainJSON);
        await loadTerrain(t, seed);
        map.getSource('terrain').setTiles(['e2terrain://' + terrainVersion + '/{z}/{x}/{y}']);
        if (map.getSource('rivers'))
            map.getSource('rivers').setData(riversGeoJSON(t));
    }
    if (map.getSource('languages'))
        map.getSource('languages').setData(ldata);
    setStatus('Lab world generated: ' + result.cells + ' cells, ' + result.living + ' living languages');
});
window.__map = map;
