"use strict";
/* Declic — éditeur de raccourcis. JavaScript sans dépendance. */

const SECRET = document.querySelector('meta[name="declic-secret"]').content;
const $ = (sel, root = document) => root.querySelector(sel);

const S = {
  tab: "launcher",
  data: null,          // état renvoyé par /api/state
  selected: null,      // identifiant du raccourci affiché
  lastReport: {},      // id → dernier rapport d'exécution
  saveTimer: null,
  pending: null,       // raccourci en attente d'enregistrement
  pollTimer: null,
  focusedField: null,  // champ texte qui recevra les variables
};

const COLORS = ["#FF3B30", "#FF9500", "#FFCC00", "#34C759", "#00C7BE", "#30B0C7", "#007AFF", "#5856D6", "#AF52DE", "#FF2D55", "#A2845E", "#8E8E93", "#1C1C1E"];
const CAT_COLORS = {
  "Logique": "#5856D6", "Applis": "#007AFF", "Fichiers": "#30B0C7", "Images et captures": "#AF52DE",
  "Presse-papier et texte": "#FF9500", "Listes et données": "#A2845E", "Système": "#8E8E93",
  "Interaction": "#FF2D55", "Web et téléphone": "#34C759", "Téléphone": "#0A84C6", "PDF et documents": "#FF3B30", "Raccourcis": "#5856D6",
};
// Variables intégrées : leur nom s'écrit dans la langue de l'interface (le
// moteur comprend les deux : {{résultat}} = {{result}}).
const VAR_EN = { "résultat": "result", "entrée": "input", "presse-papier": "clipboard", "heure": "time", "élément": "item", "indice": "index", "état": "state" };
const varName = (n) => (window.I18N && I18N.lang !== "fr" && VAR_EN[n]) || n;
const BUILTIN_VARS = [["Résultat", "résultat"], ["Entrée du raccourci", "entrée"], ["Presse-papier", "presse-papier"], ["Date", "date"], ["Date (aaaa-mm-jj)", "date-iso"], ["Heure", "heure"], ["Jour", "jour"], ["Appli active", "appli-active"], ["Titre de la fenêtre", "titre-fenêtre"], ["Wi-Fi", "wifi"], ["Batterie", "batterie"], ["Musique en cours", "musique"], ["Utilisateur", "utilisateur"]].map(([l, n]) => [l, varName(n)]);
const LOOP_VARS = [["Élément", "élément"], ["Indice", "indice"]].map(([l, n]) => [l, varName(n)]);
const BLOCK_START = { if: "endif", repeat: "endrepeat", repeat_each: "endrepeat", repeat_while: "endrepeat", menu: "endmenu", state_switch: "endstate", try: "endtry" };
const BLOCK_END = new Set(["endif", "endrepeat", "endmenu", "endstate", "endtry"]);
const BLOCK_MID = new Set(["else", "menu_case", "state_case", "catch"]);
const MARKER_LABEL = { else: "Sinon", endif: "Fin si", endrepeat: "Fin de la répétition", endmenu: "Fin du menu", endstate: "Fin de « Selon l'état »", catch: "En cas d'échec", endtry: "Fin de l'essai" };

// Profondeur d'imbrication de chaque étape (pour l'indentation).
function stepDepths(actions) {
  let d = 0;
  return actions.map((a) => {
    if (BLOCK_END.has(a.type)) { d = Math.max(0, d - 1); return d; }
    if (BLOCK_MID.has(a.type)) return Math.max(0, d - 1);
    const cur = d;
    if (BLOCK_START[a.type]) d++;
    return cur;
  });
}

// Indice de fin du bloc qui commence en i (ou i lui-même).
function blockEnd(actions, i) {
  if (!BLOCK_START[actions[i].type]) return i;
  let depth = 0;
  for (let j = i; j < actions.length; j++) {
    if (BLOCK_START[actions[j].type]) depth++;
    else if (BLOCK_END.has(actions[j].type)) { depth--; if (depth === 0) return j; }
  }
  return actions.length - 1;
}

// Fin d'une branche (Sinon, Choix) : jusqu'au prochain marqueur du même niveau.
function branchEnd(actions, i) {
  let depth = 0;
  for (let j = i + 1; j < actions.length; j++) {
    const t = actions[j].type;
    if (BLOCK_START[t]) depth++;
    else if (BLOCK_END.has(t)) { if (depth === 0) return j - 1; depth--; }
    else if (BLOCK_MID.has(t) && depth === 0) return j - 1;
  }
  return actions.length - 1;
}

// Bloc « Menu » qui contient l'étape i.
function enclosingStart(actions, i) {
  let depth = 0;
  for (let k = i - 1; k >= 0; k--) {
    const t = actions[k].type;
    if (BLOCK_END.has(t)) depth++;
    else if (BLOCK_START[t]) { if (depth === 0) return k; depth--; }
  }
  return -1;
}

// ---------------------------------------------------------------- utilitaires

function h(tag, attrs = {}, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k === "class") el.className = v;
    else if (k === "text") el.textContent = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "style" && typeof v === "object") {
      for (const [p, val] of Object.entries(v)) {
        if (p.startsWith("--")) el.style.setProperty(p, val);
        else el.style[p] = val;
      }
    }
    else if (v === true) el.setAttribute(k, "");
    else el.setAttribute(k, v);
  }
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

async function api(method, path, body) {
  const opt = { method, headers: { "X-Declic-Secret": SECRET } };
  if (body !== undefined) {
    opt.headers["Content-Type"] = "application/json";
    opt.body = JSON.stringify(body);
  }
  let res;
  try {
    // Une lecture sans réponse est abandonnée : six suffisent à bloquer la page.
    const stop = method === "GET" && window.AbortController ? new AbortController() : null;
    const timer = stop && setTimeout(() => stop.abort(), 30000);
    if (stop) opt.signal = stop.signal;
    try { res = await fetch(path, opt); } finally { clearTimeout(timer); }
  } catch (e) {
    throw new Error("Declic ne répond plus. Relancer l'application.");
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `Erreur ${res.status}`);
  return data;
}

let toastTimer;
function toast(msg, isError = false, action = null) {
  const t = $("#toast");
  t.replaceChildren(h("span", {}, msg));
  if (action) t.append(h("button", { class: "btn small", onclick: () => { t.hidden = true; action.run(); } }, action.label));
  t.className = "toast" + (isError ? " error" : "");
  t.hidden = false;
  if (isError && window.MascotRoam) MascotRoam.event("error");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.hidden = true), action ? 8000 : isError ? 6000 : 3200);
}

function setSaveState(text, isError = false) {
  const el = $("#saveState");
  el.textContent = text;
  el.classList.toggle("error", isError);
}

function glyphChar(key) {
  const g = S.data.glyphs.find((x) => x.key === key);
  return g ? String.fromCharCode(parseInt(g.code, 16)) : null;
}

function glyphEl(sc) {
  if (sc.image) return h("img", { class: "glyph img", src: "/img/" + encodeURIComponent(sc.image), alt: "", draggable: "false",
    onerror: (e) => e.target.replaceWith(glyphEl({ ...sc, image: "" })) }); // image absente (raccourci importé…)
  if ((sc.glyph || "").startsWith("t:")) return h("span", { class: "glyph text", "aria-hidden": "true", translate: "no" }, sc.glyph.slice(2));
  const ch = sc.glyph !== "letter" ? glyphChar(sc.glyph) : null;
  if (ch) return h("span", { class: "glyph", "aria-hidden": "true" }, ch);
  const letter = (sc.name.trim()[0] || "D").toUpperCase();
  return h("span", { class: "glyph letter", "aria-hidden": "true" }, letter);
}

function current() {
  return S.data.shortcuts.find((s) => s.id === S.selected) || null;
}

function def(type) {
  return S.data.catalog.find((d) => d.type === type);
}

function fieldValue(action, f) {
  return action.params[f.key] !== undefined ? action.params[f.key] : (f.default || "");
}

function optionLabel(f, value) {
  const o = (f.options || []).find((o) => o.value === value);
  return o ? o.label : value;
}

function summarize(action) {
  const d = def(action.type);
  if (!d) return "";
  return t(d.summary || "").replace(/\{(\w+)\}/g, (_, k) => {
    if (k === "shortcut") {
      const sc = S.data.shortcuts.find((s) => s.id === action.params.shortcut);
      return sc ? sc.name : "…";
    }
    const f = d.fields.find((x) => x.key === k);
    if (!f) return "";
    const v = fieldValue(action, f);
    if (f.kind === "buttonstate") { const o = stateOptions(current() || {}, true).find(([x]) => x === v); return o ? o[1] : v; }
    return f.kind === "select" ? optionLabel(f, v) : v.replace(/\s+/g, " ");
  }).trim();
}

