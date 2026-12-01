// Quotes dashboard front end. Market data and the portfolio come from the Go
// quotes.Service through the bindings Wails generates in ../bindings.
import { Service } from "../bindings/github.com/jnb666/quotes";

const REFRESH_MS = 60_000;
const RANGES = ["1d", "5d", "1mo", "3mo", "6mo", "1y", "5y"];
const SVG_NS = "http://www.w3.org/2000/svg";

const state = {
  quotes: [],       // results from Service.Quotes
  selected: null,   // selected symbol
  range: "1mo",
  view: "chart",    // "chart" or "table"
};

const $ = (sel) => document.querySelector(sel);

function fmtNum(v, digits = 2) {
  return v.toLocaleString(undefined, { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

function fmtSigned(v, digits = 2) {
  return (v > 0 ? "+" : "") + fmtNum(v, digits);
}

function fmtBig(v) {
  if (!v) return "–";
  return v.toLocaleString(undefined, { notation: "compact", maximumFractionDigits: 2 });
}

function dirClass(v) {
  return v > 0 ? "up" : v < 0 ? "down" : "";
}

// ---- ticker list ----

async function loadQuotes() {
  try {
    state.quotes = await Service.Quotes();
    $("#updated").textContent = "Updated " + new Date().toLocaleTimeString();
  } catch (err) {
    $("#updated").textContent = "Update failed: " + err.message;
    return;
  }
  renderList();
  syncSelection();
}

// syncSelection keeps the details pane pointing at a ticker that is still in
// the list, falling back to the first one (or hiding the pane if there are none).
function syncSelection() {
  if (state.quotes.some((r) => r.symbol === state.selected)) {
    renderDetailsHead();
  } else if (state.quotes.length) {
    select(state.quotes[0].symbol);
  } else {
    state.selected = null;
    lastDrawn = null;
    historySeq++;
    $("#details").hidden = true;
  }
}

// addTicker adds the highlighted suggestion if there is one, otherwise the
// text typed in the input as a symbol.
async function addTicker(ev) {
  ev.preventDefault();
  const input = $("#add-symbol");
  const button = $("#add-form button");
  const errBox = $("#add-error");
  const active = suggest.items[suggest.active];
  const symbol = active ? active.symbol : input.value.trim();
  if (!symbol) return;
  hideSuggestions();
  errBox.hidden = true;
  button.disabled = true;
  try {
    const result = await Service.Add(symbol);
    state.quotes.push(result);
    input.value = "";
    renderList();
    select(result.symbol);
  } catch (err) {
    errBox.textContent = err.message;
    errBox.hidden = false;
  } finally {
    button.disabled = false;
    input.focus();
  }
}

// ---- symbol search autocomplete ----

const suggest = {
  items: [],    // current SearchResults
  active: -1,   // index of highlighted item, -1 for none
  timer: null,
  seq: 0,       // sequence number of the latest search request
};

function onSearchInput() {
  clearTimeout(suggest.timer);
  const q = $("#add-symbol").value.trim();
  if (!q) {
    hideSuggestions();
    return;
  }
  suggest.timer = setTimeout(() => runSearch(q), 250);
}

async function runSearch(q) {
  const seq = ++suggest.seq;
  let results;
  try {
    results = await Service.Search(q);
  } catch {
    results = null; // search is a convenience; the user can still type a symbol
  }
  // Ignore stale responses and ones that arrive after the input was cleared.
  if (seq !== suggest.seq || $("#add-symbol").value.trim() !== q) return;
  showSuggestions(results);
}

function showSuggestions(results) {
  suggest.items = results || [];
  suggest.active = -1;
  const list = $("#suggestions");
  list.replaceChildren();
  if (results === null || !results.length) {
    const li = document.createElement("li");
    li.className = "none";
    li.textContent = results === null ? "Search unavailable" : "No matches";
    list.append(li);
  }
  const held = new Set(state.quotes.map((r) => r.symbol));
  suggest.items.forEach((r, i) => {
    const li = document.createElement("li");
    li.id = "suggestion-" + i;
    li.setAttribute("role", "option");
    const sym = document.createElement("span");
    sym.className = "sym";
    sym.textContent = r.symbol;
    const nm = document.createElement("span");
    nm.className = "nm";
    nm.textContent = r.name;
    const meta = document.createElement("span");
    meta.className = "meta";
    meta.textContent = [r.type, r.exchange, held.has(r.symbol) ? "in list" : ""].filter(Boolean).join(" · ");
    li.append(sym, nm, meta);
    // mousedown rather than click so the input doesn't lose focus first.
    li.addEventListener("mousedown", (ev) => {
      ev.preventDefault();
      suggest.active = i;
      $("#add-form").requestSubmit();
    });
    list.append(li);
  });
  list.hidden = false;
  $("#add-symbol").setAttribute("aria-expanded", "true");
}

function hideSuggestions() {
  clearTimeout(suggest.timer);
  suggest.seq++;
  suggest.items = [];
  suggest.active = -1;
  $("#suggestions").hidden = true;
  $("#add-symbol").setAttribute("aria-expanded", "false");
  $("#add-symbol").removeAttribute("aria-activedescendant");
}

function setActive(i) {
  suggest.active = i;
  for (const li of document.querySelectorAll("#suggestions li[role=option]")) {
    li.classList.toggle("active", li.id === "suggestion-" + i);
  }
  const input = $("#add-symbol");
  if (i >= 0) input.setAttribute("aria-activedescendant", "suggestion-" + i);
  else input.removeAttribute("aria-activedescendant");
}

function onSearchKey(ev) {
  const n = suggest.items.length;
  if (ev.key === "Escape") {
    hideSuggestions();
  } else if (ev.key === "ArrowDown" && n) {
    ev.preventDefault();
    setActive((suggest.active + 1) % n);
  } else if (ev.key === "ArrowUp" && n) {
    ev.preventDefault();
    setActive(suggest.active <= 0 ? n - 1 : suggest.active - 1);
  }
}

async function removeTicker(symbol) {
  try {
    await Service.Remove(symbol);
  } catch (err) {
    $("#updated").textContent = `Failed to remove ${symbol}: ${err.message}`;
    return;
  }
  state.quotes = state.quotes.filter((r) => r.symbol !== symbol);
  renderList();
  syncSelection();
}

function renderList() {
  const tbody = $("#tickers tbody");
  tbody.replaceChildren();
  $("#empty").hidden = state.quotes.length > 0;
  for (const r of state.quotes) {
    const tr = document.createElement("tr");
    tr.dataset.symbol = r.symbol;
    tr.classList.toggle("selected", r.symbol === state.selected);
    const cells = r.quote
      ? [
          [r.symbol, ""],
          [r.quote.name, "name"],
          [fmtNum(r.quote.price), "num"],
          [fmtSigned(r.quote.change), "num " + dirClass(r.quote.change)],
          [fmtSigned(r.quote.changePct) + "%", "num " + dirClass(r.quote.change)],
        ]
      : [[r.symbol, ""], [r.error, "error"], ["", ""], ["", ""], ["", ""]];
    for (const [text, cls] of cells) {
      const td = document.createElement("td");
      td.textContent = text;
      td.className = cls;
      if (cls === "name") td.title = text;
      tr.append(td);
    }
    const td = document.createElement("td");
    td.className = "remove";
    const btn = document.createElement("button");
    btn.textContent = "×";
    btn.title = btn.ariaLabel = `Remove ${r.symbol}`;
    btn.addEventListener("click", (ev) => {
      ev.stopPropagation();
      removeTicker(r.symbol);
    });
    td.append(btn);
    tr.append(td);
    tr.addEventListener("click", () => select(r.symbol));
    tbody.append(tr);
  }
}

// ---- details pane ----

function select(symbol) {
  state.selected = symbol;
  for (const tr of document.querySelectorAll("#tickers tbody tr")) {
    tr.classList.toggle("selected", tr.dataset.symbol === symbol);
  }
  $("#details").hidden = false;
  renderDetailsHead();
  loadHistory();
}

function renderDetailsHead() {
  const r = state.quotes.find((r) => r.symbol === state.selected);
  const q = r && r.quote;
  if (!q) {
    $("#d-name").textContent = state.selected || "";
    $("#d-sub").textContent = r ? r.error : "";
    $("#d-price").textContent = "";
    $("#d-change").textContent = "";
    $("#d-stats").replaceChildren();
    return;
  }
  $("#d-name").textContent = q.name;
  $("#d-sub").textContent = [q.symbol, q.exchange, q.currency, q.marketState].filter(Boolean).join(" · ");
  $("#d-price").textContent = fmtNum(q.price);
  const ch = $("#d-change");
  ch.textContent = `${fmtSigned(q.change)} (${fmtSigned(q.changePct)}%)`;
  ch.className = dirClass(q.change);

  const stats = [
    ["Previous close", fmtNum(q.prevClose)],
    ["Open", q.open ? fmtNum(q.open) : "–"],
    ["Day low", q.dayLow ? fmtNum(q.dayLow) : "–"],
    ["Day high", q.dayHigh ? fmtNum(q.dayHigh) : "–"],
    ["Volume", fmtBig(q.volume)],
  ];
  if (q.marketCap) stats.push(["Market cap", fmtBig(q.marketCap)]);
  stats.push(["Last trade", new Date(q.time).toLocaleString()]);
  const dl = $("#d-stats");
  dl.replaceChildren();
  for (const [k, v] of stats) {
    const div = document.createElement("div");
    const dt = document.createElement("dt");
    const dd = document.createElement("dd");
    dt.textContent = k;
    dd.textContent = v;
    div.append(dt, dd);
    dl.append(div);
  }
}

function renderRangeButtons() {
  const box = $("#ranges");
  for (const r of RANGES) {
    const b = document.createElement("button");
    b.textContent = r;
    b.dataset.range = r;
    b.addEventListener("click", () => {
      state.range = r;
      updateRangeButtons();
      loadHistory();
    });
    box.append(b);
  }
  updateRangeButtons();
}

function updateRangeButtons() {
  for (const b of document.querySelectorAll("#ranges button")) {
    b.classList.toggle("active", b.dataset.range === state.range);
  }
}

function setView(view) {
  state.view = view;
  for (const b of document.querySelectorAll("#views button")) {
    b.classList.toggle("active", b.dataset.view === view);
  }
  $("#chart").hidden = view !== "chart";
  $("#ohlc").hidden = view !== "table";
  $("#csv-actions").hidden = view !== "table";
  if (view !== "chart") lastDrawn = null;
  if (state.selected) loadHistory();
}

let historySeq = 0;

// loadHistory fetches prices for the selected ticker and range and shows
// them in the current view: the chart, or the table of daily prices.
async function loadHistory() {
  const seq = ++historySeq;
  const { selected: symbol, range, view } = state;
  const show = view === "table" ? tableMessage : chartMessage;
  show("Loading…");
  try {
    const prices = await (view === "table" ? Service.Daily(symbol, range) : Service.History(symbol, range));
    if (seq !== historySeq) return; // a newer request superseded this one
    if (view === "table") drawTable(prices || []);
    else drawChart(prices || [], range);
  } catch (err) {
    if (seq === historySeq) show("Failed to load prices: " + err.message);
  }
}

// ---- daily price table ----

// exportCSV writes the daily prices for the selected ticker and range to a
// CSV file: opened in the default app for CSV files if open is true, otherwise
// saved where the user picks in a native save dialog.
async function exportCSV(open) {
  const buttons = document.querySelectorAll("#csv-actions button");
  for (const b of buttons) b.disabled = true;
  try {
    const path = await (open ? Service.OpenCSV : Service.SaveCSV)(state.selected, state.range);
    if (path) $("#updated").textContent = (open ? "Opened " : "Saved ") + path;
  } catch (err) {
    $("#updated").textContent = (open ? "Open" : "Save") + " failed: " + err.message;
  } finally {
    for (const b of buttons) b.disabled = false;
  }
}

function tableMessage(text) {
  const div = document.createElement("div");
  div.className = "msg";
  div.textContent = text;
  $("#ohlc").replaceChildren(div);
}

function drawTable(prices) {
  if (!prices.length) {
    tableMessage("No price data");
    return;
  }
  const table = document.createElement("table");
  const head = table.createTHead().insertRow();
  for (const [text, cls] of [["Date", ""], ["Open", "num"], ["High", "num"], ["Low", "num"], ["Close", "num"], ["Change", "num"], ["Volume", "num"]]) {
    const th = document.createElement("th");
    th.textContent = text;
    th.className = cls;
    head.append(th);
  }
  const tbody = table.createTBody();
  // Newest first; the change is from the previous day's close.
  for (let i = prices.length - 1; i >= 0; i--) {
    const p = prices[i];
    const change = i > 0 ? p.close - prices[i - 1].close : null;
    const tr = tbody.insertRow();
    const cells = [
      [new Date(p.time).toLocaleDateString(), ""],
      [fmtNum(p.open), "num"],
      [fmtNum(p.high), "num"],
      [fmtNum(p.low), "num"],
      [fmtNum(p.close), "num"],
      [change === null ? "" : fmtSigned(change), "num " + dirClass(change)],
      [p.volume ? fmtBig(p.volume) : "–", "num"],
    ];
    for (const [text, cls] of cells) {
      const td = tr.insertCell();
      td.textContent = text;
      td.className = cls;
    }
  }
  $("#ohlc").replaceChildren(table);
}

// ---- chart ----

function chartMessage(text) {
  const div = document.createElement("div");
  div.className = "msg";
  div.textContent = text;
  $("#chart").replaceChildren(div);
}

function svgEl(name, attrs = {}) {
  const el = document.createElementNS(SVG_NS, name);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
}

// niceTicks returns about n round-numbered ticks covering [lo, hi].
function niceTicks(lo, hi, n) {
  const span = hi - lo || Math.abs(hi) || 1;
  const raw = span / n;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw);
  const ticks = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step) ticks.push(v);
  return ticks;
}

function fmtTime(t, range) {
  const d = new Date(t);
  if (range === "1d") return d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  if (range === "5d") return d.toLocaleDateString(undefined, { weekday: "short", day: "numeric" });
  if (range === "5y") return d.toLocaleDateString(undefined, { month: "short", year: "numeric" });
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

function drawChart(prices, range) {
  const box = $("#chart");
  if (!prices.length) {
    chartMessage("No price data");
    return;
  }
  const W = box.clientWidth, H = box.clientHeight;
  const pad = { l: 8, r: 64, t: 8, b: 24 };
  const closes = prices.map((p) => p.close);
  let lo = Math.min(...closes), hi = Math.max(...closes);
  const margin = (hi - lo) * 0.05 || hi * 0.01;
  lo -= margin;
  hi += margin;

  // Points are evenly spaced by index so market closures don't leave gaps.
  const x = (i) => pad.l + (prices.length === 1 ? 0 : (i / (prices.length - 1)) * (W - pad.l - pad.r));
  const y = (v) => pad.t + ((hi - v) / (hi - lo)) * (H - pad.t - pad.b);

  const up = closes[closes.length - 1] >= closes[0];
  const color = getComputedStyle(document.documentElement).getPropertyValue(up ? "--up" : "--down");

  const svg = svgEl("svg", { viewBox: `0 0 ${W} ${H}` });

  for (const v of niceTicks(lo, hi, 5)) {
    svg.append(svgEl("line", { class: "grid", x1: pad.l, x2: W - pad.r, y1: y(v), y2: y(v) }));
    const label = svgEl("text", { class: "axis", x: W - pad.r + 6, y: y(v) + 4 });
    label.textContent = fmtNum(v, v >= 1000 ? 0 : 2);
    svg.append(label);
  }

  const nLabels = Math.max(2, Math.floor((W - pad.l - pad.r) / 90));
  const stepIdx = Math.max(1, Math.round((prices.length - 1) / (nLabels - 1)));
  for (let i = 0; i < prices.length; i += stepIdx) {
    const label = svgEl("text", {
      class: "axis",
      x: x(i),
      y: H - 6,
      "text-anchor": i === 0 ? "start" : "middle",
    });
    label.textContent = fmtTime(prices[i].time, range);
    svg.append(label);
  }

  const pts = prices.map((p, i) => `${x(i).toFixed(1)},${y(p.close).toFixed(1)}`);
  const base = H - pad.b;
  svg.append(svgEl("path", {
    class: "area",
    fill: color,
    d: `M${x(0)},${base} L${pts.join(" L")} L${x(prices.length - 1)},${base} Z`,
  }));
  svg.append(svgEl("path", { class: "line", stroke: color, d: "M" + pts.join(" L") }));

  const cursor = svgEl("line", { class: "cursor", y1: pad.t, y2: base, visibility: "hidden" });
  const dot = svgEl("circle", { r: 4, fill: color, visibility: "hidden" });
  svg.append(cursor, dot);

  const tip = document.createElement("div");
  tip.id = "tooltip";
  tip.hidden = true;

  svg.addEventListener("mousemove", (ev) => {
    const rect = svg.getBoundingClientRect();
    const mx = ((ev.clientX - rect.left) / rect.width) * W;
    const frac = (mx - pad.l) / (W - pad.l - pad.r);
    const i = Math.min(prices.length - 1, Math.max(0, Math.round(frac * (prices.length - 1))));
    const p = prices[i];
    for (const el of [cursor, dot]) el.setAttribute("visibility", "visible");
    cursor.setAttribute("x1", x(i));
    cursor.setAttribute("x2", x(i));
    dot.setAttribute("cx", x(i));
    dot.setAttribute("cy", y(p.close));
    const when = range === "1d" || range === "5d" ? new Date(p.time).toLocaleString() : new Date(p.time).toLocaleDateString();
    tip.textContent = `${when}  ${fmtNum(p.close)}`;
    tip.hidden = false;
    const left = (x(i) / W) * rect.width;
    tip.style.left = Math.min(left + 10, rect.width - tip.offsetWidth) + "px";
    tip.style.top = "4px";
  });
  svg.addEventListener("mouseleave", () => {
    for (const el of [cursor, dot]) el.setAttribute("visibility", "hidden");
    tip.hidden = true;
  });

  box.replaceChildren(svg, tip);
  box.dataset.range = range;
  lastDrawn = { prices, range };
}

let lastDrawn = null;
let resizeTimer;
window.addEventListener("resize", () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => lastDrawn && drawChart(lastDrawn.prices, lastDrawn.range), 150);
});

