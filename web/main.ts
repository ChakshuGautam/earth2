window.onerror = function(msg, url, line) { const d = document.createElement("div"); d.style.cssText="position:fixed;top:0;left:0;background:red;color:white;padding:8px;z-index:9999;font-size:12px;"; d.textContent = msg + " at " + url + ":" + line; document.body.appendChild(d); };
declare const Go: any;
declare const maplibregl: any;

interface GeoFeature {
  type: string;
  properties: any;
  geometry: any;
}

interface GeoCollection {
  type: string;
  features: GeoFeature[];
}

interface Place {
  id: string;
  name: string;
  level: string;
  parent: string;
  language: string;
  centre: [number, number];
  population: number;
  urban?: boolean;
  rural?: boolean;
  founded: number;
  capital?: boolean;
}

interface WordRecord {
  language: string;
  concepts: string[];
  ancestor: string[];
  words: string[];
}

const PACK = './world';

const map: any = new maplibregl.Map({
  container: 'map',
  style: { version: 8, sources: {}, layers: [{ id: 'bg', type: 'background', paint: { 'background-color': '#a0c8f0' } }] },
  center: [0, 20],
  zoom: 1.5
});
(window as any).__map = map;

let countryData: GeoCollection | null = null;
let languageData: GeoCollection | null = null;
let climateData: GeoCollection | null = null;
let wordsByLang: Record<string, WordRecord> = {};
let changesByLang: Record<string, string[]> = {};
let currentRootIdx = 0;

function colorFor(prop: string): string {
  let h = 0;
  for (let i = 0; i < prop.length; i++) h = (h * 31 + prop.charCodeAt(i)) >>> 0;
  return `hsl(${h % 360}, 60%, 55%)`;
}

function climateColor(lat: number): string {
  const a = Math.abs(lat);
  if (a < 15) return '#2e8b57';
  if (a < 35) return '#9acd32';
  if (a < 55) return '#deb887';
  if (a < 70) return '#a9a9a9';
  return '#f0f8ff';
}

function addClimate(data: GeoCollection): GeoCollection {
  const out = JSON.parse(JSON.stringify(data));
  out.features.forEach((f: GeoFeature) => {
    let lat = 0, n = 0;
    const g = f.geometry;
    const coords = g.type === 'Polygon' ? g.coordinates[0] : (g.coordinates[0] || [])[0] || [];
    coords.forEach((c: number[]) => { lat += c[1]; n++; });
    const clat = n ? lat / n : 0;
    f.properties = f.properties || {};
    f.properties._color = climateColor(clat);
  });
  return out;
}