// -------------------------------------------------------------- chargement

async function load(keepSelection = true) {
  S.data = await api("GET", "/api/state");
  if (!keepSelection || !current()) S.selected = S.data.shortcuts[0]?.id || null;
  render();
  refreshFaces();
}

function render() {
  renderLibrary();
  renderEditor();
  if (S.tab === "bridge") renderBridge();
  if (S.tab === "settings") renderSettings();
  if (S.tab === "launcher") renderLauncher();
  renderNavStatus();
  applyModules();
  const banner = $("#banner");
  banner.textContent = S.data.exeWarning || "";
  banner.hidden = !S.data.exeWarning;
}

// -------------------------------------------------------------- bibliothèque

let dragId = null;

function renderLibrary() {
  const box = $("#keys");
  const q = $("#search").value.trim().toLowerCase();
  box.replaceChildren();
  renderLibFilters();
  const keep = libFilterFn();
  const list = S.data.shortcuts.filter((s) => (!q || s.name.toLowerCase().includes(q)) && keep(s));
  if (!list.length) {
    box.append(h("p", { class: "empty-lib" }, q || S.libFilter ? null : mascot({ size: 44, mood: "sleep" }),
      q || S.libFilter ? "Aucun raccourci ne correspond." : "Aucun raccourci pour l'instant. « Nouveau » crée le premier."));
    return;
  }
  for (const sc of list) {
    const badges = [];
    if (sc.remote) badges.push(h("span", { title: "Accessible depuis le téléphone" }, ""));
    if (sc.hotkey) badges.push(h("span", { title: sc.hotkey }, ""));
    if ((sc.triggers || []).some((t) => !t.disabled)) badges.push(h("span", { title: "Automatisation active" }, "\uE823"));
    const key = h("button", {
      class: "key", style: { "--c": sc.color }, "aria-current": sc.id === S.selected ? "true" : "false",
      draggable: q || S.libFilter ? "false" : "true", "data-id": sc.id, title: "Modifier — double-clic pour exécuter",
      onclick: () => select(sc.id),
      ondblclick: () => runShortcut(sc.id),
      ondragstart: (e) => { dragId = sc.id; e.currentTarget.classList.add("dragging"); e.dataTransfer.effectAllowed = "move"; },
      ondragend: (e) => { e.currentTarget.classList.remove("dragging"); box.querySelectorAll(".drop-before").forEach((x) => x.classList.remove("drop-before")); },
      ondragover: (e) => { if (dragId && dragId !== sc.id) { e.preventDefault(); e.currentTarget.classList.add("drop-before"); } },
      ondragleave: (e) => e.currentTarget.classList.remove("drop-before"),
      ondrop: (e) => { e.preventDefault(); reorder(dragId, sc.id); },
    }, glyphEl(faceFor(sc)), h("span", { class: "name" }, sc.name), badges.length ? h("span", { class: "badges" }, badges) : null);
    if (sc.states) key.style.setProperty("--c", faceFor(sc).color);
    box.append(key);
  }
}

async function reorder(movedId, beforeId) {
  const ids = S.data.shortcuts.map((s) => s.id).filter((id) => id !== movedId);
  ids.splice(ids.indexOf(beforeId), 0, movedId);
  S.data.shortcuts.sort((a, b) => ids.indexOf(a.id) - ids.indexOf(b.id));
  renderLibrary();
  try { await api("POST", "/api/order", ids); } catch (e) { toast(e.message, true); }
}

async function select(id) {
  await flushSave();
  S.selected = id;
  renderLibrary();
  renderEditor();
}

async function createShortcut() {
  await flushSave();
  try {
    const color = COLORS[Math.floor(Math.random() * 10)];
    const sc = await api("POST", "/api/shortcuts", { name: "Nouveau raccourci", glyph: "bolt", color, actions: [] });
    S.data.shortcuts.push(sc);
    S.selected = sc.id;
    switchTab("shortcuts");
    render();
    const t = $(".title-input");
    t?.focus();
    t?.select();
  } catch (e) { toast(e.message, true); }
}

// -------------------------------------------------------------- enregistrement

function changed(sc, rerenderList = false) {
  S.pending = sc;
  setSaveState("Modifications…");
  clearTimeout(S.saveTimer);
  S.saveTimer = setTimeout(flushSave, 500);
  if (rerenderList) renderLibrary();
}

async function flushSave() {
  clearTimeout(S.saveTimer);
  const sc = S.pending;
  if (!sc) return true;
  S.pending = null;
  try {
    const saved = await api("PUT", "/api/shortcuts/" + sc.id, sc);
    const i = S.data.shortcuts.findIndex((s) => s.id === sc.id);
    if (i >= 0) S.data.shortcuts[i].installed = saved.installed;
    setSaveState("Enregistré");
    if (sc.hotkey !== undefined) refreshHotkeyErrors();
    return true;
  } catch (e) {
    setSaveState(e.message, true);
    return false;
  }
}

async function refreshHotkeyErrors() {
  setTimeout(async () => {
    try {
      const st = await api("GET", "/api/state");
      S.data.hotkeyErrors = st.hotkeyErrors;
      const w = $("#hotkeyWarn");
      const sc = current();
      if (w && sc) w.textContent = st.hotkeyErrors[sc.id] || "";
    } catch (_) {}
  }, 400);
}

// -------------------------------------------------------------- éditeur

function renderEditor() {
  const pane = $("#editor");
  const sc = current();
  pane.replaceChildren();
  if (!sc) {
    pane.append(h("div", { class: "editor-inner" },
      h("h1", { class: "title-input", style: { border: 0 } }, "Aucun raccourci sélectionné"),
      h("p", { class: "help" }, "Choisir une touche à gauche ou créer un nouveau raccourci.")));
    return;
  }
  const inner = h("div", { class: "editor-inner" });

  // En-tête : touche, nom, boutons
  const bigKey = h("button", {
    class: "key", style: { "--c": sc.color }, title: "Changer l'icône et la couleur",
    onclick: () => openIconPicker(sc),
  }, glyphEl(sc));
  const title = h("input", {
    type: "text", class: "title-input", value: sc.name, "aria-label": "Nom du raccourci", maxlength: "80",
    oninput: (e) => { sc.name = e.target.value; changed(sc, true); if (sc.glyph === "letter") bigKey.replaceChildren(glyphEl(sc)); },
  });
  const installed = (sc.installed || []).length > 0;
  inner.append(h("div", { class: "head" }, bigKey, h("div", { class: "head-main" }, title,
    h("div", { class: "head-actions" },
      runButton(sc.id),
      sc.actions.length ? h("button", { class: "btn", title: "Dérouler le raccourci sans rien faire pour de vrai", onclick: () => dryRun(sc.id) }, "Essayer à blanc") : null,
      h("button", { class: "btn", onclick: () => openInstall(sc) }, h("span", { class: "ico" }, ""), installed ? "Icône Windows créée" : "Créer l'icône Windows"),
      h("button", { class: "btn", onclick: () => duplicate(sc) }, "Dupliquer"),
      h("button", { class: "btn", title: "Créer un fichier .declic à partager", onclick: async () => {
        await flushSave();
        try { await api("POST", `/api/shortcuts/${sc.id}/export`); toast("Fichier .declic créé dans Téléchargements."); } catch (e) { toast(e.message, true); }
      } }, "Partager"),
      h("button", { class: "btn danger", onclick: () => removeShortcut(sc) }, "Supprimer"),
    ))));

  // Options
  const hk = hotkeyInput(sc.hotkey || "", true, (v) => { sc.hotkey = v; changed(sc, true); });
  inner.append(h("div", { class: "options" },
    toggle("Dans le menu de l'icône Declic", sc.inTray, (v) => { sc.inTray = v; changed(sc); }),
    toggle("Dans le menu du texte sélectionné", sc.selMenu, (v) => { sc.selMenu = v; changed(sc); }),
    moduleOn("phone") || sc.remote ? toggle("Accessible depuis le téléphone", sc.remote, (v) => { sc.remote = v; changed(sc, true); }) : null,
    h("span", { class: "hotkey" }, h("span", { class: "help" }, "Raccourci clavier"), hk),
    h("span", { class: "warn", id: "hotkeyWarn" }, S.data.hotkeyErrors?.[sc.id] || ""),
    pagesInput(sc),
  ));

  inner.append(...editorExtraSections(sc));

  // Étapes
  const active = sc.actions.filter((a) => !a.disabled).length;
  inner.append(h("div", { class: "steps-title" },
    h("h2", {}, "Étapes"),
    h("span", {}, sc.actions.length ? `${active} active${active > 1 ? "s" : ""} sur ${sc.actions.length}` : "")));
  const ol = h("ol", { class: "steps" });
  const depths = stepDepths(sc.actions);
  let n = 0;
  sc.actions.forEach((a, i) => {
    const marker = BLOCK_END.has(a.type) || BLOCK_MID.has(a.type);
    ol.append(stepCard(sc, a, i, depths[i], marker ? null : ++n));
  });
  inner.append(ol);
  if (!sc.actions.length) inner.append(h("p", { class: "help", style: { margin: "0 0 12px 48px" } }, "Aucune étape pour l'instant. Un raccourci enchaîne ses étapes de haut en bas, chacune pouvant utiliser le résultat de la précédente."));
  inner.append(h("button", { class: "btn add-step", onclick: () => openCatalog(sc, sc.actions.length) }, h("span", { class: "ico" }, "\uE710"), "Ajouter une étape"),
    h("button", { class: "btn ghost add-step", title: "Faire une fois à la main : les clics, les touches et les applis deviennent des étapes", onclick: () => recordGestures(sc) }, h("span", { class: "ico" }, "\uE7C8"), "Enregistrer mes gestes"));

  // Dernière exécution
  const rep = S.lastReport[sc.id];
  if (rep) inner.append(runReport(rep));
  pane.append(inner);
}

