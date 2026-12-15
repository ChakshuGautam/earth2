import maplibregl from 'https://esm.sh/maplibre-gl@5.0.0';

const API_BASE = (window.EARTH2_CONFIG && window.EARTH2_CONFIG.apiBase) || new URLSearchParams(location.search).get('api') || '';

const map = new maplibregl.Map({
  container: 'map',
  style: {
    version: 8,
    sources: {},
    layers: [{ id: 'bg', type: 'background', paint: { 'background-color': '#a0c8f0' } }]
  },
  center: [0, 20],
  zoom: 1.5
});

async function loadPackWorld() {
  // try local pack
  try {
    const r = await fetch('./world/geometry/country.geojson');
    if (r.ok) return './world';
  } catch (e) {}
  return null;
}

async function addLayer(url, id, colorProp) {
  const data = await (await fetch(url)).json();
  if (map.getSource(id)) return;
  map.addSource(id, { type: 'geojson', data });
  map.addLayer({ id, type: 'fill', source: id, paint: { 'fill-color': ['coalesce', ['get', colorProp], '#cccccc'], 'fill-opacity': 0.6, 'fill-outline-color': '#333' } });
}

map.on('load', async () => {
  const base = await loadPackWorld();
  if (base) {
    await addLayer(base + '/geometry/country.geojson', 'countries', null);
  }
});

document.getElementById('mode').addEventListener('change', async (e) => {
  // placeholder: re-render not implemented in minimal build
});

document.getElementById('atlas').addEventListener('click', () => {
  document.getElementById('labControls').style.display = 'none';
});
document.getElementById('lab').addEventListener('click', () => {
  document.getElementById('labControls').style.display = 'block';
});
document.getElementById('runLab').addEventListener('click', async () => {
  if (!API_BASE) { alert('Set ?api= or EARTH2_CONFIG.apiBase to an API server'); return; }
  const params = new URLSearchParams({
    seed: document.getElementById('seed').value,
  });
  alert('Lab run would call ' + API_BASE + ' (WASM not bundled in this minimal build)');
});
