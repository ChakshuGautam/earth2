window.onerror = function (msg, url, line) { const d = document.createElement("div"); d.style.cssText = "position:fixed;top:0;left:0;background:red;color:white;padding:8px;z-index:9999;font-size:12px;"; d.textContent = msg + " at " + url + ":" + line; document.body.appendChild(d); };
const PACK = './world';
const map = new maplibregl.Map({
    container: 'map',
    // Globe projection: polar regions and the antimeridian render as on a real
    // sphere instead of being stretched/clipped by Web Mercator.
    style: { version: 8, projection: { type: 'globe' }, glyphs: 'https://demotiles.maplibre.org/font/{fontstack}/{range}.pbf', sources: {}, layers: [{ id: 'bg', type: 'background', paint: { 'background-color': '#0e2a5c' } }] },
    center: [0, 20],
    zoom: 2.2,
    maxZoom: 17.5,
    maxPitch: 85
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
            const w = new Worker('./terrain-worker.js?v=4');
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
// e2terrain (colour), e2dem (terrarium elevation), e2vec (MVT): <scheme>://<version>/<z>/<x>/<y>
for (const [scheme, kind] of [['e2terrain', 'tile'], ['e2dem', 'dem'], ['e2vec', 'vec']]) {
    maplibregl.addProtocol(scheme, async (params) => {
        const [, , , z, x, y] = params.url.split('/');
        if (terrainReady)
            await terrainReady;
        const id = ++tileSeq;
        // route by tile so colour, elevation and vectors of a tile share one worker's cache
        const w = terrainWorkers[(((+x * 73856093) ^ (+y * 19349663) ^ (+z * 83492791)) >>> 0) % terrainWorkers.length];
        const m = await new Promise(resolve => { tileWaiters.set(id, resolve); w.postMessage({ type: kind, id, z: +z, x: +x, y: +y }); });
        if (m.error)
            throw new Error(m.error);
        return { data: m.buf };
    });
}
function riversGeoJSON(terrain) {
    return { type: 'FeatureCollection', features: (terrain.rivers || []).map((r) => ({
            type: 'Feature', properties: { flow: r.flow }, geometry: { type: 'LineString', coordinates: r.coords }
        })) };
}
// 3D shortcuts: the largest city, the highest mountain belt, the densest forest.
function setupFlyButtons(terrain) {
    const n = terrain.lat.length;
    let peak = -1, wood = -1, bestP = -1, bestW = -1;
    for (let i = 0; i < n; i++) {
        const h = terrain.height[i];
        if (h <= 0)
            continue;
        const p = h + 2 * (terrain.mountain ? terrain.mountain[i] : 0);
        if (p > bestP) {
            bestP = p;
            peak = i;
        }
        const t = terrain.temp_sea[i] - (terrain.lapse_rate || 6.5) * h;
        const w = Math.min(terrain.rain[i], 0.4) * (t > 0 ? 1 : 0) * (h < 1.2 ? 1 : 0.3);
        if (w > bestW) {
            bestW = w;
            wood = i;
        }
    }
    const town = (terrain.towns || []).reduce((a, b) => (!a || b.pop > a.pop ? b : a), null);
    const fly = (lon, lat, zoom, pitch, bearing) => map.flyTo({ center: [lon, lat], zoom, pitch, bearing, duration: 4000, essential: true });
    const bind = (id, fn) => { const el = document.getElementById(id); if (el)
        el.onclick = fn; };
    bind('flyCity', () => town && fly(town.lon, town.lat, 14.6, 66, 28));
    bind('flyMountains', () => peak >= 0 && fly(terrain.lon[peak], terrain.lat[peak], 10.3, 72, -20));
    bind('flyForest', () => wood >= 0 && fly(terrain.lon[wood], terrain.lat[wood], 14.8, 68, 40));
    bind('flyGlobe', () => map.flyTo({ zoom: 2.2, pitch: 0, bearing: 0, duration: 3000 }));
    window.__flyTargets = { town, peak: peak >= 0 ? [terrain.lon[peak], terrain.lat[peak]] : null, wood: wood >= 0 ? [terrain.lon[wood], terrain.lat[wood]] : null };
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
        terrain = await (await fetch(PACK + '/terrain.json?v=8')).json();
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
        map.addSource('terrain', { type: 'raster', tiles: ['e2terrain://' + terrainVersion + '/{z}/{x}/{y}'], tileSize: 256, maxzoom: 15 });
        map.addSource('dem', { type: 'raster-dem', tiles: ['e2dem://' + terrainVersion + '/{z}/{x}/{y}'], tileSize: 256, maxzoom: 14, encoding: 'terrarium' });
        map.addSource('objects', { type: 'vector', tiles: ['e2vec://' + terrainVersion + '/{z}/{x}/{y}'], minzoom: 13, maxzoom: 14 });
        try {
            map.setTerrain({ source: 'dem', exaggeration: 1.3 });
        }
        catch (e) {
            console.warn('terrain', e);
        }
        try {
            map.setSky({ 'sky-color': '#6fa6dc', 'horizon-color': '#dbe7f2', 'fog-color': '#d6e0ea', 'sky-horizon-blend': 0.6,
                'horizon-fog-blend': 0.7, 'fog-ground-blend': 0.35, 'atmosphere-blend': ['interpolate', ['linear'], ['zoom'], 0, 1, 5, 1, 8, 0] });
        }
        catch (e) {
            console.warn('sky', e);
        }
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
    // roads (generated by the engine: routed between settlements over terrain)
    try {
        const roads = await (await fetch(PACK + '/geometry/roads.geojson?v=7')).json();
        map.addSource('roads', { type: 'geojson', data: roads });
        map.addLayer({ id: 'roads-casing', type: 'line', source: 'roads', minzoom: 3,
            layout: { 'line-cap': 'round', 'line-join': 'round' },
            paint: { 'line-color': '#7a5a30', 'line-opacity': 0.5,
                'line-width': ['interpolate', ['linear'], ['zoom'], 3, ['match', ['get', 'class'], 'highway', 2.2, 1.2], 8, ['match', ['get', 'class'], 'highway', 6, 3.5]] } });
        map.addLayer({ id: 'roads', type: 'line', source: 'roads',
            layout: { 'line-cap': 'round', 'line-join': 'round' },
            paint: { 'line-color': ['match', ['get', 'class'], 'highway', '#f2b33d', '#fff6d8'],
                'line-width': ['interpolate', ['linear'], ['zoom'], 1, ['match', ['get', 'class'], 'highway', 0.8, 0.3], 3, ['match', ['get', 'class'], 'highway', 1.4, 0.7], 8, ['match', ['get', 'class'], 'highway', 4, 2.2]] } });
    }
    catch (e) {
        console.warn('roads', e);
    }
    // settlements: dots sized by population, labels by importance
    try {
        const rows = (await (await fetch(PACK + '/places.jsonl?v=7')).text()).split('\n').filter(Boolean).map(l => JSON.parse(l));
        const towns = rows.filter((p) => p.level === 'place' && p.centre);
        const pops = towns.map((p) => p.population || 0).sort((a, b) => b - a);
        const rankOf = (pop) => pops.indexOf(pop);
        const fc = { type: 'FeatureCollection', features: towns.map((p) => ({ type: 'Feature',
                properties: { name: p.name, population: p.population || 0, capital: !!p.capital, rank: rankOf(p.population || 0), id: p.id, level: p.level, language: p.language },
                geometry: { type: 'Point', coordinates: p.centre } })) };
        map.addSource('settlements', { type: 'geojson', data: fc });
        map.addLayer({ id: 'settlements', type: 'circle', source: 'settlements',
            paint: { 'circle-opacity': ['step', ['zoom'], ['case', ['<', ['get', 'rank'], 25], 1, 0], 3, ['case', ['<', ['get', 'rank'], 120], 1, 0], 5, 1],
                'circle-stroke-opacity': ['step', ['zoom'], ['case', ['<', ['get', 'rank'], 25], 1, 0], 3, ['case', ['<', ['get', 'rank'], 120], 1, 0], 5, 1],
                'circle-color': ['case', ['get', 'capital'], '#c0392b', '#ffffff'], 'circle-stroke-color': '#333', 'circle-stroke-width': 1,
                'circle-radius': ['interpolate', ['linear'], ['zoom'], 1, ['interpolate', ['linear'], ['get', 'rank'], 0, 4, 50, 2, 300, 1.2], 7, ['interpolate', ['linear'], ['get', 'rank'], 0, 7, 50, 4.5, 300, 3]] } });
        map.addLayer({ id: 'settlement-labels', type: 'symbol', source: 'settlements',
            layout: { 'text-field': ['step', ['zoom'], ['case', ['<', ['get', 'rank'], 8], ['get', 'name'], ''], 3, ['case', ['<', ['get', 'rank'], 40], ['get', 'name'], ''],
                    5, ['case', ['<', ['get', 'rank'], 150], ['get', 'name'], ''], 7, ['get', 'name']], 'text-font': ['Open Sans Semibold'], 'text-size': ['interpolate', ['linear'], ['get', 'rank'], 0, 14, 40, 12, 300, 10],
                'text-offset': [0, 0.9], 'text-anchor': 'top', 'symbol-sort-key': ['get', 'rank'] },
            paint: { 'text-color': '#1d1d1d', 'text-halo-color': 'rgba(255,255,255,0.85)', 'text-halo-width': 1.4 } });
        map.on('click', 'settlements', (e) => showCard(e.features[0].properties));
        // open the view over the largest settlement (land), unless the URL sets one
        if (towns.length && !new URLSearchParams(location.search).get('center')) {
            const top = towns.reduce((a, b) => ((b.population || 0) > (a.population || 0) ? b : a));
            map.jumpTo({ center: top.centre });
        }
    }
    catch (e) {
        console.warn('settlements', e);
    }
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
    if (map.getSource('objects')) {
        map.addLayer({ id: 'streets', type: 'line', source: 'objects', 'source-layer': 'streets', minzoom: 13,
            layout: { 'line-cap': 'round', 'line-join': 'round' },
            paint: { 'line-color': ['match', ['get', 'cls'], 'main', '#f4efe4', '#e6e0d4'],
                'line-width': ['interpolate', ['exponential', 2], ['zoom'], 13, ['match', ['get', 'cls'], 'main', 1.5, 0.7], 17, ['match', ['get', 'cls'], 'main', 14, 8]] } });
        map.addLayer({ id: 'trees', type: 'fill-extrusion', source: 'objects', 'source-layer': 'trees', minzoom: 13,
            paint: { 'fill-extrusion-color': ['get', 'c'], 'fill-extrusion-height': ['get', 'h'], 'fill-extrusion-base': ['get', 'base'], 'fill-extrusion-opacity': 1 } });
        map.addLayer({ id: 'buildings', type: 'fill-extrusion', source: 'objects', 'source-layer': 'buildings', minzoom: 13,
            paint: { 'fill-extrusion-color': ['get', 'c'], 'fill-extrusion-height': ['get', 'h'], 'fill-extrusion-base': 0, 'fill-extrusion-opacity': 1,
                'fill-extrusion-vertical-gradient': true } });
    }
    if (terrain)
        setupFlyButtons(terrain);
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
        if (map.getSource('dem'))
            map.getSource('dem').setTiles(['e2dem://' + terrainVersion + '/{z}/{x}/{y}']);
        if (map.getSource('objects'))
            map.getSource('objects').setTiles(['e2vec://' + terrainVersion + '/{z}/{x}/{y}']);
        setupFlyButtons(t);
        if (map.getSource('rivers'))
            map.getSource('rivers').setData(riversGeoJSON(t));
        if (result.roadsGeoJSON && map.getSource('roads'))
            map.getSource('roads').setData(JSON.parse(result.roadsGeoJSON));
    }
    if (map.getSource('languages'))
        map.getSource('languages').setData(ldata);
    setStatus('Lab world generated: ' + result.cells + ' cells, ' + result.living + ' living languages');
});
window.__map = map;