function toggle(label, value, onchange) {
  return h("label", { class: "switch" },
    h("input", { type: "checkbox", checked: !!value, onchange: (e) => onchange(e.target.checked) }), label);
}

// Saisie d'une combinaison de touches au clavier. Les lettres suivent la
// disposition du clavier active au moment de la frappe (AZERTY, QWERTY,
// QWERTZ…, y compris après un changement par Win + Espace) : la touche
// marquée A donne « a », comme Windows la comprend.
let KEY_LAYOUT = null;
function refreshKeyLayout() {
  try { navigator.keyboard && navigator.keyboard.getLayoutMap && navigator.keyboard.getLayoutMap().then((m) => { KEY_LAYOUT = m; }, () => {}); } catch (_) {}
}
refreshKeyLayout();

function keyChar(e) {
  // 1. La lettre réellement produite par cette frappe : suit la disposition active.
  if (e.key && e.key.length === 1 && /^[a-z]$/i.test(e.key)) return e.key.toLowerCase();
  // 2. Alt Gr ou un symbole : ce que porte la touche dans la disposition active.
  const fromLayout = KEY_LAYOUT && KEY_LAYOUT.get(e.code);
  if (fromLayout) return String(fromLayout).toLowerCase();
  if (e.key && e.key.length === 1 && !(e.ctrlKey && e.altKey)) return e.key.toLowerCase();
  return "";
}

function keyName(e) {
  const c = e.code;
  if (/^Numpad\d$/.test(c)) return "numpad" + c.slice(6);
  if (/^F\d{1,2}$/.test(c)) return c.toLowerCase();
  if (/^Digit\d$/.test(c)) return c.slice(5); // rangée du haut : chiffres sous Windows, même en AZERTY
  const ch = keyChar(e);
  if (/^[a-z]$/.test(ch)) return ch;
  const chars = { ",": "comma", "-": "minus", "=": "plus", "+": "plus" };
  if (chars[ch]) return chars[ch];
  if (/^Key[A-Z]$/.test(c)) return c.slice(3).toLowerCase();
  const map = { Space: "space", Enter: "enter", Escape: "esc", Tab: "tab", Backspace: "backspace", Delete: "delete", Insert: "insert",
    Home: "home", End: "end", PageUp: "pageup", PageDown: "pagedown", ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down",
    PrintScreen: "printscreen", Pause: "pause", Equal: "plus", Minus: "minus", Comma: "comma", Period: "period",
    MediaPlayPause: "playpause", MediaTrackNext: "next", MediaTrackPrevious: "prev", AudioVolumeMute: "mute" };
  return map[c] || null;
}

function hotkeyInput(value, requireModifier, onchange) {
  const pretty = (v) => v ? v.split("+").map((p) => ({ ctrl: "Ctrl", shift: t("Maj"), alt: "Alt", win: "Win", space: t("Espace") }[p] || p.toUpperCase())).join(" + ") : "";
  const input = h("input", { type: "text", readonly: true, value: pretty(value), placeholder: "Cliquer puis taper", "aria-label": "Combinaison de touches" });
  let listening = false;
  input.addEventListener("focus", () => { refreshKeyLayout(); listening = true; input.classList.add("listening"); input.placeholder = "Taper la combinaison…"; });
  input.addEventListener("blur", () => { listening = false; input.classList.remove("listening"); input.placeholder = "Cliquer puis taper"; });
  input.addEventListener("keydown", (e) => {
    if (!listening) return;
    if (e.key === "Tab") return;
    e.preventDefault();
    if ((e.key === "Backspace" || e.key === "Delete") && !e.ctrlKey && !e.altKey && !e.shiftKey && !e.metaKey) {
      input.value = ""; onchange(""); return;
    }
    if (["Control", "Shift", "Alt", "Meta", "AltGraph"].includes(e.key)) refreshKeyLayout(); // disposition changée depuis le focus
    const k = keyName(e);
    if (!k) return; // modificateur seul : on attend la touche principale
    const mods = [];
    if (e.ctrlKey) mods.push("ctrl");
    if (e.altKey) mods.push("alt");
    if (e.shiftKey) mods.push("shift");
    if (e.metaKey) mods.push("win");
    const fnKey = /^f(1[3-9]|2[0-4])$/.test(k);
    if (requireModifier && !mods.some((m) => m !== "shift") && !fnKey) {
      toast("Ajouter Ctrl, Alt ou Win pour ne pas gêner la frappe normale.");
      return;
    }
    const combo = [...mods, k].join("+");
    input.value = pretty(combo);
    onchange(combo);
    input.blur();
  });
  const clear = h("button", { class: "icon-btn", title: "Effacer", "aria-label": "Effacer la combinaison", onclick: () => { input.value = ""; onchange(""); } }, "");
  return h("span", { class: "hotkey" }, input, clear);
}

