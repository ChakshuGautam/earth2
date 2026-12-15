const API_BASE = (window.EARTH2_CONFIG && window.EARTH2_CONFIG.apiBase) || new URLSearchParams(location.search).get('api') || '';
const PACK = './world';

const map = new maplibregl.Map({
  container: 'map',
  style: { version: 8, sources: {}, layers: [{ id: 'bg', type: 'background', paint: { 'background-color': '#a0c8f0' } }] },
  center: [0, 20],
  zoom: 1.5
});

let countryData = null;
let languageData = null;

function colorFor(prop) {
  // simple hash to color
  let h = 0;
  for (let i = 0; i < prop.length; i++) h = (h * 31 + prop.charCodeAt(i)) >>> 0;
  const hue = h % 360;
  return `hsl(${hue}, 60%, 55%)`;
}

map.on('load', async () => {
  try {
    countryData = await (await fetch(PACK + '/geometry/country.geojson')).json();
    languageData = await (await fetch(PACK + '/geometry/language_tmp.geojson')).json().catch(() => null);
  } catch (e) { console.warn(e); }
  // language geojson not precomputed as single file; fetch from history present (0? no). Use countries as fallback colour.
  // Try history/0.geojson for language regions? history is language areas by year. Use latest? Use 0.
  try {
    if (!languageData) languageData = await (await fetch(PACK + '/history/0.geojson')).json();
  } catch (e) { console.warn(e); }

  // colour country features
  if (countryData) {
    countryData.features.forEach(f => {
      const id = (f.properties && f.properties.id) || (f.properties && f.properties.name) || Math.random().toString();
      f.properties = f.properties || {};
      f.properties._color = colorFor(String(id));
    });
  }
  if (languageData) {
    languageData.features.forEach(f => {
      const id = (f.properties && f.properties.language) || Math.random().toString();
      f.properties = f.properties || {};
      f.properties._color = colorFor(String(id));
    });
  }

  map.addSource('countries', { type: 'geojson', data: countryData });
  map.addLayer({ id: 'countries', type: 'fill', source: 'countries',
    paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity': 0.6, 'fill-outline-color': '#333' } });

  if (languageData) {
    map.addSource('languages', { type: 'geojson', data: languageData });
    map.addLayer({ id: 'languages', type: 'fill', source: 'languages',
      paint: { 'fill-color': ['coalesce', ['get', '_color'], '#cccccc'], 'fill-opacity: 0.6'.replace(': ', ':'), 'fill-opacity': 0.6, 'fill-outline-color': '#333' },
      layout: { visibility: 'none' } });
  }

  // tap card
  map.on('click', 'countries', (e) => showCard(e.features[0].properties));
  if (map.getLayer('languages')) map.on('click', 'languages', (e) => showCard(e.features[0].properties));
});

function showCard(props) {
  const card = document.getElementById('card');
  card.style.display = 'block';
  card.innerHTML = '<b>' + (props.name || props.id || props.language || 'Place') + '</b><br/>' +
    Object.keys(props).filter(k => !k.startsWith('_')).map(k => k + ': ' + props[k]).join('<br/>');
}

document.getElementById('mode').addEventListener('change', (e) => {
  const m = e.target.value;
  if (m === 'country') {
    map.setLayoutProperty('countries', 'visibility', 'visible');
    if (map.getLayer('languages')) map.setLayoutProperty('languages', 'visibility', 'none');
  } else {
    map.setLayoutProperty('countries', 'visibility', 'none');
    if (map.getLayer('languages')) map.setLayoutProperty('languages', 'visibility', 'visible');
  }
  const url = new URL(location.href);
  url.searchParams.set('mode', m);
  history.replaceState(null, '', url);
});

// URL state
const initMode = new URLSearchParams(location.search).get('mode') || 'country';
document.getElementById('mode').value = initMode;
document.getElementById('mode').dispatchEvent(new Event('change'));

// search
document.getElementById('search').addEventListener('input', async (e) => {
  const q = e.target.value.trim().toLowerCase();
  const box = document.getElementById('searchResults');
  box.innerHTML = '';
  if (q.length < 2) return;
  try {
    const rows = await (await fetch(PACK + '/places.jsonl')).then(r => r.text());
    const lines = rows.split('\n').filter(Boolean);
    const matches = [];
    for (const ln of lines) {
      const o = JSON.parse(ln);
      if (String(o.name || '').toLowerCase().includes(q)) matches.push(o);
      if (matches.length >= 8) break;
    }
    matches.forEach(o => {
      const div = document.createElement('div');
      div.textContent = o.name + ' (' + o.level + ')';
      div.style.cursor = 'pointer';
      div.onclick = () => { map.flyTo({ center: o.centre, zoom: 6 }); showCard(o); };
      box.appendChild(div);
    });
  } catch (err) { console.warn(err); }
});

// --- WASM Lab integration ---
let wasmReady = false;
async function loadWasm() {
  if (wasmReady) return true;
  try {
    const go = new Go();
    const res = await WebAssembly.instantiateStreaming(fetch('./earth2.wasm'), go.importObject);
    go.run(res.instance);
    wasmReady = true;
    return true;
  } catch (e) {
    console.warn('WASM load failed:', e);
    return false;
  }
}

document.getElementById('runLab').addEventListener('click', async () => {
  const ok = await loadWasm();
  if (!ok) { alert('WASM not available'); return; }
  const settings = {
    cells_freq: parseInt(document.getElementById('labCells').value),
    settlements: parseInt(document.getElementById('labSettle').value),
    change_rate: parseFloat(document.getElementById('labChange').value),
    contact_rate: parseFloat(document.getElementById('labContact').value),
  };
  const seed = document.getElementById('labSeed').value;
  const result = window.earth2Generate(JSON.stringify(settings), seed);
  if (result.error) { alert(result.error); return; }
  // replace layers with WASM output
  const cdata = JSON.parse(result.countryGeoJSON);
  const ldata = JSON.parse(result.languageGeoJSON);
  cdata.features.forEach(f => { const id = (f.properties && (f.properties.id || f.properties.name)) || Math.random(); f.properties = f.properties || {}; f.properties._color = colorFor(String(id)); });
  ldata.features.forEach(f => { const id = (f.properties && f.properties.language) || Math.random(); f.properties = f.properties || {}; f.properties._color = colorFor(String(id)); });
  if (map.getSource('countries')) map.getSource('countries').setData(cdata);
  if (map.getSource('languages')) map.getSource('languages').setData(ldata);
  alert('Lab world generated: ' + result.cells + ' cells, ' + result.living + ' living languages');
});