// ---- theme ----

// applyTheme sets the colour theme: "light" or "dark", or "system" to follow
// the system preference. The chart is redrawn as its colours come from CSS.
function applyTheme(theme) {
  if (theme === "light" || theme === "dark") document.documentElement.dataset.theme = theme;
  else delete document.documentElement.dataset.theme;
  $("#theme").value = theme;
  if (lastDrawn) drawChart(lastDrawn.prices, lastDrawn.range);
}

async function loadTheme() {
  try {
    applyTheme(await Service.Theme());
  } catch (err) {
    console.error("load theme:", err);
  }
}

async function changeTheme() {
  const theme = $("#theme").value;
  applyTheme(theme);
  try {
    await Service.SetTheme(theme);
  } catch (err) {
    $("#updated").textContent = "Failed to save theme: " + err.message;
  }
}

// ---- start ----

$("#add-form").addEventListener("submit", addTicker);
$("#add-symbol").addEventListener("input", onSearchInput);
$("#add-symbol").addEventListener("keydown", onSearchKey);
$("#add-symbol").addEventListener("blur", hideSuggestions);
$("#csv-open").addEventListener("click", () => exportCSV(true));
$("#csv-save").addEventListener("click", () => exportCSV(false));
$("#d-remove").addEventListener("click", () => state.selected && removeTicker(state.selected));
$("#theme").addEventListener("change", changeTheme);
loadTheme();
renderRangeButtons();
for (const b of document.querySelectorAll("#views button")) {
  b.addEventListener("click", () => setView(b.dataset.view));
}
setView(state.view);
loadQuotes();
setInterval(loadQuotes, REFRESH_MS);