function stepCard(sc, a, i, depth = 0, number = null) {
  const d = def(a.type);
  const isEnd = BLOCK_END.has(a.type);
  const isMid = BLOCK_MID.has(a.type);
  const isStart = !!BLOCK_START[a.type];
  const li = h("li", { class: "step" + (a.disabled ? " disabled" : "") + (a._collapsed ? " collapsed" : "") + (isEnd || isMid ? " marker" : "") + (isStart ? " block" : ""), style: { "--depth": depth } });
  li.append(h("span", { class: "num", "aria-hidden": "true" }, number === null ? "" : number));
  const remove = () => removeStep(sc, i);
  const plus = h("button", { class: "icon-btn", title: "Ajouter une étape ici", "aria-label": "Ajouter une étape après celle-ci", onclick: () => openCatalog(sc, (isStart ? blockEnd(sc.actions, i) : i) + 1) }, "");
  if (!d) {
    li.append(h("div", { class: "card" }, h("div", { class: "step-head" }, h("strong", {}, "Action inconnue : " + a.type),
      h("div", { class: "step-tools" }, h("button", { class: "icon-btn danger", title: "Supprimer", onclick: remove }, "")))));
    return li;
  }
  if (isEnd || a.type === "else" || a.type === "catch") {
    const other = a.type === "else" ? "Retirer « Sinon » et ses étapes" : "Retirer « En cas d'échec » et ses étapes";
    const tools = h("div", { class: "step-tools" }, isMid ? h("button", { class: "icon-btn danger", title: other, "aria-label": other, onclick: remove }, "") : null, plus);
    li.append(h("div", { class: "marker-row" }, h("span", { class: "marker-label" }, MARKER_LABEL[a.type]), tools));
    return li;
  }
  if (a.type === "state_case") {
    const sel = h("select", { "aria-label": "État", onchange: (e) => { a.params.label = e.target.value; changed(sc); } },
      stateOptions(sc, false).map(([v, l]) => h("option", { value: v, selected: v === a.params.label }, l)));
    if (!stateOptions(sc, false).some(([v]) => v === a.params.label)) sel.prepend(h("option", { value: a.params.label || "", selected: true }, a.params.label || "—"));
    li.append(h("div", { class: "marker-row" }, h("span", { class: "marker-label" }, "Quand l'état est"), sel,
      h("div", { class: "step-tools" }, h("button", { class: "icon-btn danger", title: "Retirer cet état et ses étapes", "aria-label": "Retirer cet état", onclick: remove }, ""), plus)));
    return li;
  }
  if (a.type === "menu_case") {
    const input = h("input", { type: "text", value: a.params.label || "", "aria-label": "Intitulé du choix", placeholder: "Intitulé du choix",
      oninput: (e) => { a.params.label = e.target.value; changed(sc); } });
    li.append(h("div", { class: "marker-row" }, h("span", { class: "marker-label" }, "Choix"), input,
      h("div", { class: "step-tools" }, h("button", { class: "icon-btn danger", title: "Retirer ce choix et ses étapes", "aria-label": "Retirer ce choix", onclick: remove }, ""), plus)));
    return li;
  }
  const summary = h("span", { class: "summary" }, summarize(a));
  const end = blockEnd(sc.actions, i);
  const tools = h("div", { class: "step-tools" },
    h("button", { class: "icon-btn", title: "Monter", "aria-label": "Monter l'étape", disabled: i === 0, onclick: () => moveStep(sc, i, -1) }, ""),
    h("button", { class: "icon-btn", title: "Descendre", "aria-label": "Descendre l'étape", disabled: end >= sc.actions.length - 1, onclick: () => moveStep(sc, i, 1) }, ""),
    h("button", { class: "icon-btn", title: a.disabled ? "Réactiver" : (isStart ? "Désactiver le bloc" : "Désactiver"), "aria-label": a.disabled ? "Réactiver l'étape" : "Désactiver l'étape",
      onclick: () => { a.disabled = !a.disabled; changed(sc); renderEditor(); } }, a.disabled ? "" : ""),
    h("button", { class: "icon-btn", title: "Plier / déplier", "aria-label": "Plier l'étape", onclick: () => { a._collapsed = !a._collapsed; li.classList.toggle("collapsed"); } }, ""),
    plus,
    h("button", { class: "icon-btn danger", title: isStart ? "Supprimer le bloc entier" : "Supprimer", "aria-label": "Supprimer l'étape", onclick: remove }, ""),
  );
  const head = h("div", { class: "step-head" },
    h("span", { class: "ico-badge", style: { background: catColor(d.category) } }, glyphChar(d.glyph) || ""),
    h("strong", {}, d.name), summary, tools);

  const fields = h("div", { class: "step-fields" });
  const refresh = () => (summary.textContent = summarize(a));
  // Ordre du catalogue ; les petits champs consécutifs partagent une ligne.
  let row = null;
  for (const f of d.fields) {
    if (["select", "bool", "number"].includes(f.kind)) {
      if (!row) { row = h("div", { class: "row" }); fields.append(row); }
      row.append(fieldEl(sc, a, f, refresh));
    } else {
      row = null;
      fields.append(fieldEl(sc, a, f, refresh));
    }
  }
  if (a.type === "menu") {
    fields.append(h("div", {}, h("button", { class: "btn small", onclick: () => {
      const count = sc.actions.slice(i, end).filter((x) => x.type === "menu_case").length;
      sc.actions.splice(end, 0, { type: "menu_case", params: { label: "Choix " + (count + 1) } });
      changed(sc); renderEditor();
    } }, h("span", { class: "ico" }, ""), "Ajouter un choix")));
  }
  if (d.produces) {
    fields.append(h("div", { class: "saveas" },
      h("span", {}, "Garder le résultat dans la variable"),
      h("input", { type: "text", value: a.params.saveAs || "", placeholder: "facultatif", "aria-label": "Nom de variable",
        oninput: (e) => { a.params.saveAs = e.target.value.trim(); changed(sc); } })));
  }
  if (!isEnd && !isMid && a.type !== "comment" && a.type !== "stop") {
    // Une étape qui peut échouer sans gravité (appli déjà fermée, pas de réseau…).
    fields.append(h("label", { class: "onerror" },
      h("input", { type: "checkbox", checked: a.onError === "continue", onchange: (e) => { if (e.target.checked) a.onError = "continue"; else delete a.onError; changed(sc); renderEditor(); } }),
      h("span", {}, "Continuer même si cette étape échoue"),
      a.onError === "continue" ? h("small", { class: "help" }, "Le message d'erreur est dans {{erreur}} (vide si tout va bien).") : null));
  }
  if (d.description) fields.append(h("p", { class: "help" }, d.description));
  li.append(h("div", { class: "card" }, head, fields));
  return li;
}

// Déplace une étape (ou un bloc entier) d'un cran.
function moveStep(sc, i, dir) {
  const acts = sc.actions;
  const e = blockEnd(acts, i);
  if (dir < 0) {
    if (i === 0) return;
    const prev = acts.splice(i - 1, 1)[0];
    acts.splice(e, 0, prev);
  } else {
    if (e >= acts.length - 1) return;
    const next = acts.splice(e + 1, 1)[0];
    acts.splice(i, 0, next);
  }
  changed(sc);
  renderEditor();
}

function removeStep(sc, i) {
  const acts = sc.actions;
  const a = acts[i];
  let e = i;
  if (BLOCK_START[a.type]) e = blockEnd(acts, i);
  else if (BLOCK_MID.has(a.type)) e = branchEnd(acts, i);
  if (a.type === "menu_case") {
    const start = enclosingStart(acts, i);
    const end = start >= 0 ? blockEnd(acts, start) : i;
    const cases = acts.slice(start + 1, end).filter((x) => x.type === "menu_case").length;
    if (cases <= 1) { toast("Un menu doit garder au moins un choix."); return; }
  }
  const inner = e - i - (BLOCK_START[a.type] ? 1 : 0);
  if (inner > 0 && !confirm(BLOCK_START[a.type] ? "Supprimer ce bloc et les étapes qu'il contient ?" : "Retirer cette partie et ses étapes ?")) return;
  acts.splice(i, e - i + 1);
  changed(sc);
  renderEditor();
}

// Pages du lanceur où figure ce raccourci (cliquer pour ajouter ou retirer).
function pagesInput(sc) {
  const pg = S.data.config.launcherPages || [];
  if (!pg.length) return null;
  const wrap = h("span", { class: "hotkey page-chips" }, h("span", { class: "help" }, "Pages de l'accueil"));
  const chips = h("span", { class: "chips" });
  const draw = () => chips.replaceChildren(...(S.data.config.launcherPages || []).map((p) => {
    const on = p.items.includes(sc.id);
    return h("button", { "aria-pressed": String(on), title: on ? `Retirer de « ${p.name} »` : `Ajouter à « ${p.name} »`, onclick: async () => {
      await refreshPages(); // une page a pu être créée sur le téléphone entre-temps
      const list = (S.data.config.launcherPages || []).map((x) => (x.id === p.id ? { ...x, items: on ? x.items.filter((i) => i !== sc.id) : [...x.items, sc.id] } : x));
      if (await saveConfig({ launcherPages: list })) draw();
    } }, (on ? "✓ " : "+ ") + p.name);
  }));
  draw();
  wrap.append(chips);
  return wrap;
}