function colourLanguagesByRoot(rootIdx: number) {
  if (!languageData) return;
  languageData.features.forEach((f: GeoFeature) => {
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
  if (map.getSource('languages')) map.getSource('languages').setData(languageData);
}

function showPrediction(lang: string) {
  const box = document.getElementById('pred');
  if (!box) return;
  const wr = wordsByLang[lang];
  if (!wr) { box.textContent = 'No word data for ' + lang; return; }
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

function showCard(props: any) {
  const card = document.getElementById('card');
  if (!card) return;
  card.style.display = 'block';
  const keys = Object.keys(props).filter((k: string) => !k.startsWith('_'));
  card.innerHTML = '<b>' + (props.name || props.id || props.language || 'Region') + '</b><br/>' +
    keys.map((k: string) => k + ': ' + props[k]).join('<br/>');
  if (props.language) showPrediction(props.language);
}

async function initMap() {
  const _dbg = (msg: string) => { const d=document.createElement("div"); d.style.cssText="position:fixed;top:0;right:0;background:rgba(0,0,0,.7);color:#fff;padding:4px;font-size:10px;z-index:9999;"; d.textContent=msg; document.body.appendChild(d); };
  _dbg("initMap start PACK=" + PACK);
  try {
    countryData = await (await fetch(PACK + '/geometry/country.geojson?v=2')).json();
    _dbg('country fetched: ' + (countryData && countryData.features ? countryData.features.length : 'null'));
  } catch (e) {
    _dbg('FETCH FAILED: ' + (e && e.message ? e.message : e));
    throw e;
  }
  try { languageData = await (await fetch(PACK + '/history/0.geojson?v=2')).json(); } catch (e) { console.warn(e); }
  const dbg = document.createElement('div');
  dbg.style.cssText = 'position:fixed;top:0;right:0;background:rgba(0,0,0,.7);color:#fff;padding:6px;font-size:11px;z-index:9999;';
  dbg.textContent = 'countries=' + (countryData && countryData.features ? countryData.features.length : 'null') + ' langs=' + (languageData && languageData.features ? languageData.features.length : 'null');
  document.body.appendChild(dbg);
  if (countryData) {
    countryData.features.forEach((f: GeoFeature) => {
      const id = (f.properties && (f.properties.id || f.properties.name)) || Math.random();
      f.properties = f.properties || {};
      f.properties._color = colorFor(String(id));
    });
  }
  if (languageData) {
    languageData.features.forEach((f: GeoFeature) => {
      const id = (f.properties && f.properties.language) || Math.random();
      f.properties = f.properties || {};
      f.properties._color = colorFor(String(id));
    });
  }
  climateData = countryData ? addClimate(countryData) : null;

  // load words.jsonl
  try {
    const txt = await (await fetch(PACK + '/words.jsonl')).text();
    txt.split('\n').filter(Boolean).forEach((line: string) => {
      const o = JSON.parse(line) as WordRecord;
      wordsByLang[o.language] = o;
    });
  } catch (e) { console.warn(e); }
  // load changes.jsonl (collect rule ids per language)
  try {
    const txt = await (await fetch(PACK + '/changes.jsonl')).text();
    txt.split('\n').filter(Boolean).forEach((line: string) => {
      const o = JSON.parse(line);
      const lang = o.language;
      if (!lang) return;
      if (!changesByLang[lang]) changesByLang[lang] = [];
      if (o.type === 'change' && o.rule && changesByLang[lang].indexOf(o.rule) < 0) {
        changesByLang[lang].push(o.rule);
      }
    });
  } catch (e) { console.warn(e); }

  // populate root select
  const rootSelect = document.getElementById('rootSelect') as HTMLSelectElement | null;
  if (rootSelect) {
    const firstLang = Object.keys(wordsByLang)[0];
    const concepts = firstLang ? wordsByLang[firstLang].concepts : [];
    concepts.forEach((c: string, i: number) => {
      const opt = document.createElement('option');
      opt.value = String(i);
      opt.textContent = c;
      rootSelect.appendChild(opt);
    });
  }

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

  map.on('click', 'countries', (e: any) => showCard(e.features[0].properties));
  if (map.getLayer('languages')) map.on('click', 'languages', (e: any) => showCard(e.features[0].properties));
  if (map.getLayer('climate')) map.on('click', 'climate', (e: any) => showCard(e.features[0].properties));
}
initMap().then(() => { console.log('INITMAP_DONE', countryData && countryData.features && countryData.features.length); }).catch(e => { console.error('INITMAP_FAIL', e); const d=document.createElement('div'); d.style.cssText='position:fixed;top:0;right:0;background:red;color:#fff;padding:6px;font-size:11px;z-index:9999;'; d.textContent='initMap ERROR: ' + e.message; document.body.appendChild(d); });


function setMode(m: string) {
  if (map.getLayer('countries')) map.setLayoutProperty('countries', 'visibility', m === 'country' ? 'visible' : 'none');
  if (map.getLayer('languages')) map.setLayoutProperty('languages', 'visibility', m === 'language' ? 'visible' : 'none');
  if (map.getLayer('climate')) map.setLayoutProperty('climate', 'visibility', m === 'climate' ? 'visible' : 'none');
  const url = new URL(location.href);
  url.searchParams.set('mode', m);
  history.replaceState(null, '', url);
}

const modeEl = document.getElementById('mode') as HTMLSelectElement;
modeEl.addEventListener('change', (e: Event) => setMode((e.target as HTMLSelectElement).value));

const yearEl = document.getElementById('year') as HTMLInputElement;
const yearVal = document.getElementById('yearVal') as HTMLElement;
yearEl.addEventListener('input', async (e: Event) => {
  const y = (e.target as HTMLInputElement).value;
  yearVal.textContent = y;
  try {
    const data = await (await fetch(PACK + '/history/' + y + '.geojson?v=2')).json() as GeoCollection;
    data.features.forEach((f: GeoFeature) => {
      const id = (f.properties && f.properties.language) || Math.random();
      f.properties = f.properties || {};
      f.properties._color = colorFor(String(id));
    });
    if (map.getSource('languages')) map.getSource('languages').setData(data);
  } catch (err) { console.warn(err); }
});

const initMode = new URLSearchParams(location.search).get('mode') || 'country';
modeEl.value = initMode;
map.on('load', () => setMode(initMode));

// search
const searchEl = document.getElementById('search') as HTMLInputElement;
searchEl.addEventListener('input', async (e: Event) => {
  const q = (e.target as HTMLInputElement).value.trim().toLowerCase();
  const box = document.getElementById('searchResults') as HTMLElement;
  box.innerHTML = '';
  if (q.length < 2) return;
  try {
    const rows = await (await fetch(PACK + '/places.jsonl')).text();
    const lines = rows.split('\n').filter(Boolean);
    const matches: Place[] = [];
    for (const ln of lines) {
      const o = JSON.parse(ln) as Place;
      if (String(o.name || '').toLowerCase().includes(q)) matches.push(o);
      if (matches.length >= 8) break;
    }
    matches.forEach((o: Place) => {
      const div = document.createElement('div');
      div.textContent = o.name + ' (' + o.level + ')';
      div.style.cursor = 'pointer';
      div.onclick = () => { map.flyTo({ center: o.centre, zoom: 6 }); showCard(o as any); };
      box.appendChild(div);
    });
  } catch (err) { console.warn(err); }
});

// root-word colouring
const rootBox = document.createElement('div');
rootBox.style.cssText = 'position:absolute;bottom:12px;left:12px;background:rgba(255,255,255,.9);padding:8px;border-radius:8px;max-width:320px;z-index:10;';
rootBox.innerHTML = '<select id="rootSelect" style="width:140px"></select> <button id="colourRoot">Colour by root</button><div id="pred" style="font-size:12px;margin-top:4px"></div>';
document.body.appendChild(rootBox);
const colourBtn = document.getElementById('colourRoot') as HTMLButtonElement;
colourBtn.addEventListener('click', () => {
  const sel = document.getElementById('rootSelect') as HTMLSelectElement;
  currentRootIdx = parseInt(sel.value || '0');
  colourLanguagesByRoot(currentRootIdx);
  setMode('language');
  (document.getElementById('mode') as HTMLSelectElement).value = 'language';
});

// WASM Lab
let wasmReady = false;
async function loadWasm(): Promise<boolean> {
  if (wasmReady) return true;
  try {
    const GoCtor = (globalThis as any).Go || (window as any).Go;
    const go = new GoCtor();
    const res = await WebAssembly.instantiateStreaming(fetch('./earth2.wasm'), go.importObject);
    go.run(res.instance);
    wasmReady = true;
    return true;
  } catch (e) {
    console.warn('WASM load failed:', e);
    return false;
  }
}
const runLabBtn = document.getElementById('runLab') as HTMLButtonElement;
runLabBtn.addEventListener('click', async () => {
  const ok = await loadWasm();
  if (!ok) { alert('WASM not available'); return; }
  const settings = {
    cells_freq: parseInt((document.getElementById('labCells') as HTMLInputElement).value),
    settlements: parseInt((document.getElementById('labSettle') as HTMLInputElement).value),
    plates: parseInt((document.getElementById('labPlates') as HTMLInputElement).value),
    land_share: parseFloat((document.getElementById('labSea') as HTMLInputElement).value),
    origin_lon: parseFloat((document.getElementById('labOriginLon') as HTMLInputElement).value),
    origin_lat: parseFloat((document.getElementById('labOriginLat') as HTMLInputElement).value),
    change_rate: parseFloat((document.getElementById('labChange') as HTMLInputElement).value),
    contact_rate: parseFloat((document.getElementById('labContact') as HTMLInputElement).value),
  };
  const seed = (document.getElementById('labSeed') as HTMLInputElement).value;
  const gen = (window as any).earth2Generate;
  const result = gen(JSON.stringify(settings), seed);
  if (result.error) { alert(result.error); return; }
  const cdata = JSON.parse(result.countryGeoJSON) as GeoCollection;
  const ldata = JSON.parse(result.languageGeoJSON) as GeoCollection;
  cdata.features.forEach((f: GeoFeature) => {
    const id = (f.properties && (f.properties.id || f.properties.name)) || Math.random();
    f.properties = f.properties || {};
    f.properties._color = colorFor(String(id));
  });
  ldata.features.forEach((f: GeoFeature) => {
    const id = (f.properties && f.properties.language) || Math.random();
    f.properties = f.properties || {};
    f.properties._color = colorFor(String(id));
  });
  if (map.getSource('countries')) map.getSource('countries').setData(cdata);
  if (map.getSource('languages')) map.getSource('languages').setData(ldata);
  alert('Lab world generated: ' + result.cells + ' cells, ' + result.living + ' living languages');
});

(window as any).__map = map;
