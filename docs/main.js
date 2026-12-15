const PACK = './world';
const map = new maplibregl.Map({
    container: 'map',
    style: { version: 8, sources: {}, layers: [{ id: 'bg', type: 'background', paint: { 'background-color': '#a0c8f0' } }] },
    center: [0, 20],
    zoom: 1.5
});
let countryData = null;
let languageData = null;
let climateData = null;
function colorFor(prop) {
    let h = 0;
    for (let i = 0; i < prop.length; i++)
        h = (h * 31 + prop.charCodeAt(i)) >>> 0;
    return `hsl(${h % 360}, 60%, 55%)`;
}
function climateColor(lat) {
    const a = Math.abs(lat);
    if (a < 15)
        return '#2e8b57'; // tropical
    if (a < 35)
        return '#9acd32'; // subtropical
    if (a < 55)
        return '#deb887'; // temperate
    if (a < 70)
        return '#a9a9a9'; // boreal
    return '#f0f8ff'; // polar
}
function addClimate(data) {
    const out = JSON.parse(JSON.stringify(data));
    out.features.forEach(f => {
        // compute centroid latitude
        let lat = 0, n = 0;
        const g = f.geometry;
        const coords = g.type === 'Polygon' ? g.coordinates[0] : (g.coordinates[0] || [])[0] || [];
        coords.forEach(c => { lat += c[1]; n++; });
        const clat = n ? lat / n : 0;
        f.properties = f.properties || {};
        f.properties._color = climateColor(clat);
    });
    return out;
}
map.on('load', async () => {
    try {
        countryData = await (await fetch(PACK + '/geometry/country.geojson?v=2')).json();
    }
    catch (e) {
        console.warn(e);
    }
    try {
        languageData = await (await fetch(PACK + '/history/0.geojson?v=2')).json();
    }
    catch (e) {
        console.warn(e);
    }
    if (countryData) {
        countryData.features.forEach(f => {
            const id = (f.properties && (f.properties.id || f.properties.name)) || Math.random();
            f.properties = f.properties || {};
            f.properties._color = colorFor(String(id));
        });
    }
    if (languageData) {
        languageData.features.forEach(f => {
            const id = (f.properties && f.properties.language) || Math.random();
            f.properties = f.properties || {};
            f.properties._color = colorFor(String(id));
        });
    }
    climateData = countryData ? addClimate(countryData) : null;
    map.addSource('countries', { type: 'geojson', data: countryData });
    map.addLayer({ id: 'countries', type: 'fill', source: 'countries',
        paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity': 0.6, 'fill-outline-color': '#333' } });
    if (languageData) {
        map.addSource('languages', { type: 'geojson', data: languageData });
        map.addLayer({ id: 'languages', type: 'fill', source: 'languages',
            paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity': 0.6, 'fill-outline-color': '#333' },
            layout: { visibility: 'none' } });
    }
    if (climateData) {
        map.addSource('climate', { type: 'geojson', data: climateData });
        map.addLayer({ id: 'climate', type: 'fill', source: 'climate',
            paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity': 0.6, 'fill-outline-color': '#333' },
            layout: { visibility: 'none' } });
    }
    map.on('click', 'countries', (e) => showCard(e.features[0].properties));
    if (map.getLayer('languages'))
        map.on('click', 'languages', (e) => showCard(e.features[0].properties));
    if (map.getLayer('climate'))
        map.on('click', 'climate', (e) => showCard(e.features[0].properties));
});
function showCard(props) {
    const card = document.getElementById('card');
    card.style.display = 'block';
    const keys = Object.keys(props).filter(k => !k.startsWith('_'));
    card.innerHTML = '<b>' + (props.name || props.id || props.language || 'Region') + '</b><br/>' +
        keys.map(k => k + ': ' + props[k]).join('<br/>');
}
function setMode(m) {
    ['countries', 'languages', 'climate'].forEach(l => {
        if (map.getLayer(l))
            map.setLayoutProperty(l, 'visibility', l === m || (m === 'country' && l === 'countries') || (m === 'language' && l === 'languages') || (m === 'climate' && l === 'climate') ? 'visible' : 'none');
    });
    // simpler:
    if (map.getLayer('countries'))
        map.setLayoutProperty('countries', 'visibility', m === 'country' ? 'visible' : 'none');
    if (map.getLayer('languages'))
        map.setLayoutProperty('languages', 'visibility', m === 'language' ? 'visible' : 'none');
    if (map.getLayer('climate'))
        map.setLayoutProperty('climate', 'visibility', m === 'climate' ? 'visible' : 'none');
    const url = new URL(location.href);
    url.searchParams.set('mode', m);
    history.replaceState(null, '', url);
}
document.getElementById('mode').addEventListener('change', (e) => setMode(e.target.value));
document.getElementById('year').addEventListener('input', async (e) => {
    const y = e.target.value;
    document.getElementById('yearVal').textContent = y;
    try {
        const data = await (await fetch(PACK + '/history/' + y + '.geojson?v=2')).json();
        data.features.forEach(f => {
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
const initMode = new URLSearchParams(location.search).get('mode') || 'country';
document.getElementById('mode').value = initMode;
// delay setMode until load
map.on('load', () => setMode(initMode));
document.getElementById('search').addEventListener('input', async (e) => {
    const q = e.target.value.trim().toLowerCase();
    const box = document.getElementById('searchResults');
    box.innerHTML = '';
    if (q.length < 2)
        return;
    try {
        const rows = await (await fetch(PACK + '/places.jsonl')).then(r => r.text());
        const lines = rows.split('\n').filter(Boolean);
        const matches = [];
        for (const ln of lines) {
            const o = JSON.parse(ln);
            if (String(o.name || '').toLowerCase().includes(q))
                matches.push(o);
            if (matches.length >= 8)
                break;
        }
        matches.forEach(o => {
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
// root-word colouring + prediction box (minimal)
const rootBox = document.createElement('div');
rootBox.style.cssText = 'position:absolute;bottom:12px;left:12px;background:rgba(255,255,255,.9);padding:8px;border-radius:8px;max-width:300px;z-index:10;';
rootBox.innerHTML = '<input id="rootWord" placeholder="root word" style="width:120px"/> <button id="colourRoot">Colour by root</button><div id="pred" style="font-size:12px;margin-top:4px"></div>';
document.body.appendChild(rootBox);
document.getElementById('colourRoot').addEventListener('click', () => {
    const w = document.getElementById('rootWord').value.trim();
    if (!w)
        return;
    document.getElementById('pred').textContent = 'Colouring by root "' + w + '" (requires language word data; not yet wired)';
});
// --- WASM Lab integration ---
let wasmReady = false;
async function loadWasm() {
    if (wasmReady)
        return true;
    try {
        const GoCtor = globalThis.Go || window.Go;
    const go = new GoCtor();
        const res = await WebAssembly.instantiateStreaming(fetch('./earth2.wasm'), go.importObject);
        go.run(res.instance);
        wasmReady = true;
        return true;
    }
    catch (e) {
        console.warn('WASM load failed:', e);
        return false;
    }
}
document.getElementById('runLab').addEventListener('click', async () => {
    const ok = await loadWasm();
    if (!ok) {
        alert('WASM not available');
        return;
    }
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
    const result = window.earth2Generate(JSON.stringify(settings), seed);
    if (result.error) {
        alert(result.error);
        return;
    }
    const cdata = JSON.parse(result.countryGeoJSON);
    const ldata = JSON.parse(result.languageGeoJSON);
    cdata.features.forEach(f => { const id = (f.properties && (f.properties.id || f.properties.name)) || Math.random(); f.properties = f.properties || {}; f.properties._color = colorFor(String(id)); });
    ldata.features.forEach(f => { const id = (f.properties && f.properties.language) || Math.random(); f.properties = f.properties || {}; f.properties._color = colorFor(String(id)); });
    if (map.getSource('countries'))
        map.getSource('countries').setData(cdata);
    if (map.getSource('languages'))
        map.getSource('languages').setData(ldata);
    alert('Lab world generated: ' + result.cells + ' cells, ' + result.living + ' living languages');
});