// Menu clic droit de l'Explorateur.
const MENU_TYPES = [["", "Non"], ["images", "Images (JPEG, PNG, HEIC…)"], ["pdf", "PDF"], ["text", "Fichiers texte (TXT, CSV, JSON…)"], ["docs", "Documents (PDF, Word, Excel…)"], ["video", "Vidéos"], ["audio", "Audio"], ["all", "Tous les fichiers"], ["folders", "Dossiers"], ["custom", "Extensions précises…"]];
function fileMenuSection(sc) {
  const m = sc.menu || null;
  const known = MENU_TYPES.some(([v]) => v && m && v === m.types);
  const kind = !m ? "" : known ? m.types : "custom";
  const custom = h("input", { type: "text", value: kind === "custom" ? m.types : "", placeholder: "jpg, png, webp", style: { width: "200px" }, hidden: kind !== "custom",
    oninput: (e) => { sc.menu = { ...(sc.menu || {}), types: e.target.value }; changed(sc, true); } });
  const sel = h("select", { "aria-label": "Afficher dans le clic droit", onchange: (e) => {
    const v = e.target.value;
    if (!v) sc.menu = null;
    else sc.menu = { ...(sc.menu || {}), types: v === "custom" ? custom.value : v };
    changed(sc, true);
    renderEditor();
  } }, MENU_TYPES.map(([v, l]) => h("option", { value: v, selected: v === kind }, l)));
  const body = [h("span", { class: "hotkey" }, h("span", { class: "help" }, "Clic droit sur"), sel), custom];
  if (m) {
    body.push(
      toggle("Plusieurs fichiers sélectionnés : un seul lancement avec la liste (sinon un lancement par fichier)", !!m.batch, (v) => { sc.menu = { ...sc.menu, batch: v }; changed(sc, true); }),
      h("p", { class: "help" }, "Le ou les fichiers cliqués arrivent dans ", h("code", {}, "{{entrée}}"), " (un chemin par ligne). ",
        S.data.classicMenu ? "" : S.data.store ? "Sous Windows 11, l'entrée est dans « Afficher plus d'options » (ou Maj + clic droit)." : "Sous Windows 11, l'entrée est dans « Afficher plus d'options » (ou Maj + clic droit) ; Réglages › « Menu clic droit complet » l'affiche directement."));
  }
  return h("div", { class: "options file-menu" }, h("span", { class: "ico", "aria-hidden": "true", style: { fontFamily: "var(--icons)", color: "var(--muted)" } }, "\uE8B7"), ...body);
}

function groupsInput(sc) {
  const all = [...new Set(S.data.shortcuts.flatMap((x) => x.groups || []))];
  const id = "groups-" + sc.id;
  return h("label", { class: "hotkey" }, h("span", { class: "help" }, "Groupes"),
    h("input", { type: "text", list: id, value: (sc.groups || []).join(", "), placeholder: "Travail, Maison…", style: { width: "220px" },
      oninput: (e) => { sc.groups = e.target.value.split(",").map((g) => g.trim()).filter(Boolean); changed(sc); } }),
    h("datalist", { id }, all.map((g) => h("option", { value: g }))));
}

function fieldEl(sc, a, f, refresh) {
  const value = fieldValue(a, f);
  const set = (v) => { a.params[f.key] = v; changed(sc); refresh(); };
  let control;
  switch (f.kind) {
    case "select":
      control = h("select", { onchange: (e) => set(e.target.value) },
        f.options.map((o) => h("option", { value: o.value, selected: o.value === value }, o.label)));
      break;
    case "bool":
      return h("label", { class: "switch" }, h("input", { type: "checkbox", checked: value === "true", onchange: (e) => set(String(e.target.checked)) }), f.label);
    case "number":
      control = h("input", { type: "number", value, step: "any", min: "0", oninput: (e) => set(e.target.value) });
      break;
    case "keys":
      control = hotkeyInput(value, false, set);
      break;
    case "buttonstate": {
      const optsList = stateOptions(sc, a.type === "state_set");
      control = h("select", { onchange: (e) => set(e.target.value) }, optsList.map(([v, l]) => h("option", { value: v, selected: v === value }, l)));
      break;
    }
    case "shortcut":
      control = h("select", { onchange: (e) => set(e.target.value) },
        h("option", { value: "" }, "Choisir…"),
        S.data.shortcuts.filter((s) => s.id !== sc.id).map((s) => h("option", { value: s.id, selected: s.id === value }, s.name)));
      break;
    case "scene":
      return sceneField(sc, a, f, value, set);
    case "textarea":
      control = h("textarea", { placeholder: f.placeholder || "", class: a.type === "run" ? "" : "prose", oninput: (e) => set(e.target.value) });
      control.value = value;
      break;
    default:
      control = h("input", { type: "text", value, placeholder: f.placeholder || "", oninput: (e) => set(e.target.value) });
  }
  if (f.template && (control.tagName === "INPUT" || control.tagName === "TEXTAREA")) {
    // Le champ lui-même : « control » est ensuite enveloppé (bouton Choisir…),
    // la barre Insérer doit viser le champ, pas son conteneur.
    const field = control;
    field.addEventListener("focus", () => showVarbar(field, sc, a));
    field.addEventListener("blur", () => setTimeout(hideVarbarIfIdle, 150));
  }
  const sugg = f.suggest ? suggestList(control, a.type.split(".")[0], f.suggest) : null;
  if (f.pick && (control.tagName === "INPUT" || control.tagName === "TEXTAREA")) {
    const input = control;
    const pickBtn = h("button", { type: "button", class: "btn small pick-btn", title: "Choisir avec la recherche", onclick: (e) => {
      e.preventDefault();
      openPicker(f.pick, (v) => {
        // Liste « un par ligne » : on ajoute ; sinon on remplace.
        const multi = input.tagName === "TEXTAREA" && /par ligne/.test(f.label);
        const comma = /,/.test(f.placeholder || "") && f.pick === "process"; // « chrome, OneDrive »
        const cur = input.value.trim();
        const add = cur && !/^\{\{[^}]+\}\}$/.test(cur);
        input.value = multi && add ? cur + "\n" + v : comma && add ? cur.replace(/,\s*$/, "") + ", " + v : v;
        set(input.value);
        input.dispatchEvent(new Event("input"));
      });
    } }, h("span", { class: "ico", "aria-hidden": "true" }, "\uE721"), "Choisir…");
    // « Parcourir… » : l'Explorateur de Windows (seulement dans la fenêtre Declic).
    const browseBtn = window.declicPickPath ? h("button", { type: "button", class: "btn small pick-btn", title: "Choisir dans l'Explorateur de Windows", onclick: async (e) => {
      e.preventDefault();
      let v = "";
      try { v = await window.declicPickPath(f.pick === "folder" ? "folder" : f.pick === "file" ? "file" : f.pick); } catch (_) {}
      if (!v) return;
      if (f.pick === "process") v = v.split(/[\\/]/).pop().replace(/\.(lnk|url)$/i, "");
      const multi = input.tagName === "TEXTAREA" && /par ligne/.test(f.label);
      const comma = /,/.test(f.placeholder || "") && f.pick === "process";
      const cur = input.value.trim();
      const add = cur && !/^\{\{[^}]+\}\}$/.test(cur);
      input.value = multi && add ? cur + "\n" + v : comma && add ? cur.replace(/,\s*$/, "") + ", " + v : v;
      set(input.value);
      input.dispatchEvent(new Event("input"));
    } }, h("span", { class: "ico", "aria-hidden": "true" }, "\uE838"), "Parcourir…") : null;
    // Un long chemin devient lisible : « C:\…\Word.lnk » → « Word ».
    const hint = h("small", { class: "pick-hint muted", translate: "no" });
    const showHint = () => {
      const parts = input.value.split(f.pick === "process" ? /[,;\n]/ : /\n/).map((x) => x.trim().replace(/^"|"$/g, "")).filter(Boolean);
      let any = false;
      const names = parts.map((v) => {
        if (/\{\{/.test(v) || !/[\\/]/.test(v)) return v;
        any = true;
        const n = v.split(/[\\/]/).pop();
        return f.pick === "app" || f.pick === "process" ? n.replace(/\.(lnk|exe|url)$/i, "") : n;
      });
      hint.textContent = any ? "→ " + names.join(", ") : "";
      hint.hidden = !any;
    };
    input.addEventListener("input", showHint);
    showHint();
    control = h("div", { class: "pick-wrap" }, input, pickBtn, browseBtn);
    control = h("div", {}, control, hint);
  }
  return h("label", { class: "field" }, h("span", {}, f.label), control, sugg, f.help ? h("p", { class: "help" }, f.help) : null);
}

// Nom d'une scène de bureau, ce qu'elle contient, et la photo à prendre.
function sceneField(sc, a, f, value, set) {
  const id = "scenes-" + Math.random().toString(36).slice(2);
  const dl = h("datalist", { id }), info = h("p", { class: "help" });
  const input = h("input", { type: "text", value, list: id, placeholder: f.placeholder || "", oninput: (e) => { set(e.target.value); show(); } });
  let scenes = [];
  const show = () => {
    const s = scenes.find((x) => x.name.trim().toLowerCase() === input.value.trim().toLowerCase());
    info.replaceChildren(s ? h("span", {}, h("span", {}, "Enregistrée le"), " ", new Date(s.at).toLocaleString(undefined, { dateStyle: "short", timeStyle: "short" }), " : ", h("span", { translate: "no" }, s.apps.join(", ") || "—"))
      : h("span", {}, "Pas encore enregistrée : disposer les fenêtres, puis « Enregistrer le bureau »."));
  };
  const load = async () => { try { scenes = await api("GET", "/api/scenes"); dl.replaceChildren(...scenes.map((x) => h("option", { value: x.name }))); show(); } catch (e) { info.textContent = e.message; } };
  load();
  const snap = h("button", { type: "button", class: "btn small pick-btn", onclick: async (e) => {
    e.preventDefault();
    try {
      await api("POST", "/api/scenes", { name: input.value });
      toast("Bureau enregistré : applis, places et son.");
      load();
    } catch (er) { toast(er.message, true); }
  } }, "Enregistrer le bureau");
  return h("div", { class: "field" }, h("span", {}, f.label), h("div", { class: "pick-wrap" }, input, dl, a.params.op === "save" ? null : snap), info);
}

// -------------------------------------------------------------- variables

function showVarbar(control, sc, action) {
  S.focusedField = control;
  const bar = $("#varbar");
  const idx = sc.actions.indexOf(action);
  const named = [];
  sc.actions.slice(0, idx).forEach((a) => { if (a.params.saveAs && !named.includes(a.params.saveAs)) named.push(a.params.saveAs); });
  const inLoop = (() => {
    let k = idx;
    while ((k = enclosingStart(sc.actions, k)) >= 0) { if (sc.actions[k].type.startsWith("repeat")) return true; }
    return false;
  })();
  sc.actions.slice(0, idx).forEach((a) => { if (a.type === "set_var" || a.type === "append_var") { const n = (a.params.name || "").trim(); if (n && !named.includes(n)) named.push(n); } });
  bar.replaceChildren(h("span", {}, "Insérer"),
    ...[...BUILTIN_VARS, ...(inLoop ? LOOP_VARS : []), ...named.map((n) => [n, n]), ...(sc.states ? [["État du bouton", varName("état")]] : []), ...pluginVarChips()].map(([label, name]) =>
      h("button", { class: "chip", type: "button", onmousedown: (e) => { e.preventDefault(); insertVar(name); } }, label)));
  bar.hidden = false;
}

function hideVarbarIfIdle() {
  const el = document.activeElement;
  if (el !== S.focusedField) $("#varbar").hidden = true;
}

function insertVar(name) {
  const c = S.focusedField;
  if (!c || typeof c.value !== "string") return;
  const token = `{{${name}}}`;
  const s = c.selectionStart ?? c.value.length, e = c.selectionEnd ?? c.value.length;
  c.value = c.value.slice(0, s) + token + c.value.slice(e);
  c.setSelectionRange(s + token.length, s + token.length);
  c.dispatchEvent(new Event("input"));
}

// -------------------------------------------------------------- exécution

// Le bouton « Exécuter » devient « Arrêter » quand le raccourci dure.
const longRuns = new Set();

function runButton(id) {
  const stop = longRuns.has(id);
  return h("button", { class: "btn primary", "data-run": id, onclick: () => (longRuns.has(id) ? stopRun(id) : runShortcut(id)) },
    h("span", { class: "ico" }, stop ? "\uE71A" : "\uE768"), stop ? "Arrêter" : "Exécuter");
}

function paintRunButton(id) {
  const b = document.querySelector(`[data-run="${id}"]`);
  if (b) b.replaceWith(runButton(id));
}

async function stopRun(id) {
  try { await api("POST", `/api/shortcuts/${id}/stop`); } catch (e) { toast(e.message, true); }
}

// L'issue d'une exécution, en quelques mots.
function runOutcome(r) {
  if (!r.ok) return "Échec";
  return r.cancelled ? "Arrêté" : r.stopped ? "Arrêté par une condition" : "";
}

async function runShortcut(id) {
  if (longRuns.has(id)) return;
  await flushSave();
  const sc = S.data.shortcuts.find((s) => s.id === id);
  const key = document.querySelector(`.key[data-id="${id}"]`);
  key?.classList.add("pressed");
  setTimeout(() => key?.classList.remove("pressed"), 160);
  setSaveState("Exécution…");
  const slow = setTimeout(() => { longRuns.add(id); paintRunButton(id); }, 700);
  const over = () => { clearTimeout(slow); if (longRuns.delete(id)) paintRunButton(id); };
  try {
    const rep = await api("POST", `/api/shortcuts/${id}/run`, {});
    over();
    S.lastReport[id] = rep;
    setSaveState(runOutcome(rep) || `Terminé en ${rep.durationMs} ms`, !rep.ok);
    if (rep.ok && !rep.stopped) mascotPlay("click");
    if (!rep.ok) toast(`${sc?.name || "Raccourci"} : ${rep.error}`, true);
    if (id === S.selected) renderEditor();
  } catch (e) { over(); setSaveState(e.message, true); }
}

// Enregistrer les gestes : ils s'ajoutent à la fin du raccourci.
async function recordGestures(sc) {
  const go = await new Promise((done) => openDialog(h("div", { class: "dlg" }, h("h2", {}, "Enregistrer mes gestes"),
    h("p", {}, "Faire la suite d'actions une fois, normalement. Une pastille en haut de l'écran rappelle que l'enregistrement tourne ; un clic dessus l'arrête."),
    h("ul", { class: "help" },
      h("li", {}, "Les boutons sont retenus par leur nom, les applis par leur programme : le raccourci marche même si les fenêtres ont bougé."),
      h("li", {}, "Les mots de passe ne sont jamais enregistrés, ni ce qui est tapé dans un terminal ou un champ inconnu. Une note le signale."),
      h("li", {}, "Rien n'est écouté en dehors de l'enregistrement, et rien ne quitte ce PC.")),
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: () => { closeDialog(); done(false); } }, "Annuler"),
      h("button", { class: "btn primary", onclick: () => { closeDialog(); done(true); } }, "Commencer")))));
  if (!go) return;
  await flushSave();
  try { await api("POST", "/api/gestures/start", { into: sc.id }); } catch (e) { toast(e.message, true); return; }
  toast("Enregistrement en cours : tout arrêter avec la pastille en haut de l'écran.");
  const before = sc.actions.length;
  for (;;) {
    await new Promise((r) => setTimeout(r, 700));
    let st;
    try { st = await api("GET", "/api/gestures"); } catch (_) { return; }
    if (st.on) continue;
    S.data = await api("GET", "/api/state");
    render();
    const now = S.data.shortcuts.find((x) => x.id === sc.id);
    const n = now ? now.actions.length - before : 0;
    toast(n > 0 ? t("Étapes ajoutées : {}. À relire avant de lancer.").replace("{}", n) : "Aucun geste à garder.");
    return;
  }
}

// Essai à blanc : le journal de ce que le raccourci ferait.
async function dryRun(id) {
  await flushSave();
  try {
    S.lastReport[id] = await api("POST", `/api/shortcuts/${id}/dryrun`, {});
    if (id === S.selected) { renderEditor(); document.querySelector(".report")?.scrollIntoView({ behavior: "smooth", block: "nearest" }); }
  } catch (e) { toast(e.message, true); }
}

// Annuler un lancement : fichiers, presse-papier, volume, fenêtres…
async function undoRun(rep) {
  try {
    const r = await api("POST", "/api/undo", { runId: rep.runId });
    rep.undo = 0;
    toast(r.left ? t("Annulé en partie.") + " " + r.left : t("« {1} » annulé : {2} changement(s).").replace("{1}", r.name).replace("{2}", r.undone), !!r.left);
    return true;
  } catch (e) { toast(e.message, true); return false; }
}

function undoButton(rep, after) {
  if (!rep.undo) return null;
  return h("button", { class: "btn small", title: "Remettre les fichiers, le presse-papier, le son et les fenêtres comme avant", onclick: async () => { if (await undoRun(rep)) after(); } }, "Annuler ce lancement");
}

// Une ligne du journal (« 2. Attendre — erreur : … »), chaque partie traduite.
function logLine(l) {
  const [name, ...rest] = l.replace(/^\d+\.\s*/, "").split(" — ");
  if (!rest.length) return t(name);
  const m = /^(erreur|erreur ignorée) : ([\s\S]*)$/.exec(rest.join(" — "));
  return t(name) + " " + (m ? t(`— ${m[1]} :`) + " " + t(m[2]) : t("— " + rest.join(" — ")));
}

function runReport(rep) {
  const when = new Date(rep.startedAt).toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  const state = h("span", { class: rep.ok ? "state-ok" : "state-err" }, runOutcome(rep) || "Réussi");
  return h("div", { class: "card report" + (rep.dry ? " dry" : "") },
    rep.dry ? h("h3", {}, "Essai à blanc") : h("h3", {}, "Dernière exécution, ", when, " : ", state),
    rep.dry ? h("p", { class: "help" }, "Rien n'a été fait : seules les étapes qui lisent ou calculent ont tourné. Aux questions, la première réponse possible est supposée.") : null,
    rep.dry ? null : undoButton(rep, renderEditor),
    rep.log?.length ? h("ol", {}, rep.log.map((l) => h("li", {}, logLine(l)))) : null,
    rep.error ? h("pre", {}, rep.error) : null,
    rep.result ? h("pre", { title: "Résultat" }, rep.result) : null);
}

// -------------------------------------------------------------- dialogues

function openDialog(content) {
  const dlg = $("#dialog");
  dlg.replaceChildren(content);
  if (!dlg.open) dlg.showModal();
  return dlg;
}
function closeDialog() { $("#dialog").close(); }
// Attend que la fenêtre ouverte se ferme (tout de suite s'il n'y en a pas).
function dialogClosed() {
  const dlg = $("#dialog");
  return dlg.open ? new Promise((done) => dlg.addEventListener("close", done, { once: true })) : Promise.resolve();
}

function openCatalog(sc, at = sc.actions.length) {
  const search = h("input", { type: "search", class: "catalog-search", placeholder: "Rechercher une action", "aria-label": "Rechercher une action" });
  const list = h("div", { class: "catalog" });
  const add = (d) => {
    const params = {};
    for (const f of d.fields) if (f.default) params[f.key] = f.default;
    const items = [{ type: d.type, params }];
    if (d.type === "if") items.push({ type: "else", params: {} }, { type: "endif", params: {} });
    if (d.type === "repeat" || d.type === "repeat_each" || d.type === "repeat_while") items.push({ type: "endrepeat", params: {} });
    if (d.type === "try") items.push({ type: "catch", params: {} }, { type: "endtry", params: {} });
    if (d.type === "menu") items.push({ type: "menu_case", params: { label: "Choix 1" } }, { type: "menu_case", params: { label: "Choix 2" } }, { type: "endmenu", params: {} });
    if (d.type === "state_switch") items.push(...stateOptions(sc, false).map(([v]) => ({ type: "state_case", params: { label: v } })), { type: "endstate", params: {} });
    sc.actions.splice(at, 0, ...items);
    changed(sc);
    closeDialog();
    renderEditor();
    const steps = document.querySelectorAll(".step");
    steps[at]?.scrollIntoView({ behavior: "smooth", block: "center" });
  };
  const draw = () => {
    const q = search.value.trim().toLowerCase();
    list.replaceChildren();
    const cat = visibleCatalog().filter((d) => sc.states || !["state_switch", "state_set"].includes(d.type));
    const all = !!q || allStepsShown();
    const item = (d) => h("button", { class: "cat-item", onclick: () => add(d) },
      h("span", { class: "ico-badge", style: { background: catColor(d.category), width: "28px", height: "28px", borderRadius: "8px", display: "grid", placeItems: "center", color: "#fff", fontFamily: "var(--icons)", flex: "none" } }, glyphChar(d.glyph) || ""),
      h("span", {}, h("strong", {}, d.name), h("small", {}, d.description)));
    // Suggestions selon le raccourci (sans recherche).
    if (!q) {
      const sug = suggestedSteps(sc).map((ty) => cat.find((d) => d.type === ty)).filter(Boolean);
      if (sug.length) list.append(h("section", { class: "cat-suggest" }, h("h3", {}, "Suggestions"), h("div", { class: "catalog-grid" }, sug.map(item))));
    }
    const shown = (d) => all || COMMON_STEPS.has(d.type) || !!d.plugin;
    const cats = [...new Set(cat.map((d) => d.category))].filter(Boolean);
    for (const c of cats) {
      const items = cat.filter((d) => d.category === c && shown(d) && (!q || (d.name + " " + d.description).toLowerCase().includes(q)));
      if (!items.length) continue;
      list.append(h("section", {}, h("h3", {}, c), h("div", { class: "catalog-grid" }, items.map(item))));
    }
    if (!list.children.length) list.append(h("p", { class: "help" }, "Aucune action ne correspond."));
    if (!q) {
      const hidden = cat.filter((d) => !shown(d)).length;
      list.append(h("div", { class: "cat-more" }, allStepsShown()
        ? h("button", { class: "btn small ghost", onclick: () => { setAllStepsShown(false); draw(); } }, "Moins d'étapes")
        : h("button", { class: "btn small", onclick: () => { setAllStepsShown(true); draw(); } }, `Plus d'étapes (${hidden})`)));
    }
    if (!q && !pluginList().some((p) => p.enabled)) list.append(h("p", { class: "help" }, "D'autres étapes pour piloter OBS Studio : page ",
      h("a", { href: "#connections", onclick: (e) => { e.preventDefault(); closeDialog(); switchTab("connections"); } }, "Connexions"), "."));
  };
  search.addEventListener("input", draw);
  search.addEventListener("keydown", (e) => { if (e.key === "Enter") list.querySelector(".cat-item")?.click(); });
  draw();
  openDialog(h("div", { class: "dlg" }, h("h2", {}, "Ajouter une étape"), search, list,
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: closeDialog }, "Fermer"))));
  search.focus();
}

function openIconPicker(sc) {
  openFacePicker(sc, () => { changed(sc, true); renderEditorHeadOnly(sc); }, {
    title: t("Icône et couleur"),
    help: sc.states ? t("Chaque état du bouton a aussi sa propre apparence (section « Bouton à états »).") : t("Si une icône Windows existe déjà pour ce raccourci, elle est mise à jour automatiquement (l'image perso reste propre à Declic et au téléphone)."),
  });
}

function renderEditorHeadOnly(sc) {
  const big = $(".head .key");
  if (big) { big.style.setProperty("--c", sc.color); big.replaceChildren(glyphEl(sc)); }
}

function openInstall(sc) {
  const files = sc.installed || [];
  const onDesk = files.some((f) => !/\\start menu\\/i.test(f));
  const onStart = files.some((f) => /\\start menu\\/i.test(f));
  const desk = h("input", { type: "checkbox", checked: files.length ? onDesk : true });
  const start = h("input", { type: "checkbox", checked: S.data.store ? false : files.length ? onStart : true });
  const status = h("p", { class: "help" });
  const go = h("button", { class: "btn primary" }, files.length ? "Mettre à jour" : "Créer l'icône");
  go.addEventListener("click", async () => {
    go.disabled = true;
    status.textContent = "Création de l'icône…";
    await flushSave();
    try {
      const r = await api("POST", `/api/shortcuts/${sc.id}/install`, { desktop: desk.checked, startMenu: start.checked });
      sc.installed = r.files;
      closeDialog();
      renderEditor();
      toast("Icône créée. Pour la barre des tâches : clic droit sur l'icône, puis « Épingler à la barre des tâches ».");
    } catch (e) { status.textContent = e.message; go.disabled = false; }
  });
  const remove = files.length ? h("button", { class: "btn danger", onclick: async () => {
    try { await api("POST", `/api/shortcuts/${sc.id}/uninstall`); sc.installed = []; closeDialog(); renderEditor(); toast("Icônes retirées."); }
    catch (e) { status.textContent = e.message; }
  } }, "Retirer les icônes") : null;
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, "Icône Windows pour « ", sc.name, " »"),
    h("p", { class: "help", style: { fontSize: "14px" } }, "Declic dessine l'icône et crée un vrai raccourci Windows qui lance ce raccourci en un clic."),
    h("label", { class: "switch" }, desk, "Sur le bureau"),
    S.data.store ? null : h("label", { class: "switch" }, start, "Dans le menu Démarrer (dossier Declic)"),
    h("p", { class: "help" }, "Pour l'avoir dans la barre des tâches : clic droit sur l'icône créée, puis « Épingler à la barre des tâches ». Windows interdit aux applications de le faire elles-mêmes."),
    status,
    files.length ? testIconButton(sc, status) : null,
    h("div", { class: "dlg-foot" }, remove, h("button", { class: "btn", onclick: closeDialog }, "Annuler"), go)));
}

async function duplicate(sc) {
  await flushSave();
  try {
    const copy = await api("POST", `/api/shortcuts/${sc.id}/duplicate`);
    S.data.shortcuts.push(copy);
    S.selected = copy.id;
    render();
  } catch (e) { toast(e.message, true); }
}

async function removeShortcut(sc) {
  clearTimeout(S.saveTimer);
  S.pending = null;
  try {
    await api("DELETE", "/api/shortcuts/" + sc.id);
    const i = S.data.shortcuts.findIndex((s) => s.id === sc.id);
    S.data.shortcuts.splice(i, 1);
    S.selected = S.data.shortcuts[Math.min(i, S.data.shortcuts.length - 1)]?.id || null;
    render();
    loadTrashCount();
    toast(`« ${sc.name} » est dans la corbeille (30 jours).`, false, { label: "Annuler", run: () => restoreShortcut(sc.id) });
  } catch (e) { toast(e.message, true); }
}

// -------------------------------------------------------------- corbeille

async function loadTrashCount() {
  try {
    const list = (await api("GET", "/api/trash")) || [];
    const b = $("#trashBtn");
    if (!b) return list;
    b.hidden = !list.length;
    $("#trashLabel").textContent = `Corbeille (${list.length})`;
    return list;
  } catch (_) { return []; }
}

async function restoreShortcut(id) {
  try {
    const sc = await api("POST", `/api/trash/${id}/restore`);
    S.data = await api("GET", "/api/state");
    S.selected = sc.id;
    switchTab("shortcuts");
    render();
    loadTrashCount();
    toast(`« ${sc.name} » est de retour.` + (sc.installed ? "" : " Ses icônes Windows sont à recréer, s'il y en avait."));
  } catch (e) { toast(e.message, true); }
}

async function openTrash() {
  const list = await loadTrashCount();
  const day = 24 * 3600 * 1000;
  const rows = list.map((t) => h("li", {},
    h("span", { class: "pick-glyph", style: { "--c": t.shortcut.color } }, glyphEl(t.shortcut)),
    h("div", { class: "meta" }, h("strong", {}, t.shortcut.name),
      h("span", {}, `Supprimé ${new Date(t.deletedAt).toLocaleDateString("fr-FR")} · effacé dans ${Math.max(1, 30 - Math.floor((Date.now() - t.deletedAt) / day))} j`)),
    h("button", { class: "btn small", onclick: async () => { closeDialog(); await restoreShortcut(t.shortcut.id); } }, "Restaurer"),
    h("button", { class: "icon-btn danger", title: "Supprimer définitivement", "aria-label": "Supprimer définitivement", onclick: async () => {
      if (!confirm(`Supprimer définitivement « ${t.shortcut.name} » ?`)) return;
      await api("DELETE", "/api/trash/" + t.shortcut.id); openTrash();
    } }, "\uE74D")));
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, "Corbeille"),
    h("p", { class: "help" }, "Les raccourcis supprimés restent ici 30 jours. Restaurés, ils reviennent avec leurs étapes et réglages ; les icônes Windows sont à recréer."),
    list.length ? h("ul", { class: "outbox" }, rows) : h("p", { class: "help" }, "La corbeille est vide."),
    h("div", { class: "dlg-foot" },
      list.length ? h("button", { class: "btn danger", style: { marginRight: "auto" }, onclick: async () => {
        if (!confirm("Vider la corbeille ? Ces raccourcis seront supprimés définitivement.")) return;
        await api("DELETE", "/api/trash"); closeDialog(); loadTrashCount(); toast("Corbeille vidée.");
      } }, "Vider la corbeille") : null,
      h("button", { class: "btn", onclick: closeDialog }, "Fermer"))));
}

// -------------------------------------------------------------- Pont iPhone

async function saveConfig(patch) {
  try {
    const r = await api("PUT", "/api/config", patch);
    S.data.config = r.config;
    S.data.bridge = r.bridge;
    setSaveState("Réglages enregistrés");
    return true;
  } catch (e) {
    toast(e.message, true);
    return false;
  }
}

function copyBtn(text, label = "Copier") {
  return h("button", { class: "btn small", onclick: async () => {
    try { await navigator.clipboard.writeText(text); toast("Copié."); } catch (_) { toast("Copie impossible ici : sélectionner le texte à la main.", true); }
  } }, label);
}

function qrImg(text) {
  try {
    const qr = qrcode(0, "M");
    qr.addData(text);
    qr.make();
    return h("img", { src: qr.createDataURL(6, 2), alt: "QR code de la télécommande" });
  } catch (_) {
    return h("p", { class: "help" }, "QR code indisponible");
  }
}

// -------------------------------------------------------------- Réglages

// -------------------------------------------------------------- navigation

const TABS = ["launcher", "search", "share", "shortcuts", "automations", "gallery", "bridge", "connections", "clipboard", "abbrevs", "sort", "settings"];

// « settings/general » : onglet et sous-page.
function splitHash(hash) {
  const [tab, sub] = String(hash || "").replace(/^#/, "").split("/");
  return [tab, sub || ""];
}

function switchTab(tab, sub) {
  if (typeof tab === "string" && tab.includes("/")) [tab, sub] = splitHash(tab);
  if (!TABS.includes(tab)) tab = "launcher";
  const changed = S.tab !== tab;
  S.tab = tab;
  if (tab === "settings") S.setCat = sub || "";
  document.querySelectorAll(".nav [data-tab]").forEach((b) => b.setAttribute("aria-current", b.dataset.tab === tab ? "page" : "false"));
  for (const v of TABS) $("#view-" + v).hidden = v !== tab;
  // Changement de page : la nouvelle glisse en place (180 ms), sans à-coup.
  if (changed) { const v = $("#view-" + tab); v.classList.remove("view-in"); void v.offsetWidth; v.classList.add("view-in"); }
  if (changed && window.MascotRoam) MascotRoam.moved();
  const want = tab === "launcher" ? "" : "#" + tab + (tab === "settings" && S.setCat ? "/" + S.setCat : "");
  if (location.hash !== want) history.replaceState(null, "", want || location.pathname);
  $("#varbar").hidden = true;
  setSaveState("");
  if (tab === "bridge") { api("GET", "/api/state").then((st) => { S.data = st; renderBridge(); }).catch((e) => toast(e.message, true)); }
  if (tab === "gallery") renderGallery();
  if (tab === "launcher") showLauncherTab();
  if (tab === "settings") renderSettings();
  if (tab === "search") renderSearchTab();
  if (tab === "share") showShareTab();
  if (tab === "automations") showAutomationsTab(); else clearTimeout(S.autos && S.autos.timer);
  if (tab === "connections") renderConnections();
  if (tab === "clipboard") renderClipboard();
  if (tab === "abbrevs") renderAbbrevs();
  if (tab === "sort") renderSort();
  if (tab !== "bridge") clearTimeout(S.pollTimer);
  if (tab !== "clipboard") clearTimeout(S.clipTimer);
}

document.querySelectorAll(".nav [data-tab]").forEach((b) => b.addEventListener("click", async () => { await flushSave(); switchTab(b.dataset.tab); }));
$("#search").addEventListener("input", renderLibrary);
$("#newShortcut").addEventListener("click", createShortcut);
$("#trashBtn").addEventListener("click", openTrash);
loadTrashCount();
document.addEventListener("keydown", (e) => {
  if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "n") { e.preventDefault(); createShortcut(); }
  if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "s") { e.preventDefault(); flushSave(); }
  if (e.ctrlKey && e.key === "Enter" && S.selected && S.tab === "shortcuts") { e.preventDefault(); runShortcut(S.selected); }
});
$("#dialog").addEventListener("close", () => renderLibrary());
window.addEventListener("beforeunload", () => {
  if (S.pending) {
    const sc = S.pending;
    fetch("/api/shortcuts/" + sc.id, { method: "PUT", keepalive: true, headers: { "X-Declic-Secret": SECRET, "Content-Type": "application/json" }, body: JSON.stringify(sc) });
  }
});



// Langue de l'interface (Declic se recharge pour l'appliquer).
function langCard(cfg) {
  const sel = h("select", { "aria-label": "Langue", style: { maxWidth: "280px" } },
    h("option", { value: "" }, "Automatique (langue de Windows)"),
    h("option", { value: "fr", translate: "no" }, "Français"),
    h("option", { value: "en", translate: "no" }, "English"));
  sel.value = cfg.lang || "";
  sel.addEventListener("change", async () => { if (await saveConfig({ lang: sel.value })) location.reload(); });
  return h("div", { class: "card panel", id: "set-lang" },
    h("h2", {}, "Langue"),
    sel,
    h("p", { class: "help" }, "La télécommande du téléphone suit la langue du téléphone."));
}
