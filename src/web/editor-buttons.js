"use strict";
// Boutons à états (Wi-Fi, clavier, micro, OBS, ou états à soi) et apparence
// des touches : icône, texte ou emoji, image, couleur — pour chaque état.

S.faces = {};

// Ce qu'une touche affiche maintenant (état en cours pour un bouton à états).
function faceFor(sc) {
  const f = sc.states ? S.faces[sc.id] : null;
  if (!f) return sc;
  return { ...sc, name: f.name || sc.name, glyph: f.glyph, color: f.color, image: f.image, _state: f };
}

async function refreshFaces() {
  if (!S.data.shortcuts.some((s) => s.states)) { S.faces = {}; return; }
  try { S.faces = await api("GET", "/api/buttons"); } catch (_) { return; }
  // Mise à jour sur place : Accueil, bibliothèque, en-tête du raccourci ouvert.
  document.querySelectorAll(".key[data-id]").forEach((k) => {
    const sc = S.data.shortcuts.find((s) => s.id === k.dataset.id);
    if (!sc || !sc.states) return;
    const f = faceFor(sc);
    const sig = [f.color, f.glyph, f.image, f.name].join("|");
    if (k.dataset.face === sig) return;
    k.dataset.face = sig;
    k.style.setProperty("--c", f.color);
    k.querySelector(".glyph")?.replaceWith(glyphEl(f));
    if (k.classList.contains("launch")) { const n = k.querySelector(".name"); if (n) n.textContent = f.name; }
  });
  const now = document.getElementById("stateNow");
  const cur = current();
  if (now && cur && cur.states) now.replaceChildren(stateNowText(cur));
}
// Repos (window_rest_windows.go) : fenêtre couverte par une autre. La page se
// croit cachée : relevés, mascotte et animations s'arrêtent d'eux-mêmes.
let restOn = false;
window.declicRest = (on) => {
  if (on === restOn) return;
  restOn = on;
  if (on) Object.defineProperty(document, "hidden", { configurable: true, get: () => true }); else delete document.hidden;
  document.documentElement.classList.toggle("resting", on);
  document.dispatchEvent(new Event("visibilitychange"));
  if (!on) refreshFaces();
};
// Ce qui doit finir même fenêtre réduite (un minuteur) la garde éveillée.
const keepers = new Set();
const keepAwake = (who, on) => { keepers[on ? "add" : "delete"](who); if (window.declicKeep) window.declicKeep(keepers.size > 0); };
setInterval(() => { if (!document.hidden && ["launcher", "shortcuts"].includes(S.tab)) refreshFaces(); }, 3000);

function stateNowText(sc) {
  const f = S.faces[sc.id];
  if (!f) return "";
  if (f.error) return h("span", { class: "warn" }, f.error);
  return h("span", {}, "En ce moment : ", h("strong", {}, f.name));
}

// ------------------------------------------------------------ apparence

async function uploadImage(file) {
  if (file.size > 3 * 1024 * 1024) throw new Error(t("Image trop lourde (3 Mo au plus)."));
  const r = await fetch("/api/images", { method: "POST", headers: { "X-Declic-Secret": SECRET, "Content-Type": "application/octet-stream" }, body: file });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j.id;
}

// Choix de l'apparence d'une touche ou d'un état : couleur, image, texte ou
// emoji, icône. target : { glyph, color, image, name } ; onChange après chaque choix.
function openFacePicker(target, onChange, opts = {}) {
  const preview = h("span", { class: "key face-preview", "aria-hidden": "true" });
  const textIn = h("input", { type: "text", maxlength: "6", placeholder: "FR, EN, 🎮…", "aria-label": "Texte ou emoji", style: { maxWidth: "140px" },
    value: (target.glyph || "").startsWith("t:") ? target.glyph.slice(2) : "",
    oninput: (e) => { const v = e.target.value.trim(); if (v) { target.glyph = "t:" + v; target.image = ""; } else if ((target.glyph || "").startsWith("t:")) target.glyph = "letter"; update(); } });
  const file = h("input", { type: "file", accept: "image/png,image/jpeg,image/gif,image/webp", hidden: true });
  const imgStatus = h("span", { class: "help" });
  file.addEventListener("change", async () => {
    const f = file.files[0];
    if (!f) return;
    imgStatus.textContent = "Envoi…";
    try { target.image = await uploadImage(f); imgStatus.textContent = ""; update(); }
    catch (e) { imgStatus.textContent = e.message; }
    file.value = "";
  });
  const removeImg = h("button", { class: "btn small", onclick: () => { target.image = ""; update(); } }, "Retirer l'image");
  const grid = h("div", { class: "glyph-grid" },
    h("button", { class: "letter", "data-key": "letter", title: "Initiale du nom", onclick: () => { target.glyph = "letter"; target.image = ""; textIn.value = ""; update(); } }, ((target.name || "").trim()[0] || "D").toUpperCase()),
    S.data.glyphs.map((g) => h("button", { "data-key": g.key, title: g.label, "aria-label": g.label, onclick: () => { target.glyph = g.key; target.image = ""; textIn.value = ""; update(); } }, String.fromCharCode(parseInt(g.code, 16)))));
  const custom = h("input", { type: "color", value: target.color || "#5856D6", title: "Autre couleur", "aria-label": "Autre couleur", oninput: (e) => { target.color = e.target.value.toUpperCase(); update(); } });
  const sw = h("div", { class: "swatches" }, COLORS.map((c) => h("button", { "data-c": c, style: { background: c }, title: c, "aria-label": "Couleur " + c, onclick: () => { target.color = c; custom.value = c; update(); } })), custom);
  const nameIn = opts.nameLabel ? h("input", { type: "text", value: target.name || "", maxlength: "40", "aria-label": opts.nameLabel, placeholder: opts.nameLabel,
    oninput: (e) => { target.name = e.target.value; update(); } }) : null;
  function update() {
    preview.style.setProperty("--c", target.color || "#5856D6");
    preview.replaceChildren(glyphEl(target), opts.nameLabel ? h("span", { class: "name" }, target.name || "") : "");
    grid.querySelectorAll("button").forEach((b) => b.setAttribute("aria-pressed", String(!target.image && b.dataset.key === target.glyph)));
    sw.querySelectorAll("button").forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.c.toLowerCase() === (target.color || "").toLowerCase())));
    removeImg.hidden = !target.image;
    onChange();
  }
  openDialog(h("div", { class: "dlg face-dlg" },
    h("div", { class: "face-top" }, preview, h("div", { class: "face-title" }, h("h2", {}, opts.title || "Apparence"), nameIn)),
    h("h3", {}, "Couleur"), sw,
    h("div", { class: "face-row" },
      h("div", {}, h("h3", {}, "Image"), h("div", { class: "toolbar" }, h("button", { class: "btn", onclick: () => file.click() }, "Choisir une image…"), removeImg, file), imgStatus,
        h("p", { class: "help" }, "PNG, JPEG, GIF animé ou WebP, carrée de préférence.")),
      h("div", {}, h("h3", {}, "Texte ou emoji"), textIn, h("p", { class: "help" }, "Quelques lettres (FR, ON…) ou un emoji, à la place de l'icône."))),
    h("h3", {}, "Icône"), grid,
    opts.help ? h("p", { class: "help" }, opts.help) : null,
    h("div", { class: "dlg-foot" }, h("button", { class: "btn primary", onclick: closeDialog }, "Terminé"))));
  update();
}

// ------------------------------------------------------------ bouton à états

function sourceById(id) { return (S.buttonSources || []).find((s) => s.id === id); }

async function loadButtonSources() {
  try { S.buttonSources = await api("GET", "/api/button-sources"); } catch (_) { S.buttonSources = []; }
  return S.buttonSources;
}

// Étapes de départ d'un bouton à états.
function stateStarterSteps(sc) {
  if (sc.states.source) return [{ type: "state_set", params: { op: "next" } }];
  return [
    { type: "state_set", params: { op: "next" } },
    { type: "state_switch", params: {} },
    ...sc.states.states.map((s) => ({ type: "state_case", params: { label: s.id } })),
    { type: "endstate", params: {} },
  ];
}

function setStateSource(sc, id) {
  const src = sourceById(id);
  const states = src ? src.states.map((s) => ({ ...s })) : [
    { id: "a", name: t("Activé"), glyph: sc.glyph === "letter" ? "bolt" : sc.glyph, color: "#34C759" },
    { id: "b", name: t("Désactivé"), glyph: sc.glyph === "letter" ? "bolt" : sc.glyph, color: "#8E8E93" },
  ];
  const app = id === "app" && sc.states && sc.states.app ? sc.states.app : undefined;
  sc.states = { source: id, states, ...(app ? { app } : {}) };
  if (id === "app" && !app) setTimeout(() => chooseStateApp(sc), 50);
  if (!sc.actions.length) sc.actions = stateStarterSteps(sc);
  else if (!sc.actions.some((a) => a.type === "state_set")) sc.actions.unshift({ type: "state_set", params: { op: "next" } });
  changed(sc, true);
  renderEditor();
  setTimeout(refreshFaces, 400);
}

function chooseStateApp(sc) {
  openPicker("app", (value, it) => {
    if (!value) return;
    const name = (it && it.title) || value.split(/[\\/]/).pop().replace(/\.(exe|lnk)$/i, "");
    sc.states.app = { name, target: value, process: (it && it.process) || "" };
    changed(sc, true); renderEditor();
    setTimeout(refreshFaces, 400);
  });
}

// Étapes qui font déjà ce que fait la source : avec elle, l'appui bascule deux fois.
function stateDuplicateStep(sc) {
  const src = sc.states && sc.states.source;
  if (!src) return null;
  const op = (a) => (a.params && a.params.op) || "toggle";
  const key = (a) => (a.params && a.params.key) || "playpause";
  const tests = {
    wifi: (a) => a.type === "wifi" && op(a) === "toggle",
    mic: (a) => a.type === "mic" && op(a) === "toggle",
    keyboard: (a) => a.type === "keyboard_layout" && !((a.params && a.params.lang) || "").trim(),
    sound: (a) => a.type === "media" && key(a) === "mute",
    media: (a) => a.type === "media" && key(a) === "playpause",
    "obs.recording": (a) => a.type === "obs.record" && op(a) === "toggle",
    "obs.paused": (a) => a.type === "obs.record" && op(a) === "togglepause",
    "obs.streaming": (a) => a.type === "obs.stream" && op(a) === "toggle",
    "obs.replay": (a) => a.type === "obs.replay" && op(a) === "toggle",
    "obs.virtualcam": (a) => a.type === "obs.virtualcam" && op(a) === "toggle",
  };
  const test = tests[src];
  if (!test || !sc.actions.some((a) => a.type === "state_set")) return null;
  return sc.actions.find((a) => !a.disabled && test(a)) || null;
}

function stateWarnings(sc) {
  const out = [];
  const hasSet = sc.actions.some((a) => a.type === "state_set" && !a.disabled);
  if (!sc.states.source && !hasSet)
    out.push(t("Aucune étape « Changer l'état du bouton » : la touche restera toujours sur le même état."));
  if (sc.states.source === "app" && !(sc.states.app && sc.states.app.process))
    out.push(t("Choisir l'appli à suivre, juste en dessous."));
  if (stateDuplicateStep(sc))
    out.push(t("« Changer l'état du bouton » bascule déjà ; une autre étape bascule la même chose, et les deux s'annulent. Retirer l'une des deux."));
  return out.map((m) => h("p", { class: "warn-line", role: "note" }, h("span", { class: "ico", "aria-hidden": "true" }, ""), m));
}

function stateButtonSection(sc) {
  const box = h("div", { class: "card states-card" });
  const head = h("div", { class: "triggers-head" }, h("h3", {}, "Bouton à états"),
    toggle("L'apparence suit un état (Wi-Fi, clavier, micro, OBS, ou des états à soi)", !!sc.states, async (v) => {
      if (v) { await loadButtonSources(); setStateSource(sc, "wifi"); }
      else if (confirm(t("Revenir à une touche simple ? Les états et leur apparence seront retirés."))) {
        sc.states = null;
        sc.actions = sc.actions.filter((a) => !["state_set", "state_switch", "state_case", "endstate"].includes(a.type));
        changed(sc, true); renderEditor();
      } else renderEditor();
    }));
  box.append(head);
  if (!sc.states) return box;

  const sel = h("select", { "aria-label": "Source de l'état", onchange: (e) => setStateSource(sc, e.target.value) });
  const fill = () => {
    const groups = new Map();
    for (const s of S.buttonSources || []) {
      if (!groups.has(s.group)) groups.set(s.group, h("optgroup", { label: s.group }));
      groups.get(s.group).append(h("option", { value: s.id, selected: s.id === sc.states.source }, s.name));
    }
    const missing = sc.states.source && !sourceById(sc.states.source)
      ? h("option", { value: sc.states.source, selected: true }, sc.states.source) : null;
    sel.replaceChildren(h("option", { value: "", selected: !sc.states.source }, "États à soi, retenus par Declic"), ...groups.values(), ...(missing ? [missing] : []));
  };
  fill();
  if (!S.buttonSources) loadButtonSources().then(fill);
  const src = sourceById(sc.states.source);
  const custom = !sc.states.source;

  const list = h("div", { class: "state-list" });
  sc.states.states.forEach((st, i) => {
    const key = h("button", { class: "key mini", style: { "--c": st.color || sc.color }, title: "Changer l'apparence", "aria-label": "Apparence de « " + st.name + " »",
      onclick: () => openFacePicker(st, () => { changed(sc, true); key.style.setProperty("--c", st.color || sc.color); key.replaceChildren(glyphEl({ ...sc, ...st, image: st.image || "" })); }, { title: t("Apparence de l'état"), nameLabel: t("Nom affiché") }) },
      glyphEl({ ...sc, ...st, image: st.image || "" }));
    const name = h("input", { type: "text", value: st.name || "", maxlength: "40", "aria-label": "Nom affiché", oninput: (e) => { st.name = e.target.value; changed(sc, true); },
      onchange: () => renderEditor() }); // les étapes affichent le nouveau nom
    const del = custom && sc.states.states.length > 2 ? h("button", { class: "icon-btn danger", title: "Retirer cet état", "aria-label": "Retirer cet état", onclick: () => {
      sc.states.states.splice(i, 1);
      changed(sc, true); renderEditor();
    } }, "") : null;
    list.append(h("div", { class: "state-row" }, key, name, del));
  });

  const app = sc.states.app;
  const appRow = sc.states.source === "app" ? h("div", { class: "field app-pick" }, h("span", {}, "Appli"),
    h("div", { class: "row" },
      h("strong", { translate: "no" }, app && (app.name || app.process) ? (app.name || app.process) : t("aucune")),
      app && app.process ? h("small", { class: "muted", translate: "no" }, app.process + ".exe") : null,
      h("button", { class: "btn small", onclick: () => chooseStateApp(sc) }, app ? "Changer…" : "Choisir…"))) : null;
  box.append(...[
    h("label", { class: "field" }, h("span", {}, "L'état vient de"), sel),
    appRow,
    src && src.help ? h("p", { class: "help" }, src.help) : null,
    ...stateWarnings(sc),
    list,
    custom ? h("div", {}, h("button", { class: "btn small", onclick: () => {
      const n = sc.states.states.length + 1;
      sc.states.states.push({ id: "e" + Date.now().toString(36), name: t("État") + " " + n, glyph: sc.glyph, color: COLORS[n % COLORS.length] });
      changed(sc, true); renderEditor();
    } }, h("span", { class: "ico" }, ""), "Ajouter un état")) : null,
    h("p", { class: "help", id: "stateNow" }, stateNowText(sc)),
    h("p", { class: "help" }, custom
      ? "Chaque appui passe à l'état suivant (étape « Changer l'état du bouton »). Les étapes rangées sous un état, dans « Selon l'état du bouton », se lancent quand le bouton y arrive."
      : "Un appui fait vraiment basculer Windows (ou l'appli), et la touche suit toute seule, même si l'état change ailleurs. Toucher une pastille pour changer son image, son icône ou sa couleur."),
  ].filter(Boolean));
  return box;
}

// Choix d'un état dans une étape (« Quand l'état est », « Changer l'état »).
function stateOptions(sc, withMoves) {
  const out = withMoves ? [["next", t("État suivant")], ["prev", t("État précédent")]] : [];
  for (const s of (sc.states && sc.states.states) || []) out.push([s.id, s.name || s.id]);
  return out;
}

// ------------------------------------------------------------ choisir une appli, un fichier

const PICK_TITLES = { app: "Choisir une appli", process: "Choisir une appli", file: "Choisir un fichier", folder: "Choisir un dossier" };
const PICK_HINTS = {
  app: "Taper quelques lettres du nom de l'appli (comme dans la recherche).",
  process: "Taper quelques lettres du nom de l'appli : son nom de programme est rempli tout seul.",
  file: "Taper quelques lettres du nom du fichier : tous les fichiers indexés par la recherche.",
  folder: "Taper quelques lettres du nom du dossier.",
};

async function iconBlob(id) {
  try {
    const r = await fetch("/api/launcher/icon?id=" + encodeURIComponent(id) + "&s=" + Math.ceil(48 * (devicePixelRatio || 1)), { headers: { "X-Declic-Secret": SECRET } });
    if (!r.ok) return null;
    return URL.createObjectURL(await r.blob());
  } catch (_) { return null; }
}

function openPicker(kind, onPick) {
  const q = h("input", { type: "search", class: "catalog-search", placeholder: t("Rechercher"), "aria-label": t("Rechercher"), autocomplete: "off" });
  const list = h("div", { class: "pick-list picker" });
  const status = h("p", { class: "help" }, PICK_HINTS[kind] || "");
  let seq = 0, timer = 0, items = [], sel = 0;
  const choose = (it) => { closeDialog(); onPick(it.value, it); };
  const draw = () => {
    list.replaceChildren(...items.map((it, i) => {
      const ico = h("span", { class: "pick-ico", "aria-hidden": "true" }, it.kind === "folder" ? "" : it.kind === "file" ? "" : "");
      if (it.icon) iconBlob(it.id).then((u) => { if (u) ico.replaceChildren(h("img", { src: u, alt: "" })); });
      return h("button", { class: "pick-row" + (i === sel ? " sel" : ""), onclick: () => choose(it) },
        ico, h("span", { class: "tx" }, h("strong", { translate: "no" }, it.title), h("small", { translate: it.kind === "app" ? null : "no" }, it.sub || it.value)));
    }));
  };
  q.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      const my = ++seq;
      if (!q.value.trim()) { items = []; draw(); status.hidden = false; return; }
      try {
        const r = await api("GET", `/api/pick?kind=${encodeURIComponent(kind)}&q=${encodeURIComponent(q.value)}`);
        if (my !== seq) return;
        items = r || []; sel = 0; draw();
        status.hidden = items.length > 0;
        if (!items.length) status.textContent = kind === "app" || kind === "process"
          ? t("Aucune appli trouvée. Écrire son nom, ou le chemin complet de son .exe.")
          : t("Rien trouvé. Le fichier est peut-être hors des dossiers indexés (page Recherche), ou utiliser « Parcourir ».");
      } catch (e) { status.textContent = e.message; }
    }, 120);
  });
  q.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown") { e.preventDefault(); sel = Math.min(items.length - 1, sel + 1); draw(); }
    if (e.key === "ArrowUp") { e.preventDefault(); sel = Math.max(0, sel - 1); draw(); }
    if (e.key === "Enter" && items[sel]) { e.preventDefault(); choose(items[sel]); }
  });
  const browse = kind === "app" || kind === "process" ? null : h("button", { class: "btn", onclick: async () => {
    try {
      const r = await api("POST", "/api/pickpath", { folder: kind === "folder" });
      if (r.path) { closeDialog(); onPick(r.path); }
    } catch (e) { toast(e.message, true); }
  } }, kind === "folder" ? "Parcourir les dossiers…" : "Parcourir avec l'Explorateur…");
  openDialog(h("div", { class: "dlg" }, h("h2", {}, PICK_TITLES[kind] || "Choisir"), q, status, list,
    h("div", { class: "dlg-foot" }, browse, h("button", { class: "btn", onclick: closeDialog }, "Annuler"))));
  q.focus();
}

// ------------------------------------------------------------ filtres de la bibliothèque

// Filtres tout faits, puis ceux créés à la main (les groupes des raccourcis).
const LIB_FILTERS = [
  ["apps", "Applis", (s) => !!s.pinnedApp],
  ["phone", "Téléphone", (s) => s.remote],
  ["auto", "Automatiques", (s) => (s.triggers || []).some((t) => !t.disabled)],
  ["states", "À états", (s) => !!s.states],
  ["menu", "Clic droit", (s) => !!s.menu || !!s.selMenu],
  ["keys", "Clavier", (s) => !!s.hotkey],
];
try { S.libFilter = localStorage.getItem("declic.libFilter") || ""; } catch (_) { S.libFilter = ""; }

function userFilters() {
  const names = new Set(S.data.config.libraryFilters || []);
  for (const s of S.data.shortcuts) for (const g of s.groups || []) names.add(g);
  return [...names].sort((a, b) => a.localeCompare(b));
}

function libFilterFn() {
  const f = S.libFilter;
  if (!f) return () => true;
  const built = LIB_FILTERS.find(([id]) => "@" + id === f);
  if (built) return built[2];
  return (s) => (s.groups || []).includes(f);
}

function setLibFilter(f) {
  S.libFilter = f;
  try { localStorage.setItem("declic.libFilter", f); } catch (_) {}
  renderLibrary();
}

function renderLibFilters() {
  const bar = $("#libFilters");
  if (!bar) return;
  const users = userFilters();
  if (S.libFilter && !S.libFilter.startsWith("@") && !users.includes(S.libFilter)) S.libFilter = "";
  const chip = (id, label, opts = {}) => h("button", { class: "lchip" + (opts.user ? " user" : ""), "aria-pressed": String(S.libFilter === id),
    title: opts.user ? t("Clic droit : modifier ou supprimer ce filtre") : null,
    onclick: () => setLibFilter(S.libFilter === id ? "" : id),
    oncontextmenu: opts.user ? (e) => { e.preventDefault(); editFilter(id); } : null }, label);
  const builtins = LIB_FILTERS.filter(([, , fn]) => S.data.shortcuts.some(fn));
  bar.replaceChildren(...[
    chip("", "Tous"),
    ...builtins.map(([id, label]) => chip("@" + id, label)),
    ...users.map((g) => chip(g, g, { user: true })),
    h("button", { class: "lchip add", title: "Créer un filtre", "aria-label": "Créer un filtre", onclick: () => editFilter("") }, "+ Filtre"),
    h("button", { class: "lchip add", title: "Épingler une appli : une touche avec sa vraie icône, verte quand l'appli est ouverte, qui l'ouvre ou la met au premier plan", onclick: pinAppDialog }, "+ Appli"),
    S.libFilter && !S.libFilter.startsWith("@") ? h("button", { class: "lchip edit", title: "Modifier ce filtre", "aria-label": "Modifier ce filtre", onclick: () => editFilter(S.libFilter) }, "") : null,
  ].filter(Boolean));
}

// Créer ou modifier un filtre : un nom, et les raccourcis qui en font partie.
function editFilter(name) {
  const isNew = !name;
  const nameIn = h("input", { type: "text", value: name, maxlength: "30", placeholder: "Jeux, Travail, Stream…", "aria-label": "Nom du filtre" });
  const checks = S.data.shortcuts.map((s) => {
    const cb = h("input", { type: "checkbox", checked: (s.groups || []).includes(name) && !isNew });
    return { s, cb, row: h("label", { class: "filter-pick" }, cb, h("span", { class: "key mini", style: { "--c": faceFor(s).color }, "aria-hidden": "true" }, glyphEl(faceFor(s))), h("span", { translate: "no" }, s.name)) };
  });
  const save = async (remove) => {
    const newName = nameIn.value.trim();
    if (!remove && !newName) { toast(t("Donner un nom au filtre."), true); return; }
    const updates = [];
    for (const { s, cb } of checks) {
      let g = (s.groups || []).filter((x) => x !== name);
      if (!remove && cb.checked) g = [...g, newName];
      g = [...new Set(g)];
      if (JSON.stringify(g) !== JSON.stringify(s.groups || [])) { s.groups = g; updates.push(s); }
    }
    await flushSave();
    try {
      for (const s of updates) await api("PUT", "/api/shortcuts/" + s.id, s);
      let lf = (S.data.config.libraryFilters || []).filter((x) => x !== name);
      if (!remove) lf = [...new Set([...lf, newName])];
      await saveConfig({ libraryFilters: lf });
    } catch (e) { toast(e.message, true); return; }
    closeDialog();
    setLibFilter(remove ? "" : newName);
    toast(remove ? t("Filtre supprimé (les raccourcis restent).") : t("Filtre enregistré."));
  };
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, isNew ? "Nouveau filtre" : "Modifier le filtre"),
    h("label", { class: "field" }, h("span", {}, "Nom"), nameIn),
    h("p", { class: "help" }, "Cocher les raccourcis à ranger dans ce filtre. Un raccourci peut être dans plusieurs filtres."),
    h("div", { class: "filter-list" }, checks.map((c) => c.row)),
    h("div", { class: "dlg-foot" },
      isNew ? null : h("button", { class: "btn danger", onclick: () => { if (confirm(t("Supprimer ce filtre ? Les raccourcis ne sont pas supprimés."))) save(true); } }, "Supprimer le filtre"),
      h("button", { class: "btn", onclick: closeDialog }, "Annuler"),
      h("button", { class: "btn primary", onclick: () => save(false) }, "Enregistrer"))));
  nameIn.focus();
}

// ------------------------------------------------------------ widgets des pages

// Un widget est un élément de page (« w:media »), à côté des touches. Taille :
// s (une case), w (large), l (toute la ligne).
const WIDGETS = {
  media: { name: "Lecture en cours", icon: "\uE8D6", make: makeMediaWidget },
  perf: { name: "Performances du PC", icon: "\uE9D9", make: makePerfWidget },
  apps: { name: "Applis récentes", icon: "\uE71D", make: makeAppsWidget },
  volume: { name: "Volume", icon: "\uE767", make: makeVolumeWidget },
  mixer: { name: "Mélangeur de volume", icon: "\uE9E9", make: makeMixerWidget },
  obs: { name: "OBS Studio", icon: "\uE714", make: makeObsWidget },
  var: { name: "Variable", icon: "\uE8EC", make: makeVarWidget, opts: [["name", "Nom de la variable", "total"], ["label", "Titre affiché", "Total"]] },
  timer: { name: "Minuteur", icon: "\uE916", make: makeTimerWidget, opts: [["minutes", "Durée (minutes)", "5"]] },
  weather: { name: "Météo", icon: "\uE9CA", make: makeWeatherWidget, opts: [["city", "Ville", "Paris"]] },
  clip: { name: "Presse-papier", icon: "\uE77F", make: makeClipWidget },
  net: { name: "Réseau", icon: "\uE968", make: makeNetWidget },
  game: { name: "Tableau de bord de jeu", icon: "\uE7FC", make: makeGameWidget },
  batteries: { name: "Batteries des appareils", icon: "", make: makeBatteriesWidget },
  clock: { name: "Horloge", icon: "\uE823", make: makeClockWidget, opts: [["label", "Titre affiché", "Paris"], ["tz", "Fuseau horaire (vide : celui du PC)", "America/New_York"], ["seconds", "Secondes (1 pour les afficher)", "0"]] },
  date: { name: "Date", icon: "\uE787", make: makeDateWidget, opts: [["tz", "Fuseau horaire (vide : celui du PC)", "Asia/Tokyo"]] },
};

// Horloge et date (fuseau du PC, ou un autre au choix).
function wZone(opts) {
  const tz = ((opts && opts.tz) || "").trim();
  if (!tz) return undefined;
  try { new Intl.DateTimeFormat("fr-FR", { timeZone: tz }); return tz; } catch (_) { return undefined; }
}
function wLang() { return window.DECLIC_LANG === "en" ? "en-GB" : "fr-FR"; }
function wZoned(tz) {
  const parts = Object.fromEntries(new Intl.DateTimeFormat("en-GB", { timeZone: tz, year: "numeric", month: "numeric", day: "numeric", hour: "numeric", minute: "numeric", second: "numeric", hourCycle: "h23" })
    .formatToParts(new Date()).map((p) => [p.type, p.value]));
  return new Date(+parts.year, +parts.month - 1, +parts.day, +parts.hour, +parts.minute, +parts.second);
}
function wWeek(d) {
  const t2 = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
  t2.setUTCDate(t2.getUTCDate() + 4 - (t2.getUTCDay() || 7));
  return Math.ceil(((t2 - Date.UTC(t2.getUTCFullYear(), 0, 1)) / 86400000 + 1) / 7);
}
// Heure sur l'écran : les « : » de la police à points tombent un peu bas,
// on les remonte (classe colon).
function setLcdTime(el, s) { el.replaceChildren(...String(s).split(/(:)/).filter(Boolean).map((p) => (p === ":" ? h("i", { class: "colon" }, ":") : p))); }
function makeClockWidget(opts) {
  const tz = wZone(opts), sec = opts && opts.seconds === "1";
  const now = h("b", { class: "w-clock-now" }, ""), sub = h("span", { class: "w-clock-sub" }, "");
  const label = (opts && opts.label) || (tz ? tz.split("/").pop().replace(/_/g, " ") : "");
  const card = h("div", { class: "card hw hw-clock" }, label ? h("span", { class: "w-clock-label", translate: "no" }, label) : null, now, sub);
  const paint = () => {
    const d = wZoned(tz);
    setLcdTime(now, String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0"));
    if (sec) now.append(h("small", {}, String(d.getSeconds()).padStart(2, "0")));
    sub.textContent = new Intl.DateTimeFormat(wLang(), { timeZone: tz, weekday: "long", day: "numeric", month: "long" }).format(new Date());
  };
  paint();
  const iv = setInterval(() => { if (!card.isConnected) clearInterval(iv); else paint(); }, sec ? 1000 : 5000);
  return { card, tick: async () => paint() };
}
function makeDateWidget(opts) {
  const tz = wZone(opts);
  const day = h("span", { class: "w-date-day" }, ""), num = h("b", { class: "w-date-num" }, ""), sub = h("span", { class: "w-clock-sub" }, "");
  const card = h("div", { class: "card hw hw-date" }, day, num, sub);
  const paint = () => {
    const d = wZoned(tz), n = new Date();
    day.textContent = new Intl.DateTimeFormat(wLang(), { timeZone: tz, weekday: "long" }).format(n);
    num.textContent = String(d.getDate());
    sub.textContent = new Intl.DateTimeFormat(wLang(), { timeZone: tz, month: "long", year: "numeric" }).format(n) + " · " + t("semaine") + " " + wWeek(d);
  };
  paint();
  return { card, tick: async () => paint() };
}

// Petits outils communs aux widgets.
function wTitle(icon, text) { return h("div", { class: "w-title" }, h("span", { class: "ico", "aria-hidden": "true" }, icon), h("span", {}, text)); }
function throttle(every) { let n = 0; return () => n++ % every === 0; }

// Curseur d'écran : la partie remplie suit la valeur.
function rangeFill(r) { r.style.setProperty("--p", ((r.value - (r.min || 0)) / ((r.max || 100) - (r.min || 0))) * 100 + "%"); }
function makeVolumeWidget() {
  const val = h("b", { class: "w-big" }, "–");
  const range = h("input", { type: "range", min: "0", max: "100", value: "0", "aria-label": "Volume", class: "w-range" });
  const mute = h("button", { class: "w-btn", "aria-label": "Couper le son", title: "Couper / rétablir" }, "\uE767");
  let busy = false, muted = false;
  range.addEventListener("input", () => { val.textContent = range.value + " %"; rangeFill(range); });
  range.addEventListener("change", async () => { busy = true; try { await api("POST", "/api/volume", { level: Number(range.value) }); } catch (e) { toast(e.message, true); } busy = false; });
  mute.addEventListener("click", async () => { try { await api("POST", "/api/volume", { muted: !muted }); tick(); } catch (e) { toast(e.message, true); } });
  const card = h("div", { class: "card hw hw-vol" }, wTitle("\uE767", t("Volume")), h("div", { class: "w-row" }, mute, range, val));
  const tick = async () => {
    if (busy || document.activeElement === range) return;
    try {
      const v = await api("GET", "/api/volume");
      muted = v.muted; range.value = v.level; val.textContent = v.level + " %"; rangeFill(range);
      mute.textContent = v.muted ? "\uE74F" : "\uE767"; card.classList.toggle("muted", v.muted);
    } catch (_) {}
  };
  return { card, tick };
}

function makeMixerWidget() {
  const list = h("div", { class: "w-mixer" });
  const card = h("div", { class: "card hw hw-mixer" }, wTitle("\uE9E9", t("Mélangeur de volume")), list);
  const every = throttle(2);
  let dragging = false;
  const tick = async () => {
    if (dragging || !every()) return;
    try {
      const v = await api("GET", "/api/volume?apps=1");
      const apps = v.apps || [];
      list.replaceChildren(...(apps.length ? apps.map((a) => {
        const r = h("input", { type: "range", min: "0", max: "100", value: String(a.level), "aria-label": a.name, class: "w-range",
          onpointerdown: () => { dragging = true; }, oninput: (e) => rangeFill(e.target), onchange: async (e) => {
            dragging = false;
            try { await api("POST", "/api/volume", { app: a.name, level: Number(e.target.value) }); } catch (err) { toast(err.message, true); }
          } });
        const m = h("button", { class: "w-btn small" + (a.muted ? " on" : ""), title: a.muted ? t("Rétablir") : t("Couper"), onclick: async () => {
          try { await api("POST", "/api/volume", { app: a.name, muted: !a.muted }); tick(); } catch (err) { toast(err.message, true); }
        } }, a.muted ? "\uE74F" : "\uE767");
        rangeFill(r);
        return h("div", { class: "w-mix" }, h("span", { class: "w-mix-name", translate: "no", title: a.name }, a.name), m, r);
      }) : [h("p", { class: "help" }, "Aucune appli ne joue de son.")]));
    } catch (_) {}
  };
  return { card, tick };
}

// Touche de module : un capuchon avec son voyant (allumé = actif, rouge =
// alerte ou enregistrement). Sert à OBS et aux widgets des connexions.
function wKey(label, onclick, extra) {
  return h("button", { class: "w-key" + (extra ? " " + extra : ""), title: label, onclick }, h("i", { class: "led", "aria-hidden": "true" }), h("span", { translate: "no" }, label));
}

function makeObsWidget() {
  const scene = h("b", { class: "w-screen-val", translate: "no" }, "…");
  const recTime = h("span", { class: "w-screen-tag" }, "");
  const scenes = h("div", { class: "w-keys w-keys-sm" });
  const rec = wKey("REC", () => op("record"), "rec");
  const live = wKey(t("Direct"), () => op("stream"), "rec");
  live.dataset.mascot = "live"; // la mascotte vient montrer le direct
  const note = h("p", { class: "help", hidden: true });
  const op = async (o, body) => { try { await api("POST", "/api/obs/" + o, body || {}); setTimeout(() => tick(true), 400); } catch (e) { toast(e.message, true); } };
  const card = h("div", { class: "card hw hw-obs" }, wTitle("", "OBS"),
    h("div", { class: "w-screen" }, h("span", { class: "w-screen-lbl" }, t("Scène")), scene, recTime),
    h("div", { class: "w-keys" }, rec, live), scenes, note);
  let sig = null;
  const every = throttle(4);
  const tick = async (force) => {
    const withScenes = force === true || every();
    try {
      const o = await api("GET", "/api/obs" + (withScenes ? "?scenes=1" : ""));
      note.hidden = !o.off && o.connected;
      note.textContent = o.off ? t("Connexion OBS à activer : page Connexions.") : t("OBS est fermé.");
      scene.textContent = o.scene || "—";
      rec.classList.toggle("on", !!o.recording); live.classList.toggle("on", !!o.streaming);
      recTime.textContent = o.recording ? "● REC" : o.streaming ? "● LIVE" : "";
      card.classList.toggle("off", !o.connected);
      if (withScenes && o.scenes) {
        const s2 = o.scenes.join("|") + "#" + o.scene;
        if (s2 !== sig) {
          sig = s2;
          scenes.replaceChildren(...o.scenes.slice(0, 12).map((n) => { const k = wKey(n, () => op("scene", { scene: n })); k.classList.toggle("on", n === o.scene); return k; }));
        }
      }
    } catch (_) {}
  };
  return { card, tick };
}

function makeVarWidget(opts) {
  const name = (opts && opts.name) || "";
  const val = h("b", { class: "w-big", translate: "no" }, "–");
  const sub = h("small", { class: "help" }, "");
  const card = h("div", { class: "card hw hw-var" }, wTitle("\uE8EC", (opts && opts.label) || name || t("Variable")), val, sub);
  const tick = async () => {
    if (!name) { val.textContent = "?"; sub.textContent = t("Choisir la variable : Modifier la page, ⚙ sur le widget."); return; }
    try {
      const v = await api("GET", "/api/vars?name=" + encodeURIComponent(name));
      val.textContent = v.found ? (v.value.length > 80 ? v.value.slice(0, 80) + "…" : v.value || "—") : "—";
      sub.textContent = v.found ? ago(v.at) : t("Pas encore de valeur : étape « Définir une variable », case « Garder ».");
    } catch (_) {}
  };
  return { card, tick };
}

function makeTimerWidget(opts) {
  const mins = Math.max(1, parseFloat((opts && opts.minutes) || "5") || 5);
  let total = mins * 60, left = total, end = 0, timer = 0;
  const disp = h("b", { class: "w-big w-time" }, "");
  const go = h("button", { class: "w-btn", "aria-label": "Démarrer ou mettre en pause" }, "\uE768");
  const reset = h("button", { class: "w-btn", "aria-label": "Remettre à zéro" }, "\uE72C");
  const fmt = (s) => { s = Math.max(0, Math.ceil(s)); const m = Math.floor(s / 60); return (m >= 60 ? Math.floor(m / 60) + ":" + String(m % 60).padStart(2, "0") : m) + ":" + String(s % 60).padStart(2, "0"); };
  const paint = () => { setLcdTime(disp, fmt(end ? (end - Date.now()) / 1000 : left)); go.textContent = end ? "\uE769" : "\uE768"; };
  const stop = () => { clearInterval(timer); timer = 0; keepAwake(disp, false); };
  go.addEventListener("click", () => {
    if (end) { left = (end - Date.now()) / 1000; end = 0; stop(); }
    else {
      if (left <= 0) left = total;
      end = Date.now() + left * 1000; keepAwake(disp, true);
      timer = setInterval(() => {
        if (Date.now() >= end) {
          end = 0; left = 0; stop(); paint();
          card.classList.add("ring"); setTimeout(() => card.classList.remove("ring"), 6000);
          toast(t("Minuteur terminé."));
          return;
        }
        paint();
      }, 250);
    }
    paint();
  });
  reset.addEventListener("click", () => { end = 0; stop(); left = total; paint(); });
  const presets = h("div", { class: "w-chips" }, [1, 5, 10, 25].map((m) => h("button", { class: "w-chip", onclick: () => { end = 0; stop(); total = left = m * 60; paint(); } }, m + " min")));
  const card = h("div", { class: "card hw hw-timer" }, wTitle("\uE916", t("Minuteur")), h("div", { class: "w-row" }, disp, go, reset), presets);
  paint();
  // Le même minuteur, vu en grand.
  const big = {
    get: () => ({ end, left, total }), toggle: () => go.click(), reset: () => reset.click(),
    set: (s) => { end = 0; stop(); total = left = s; paint(); },
    add: (s) => { if (end) end += s * 1000; else left = Math.max(0, left) + s; total = Math.max(total, end ? (end - Date.now()) / 1000 : left); paint(); },
  };
  return { card, tick: () => {}, timer: big };
}

const WEATHER_ICONS = (c) => (c === 0 ? "\u2600\uFE0F" : c <= 2 ? "\u26C5" : c === 3 ? "\u2601\uFE0F" : c <= 48 ? "\uD83C\uDF2B\uFE0F" : c <= 67 || (c >= 80 && c <= 82) ? "\uD83C\uDF27\uFE0F" : c <= 77 || c === 85 || c === 86 ? "\u2744\uFE0F" : "\u26C8\uFE0F");
function makeWeatherWidget(opts) {
  const city = (opts && opts.city) || "";
  const icon = h("span", { class: "w-emoji", "aria-hidden": "true" }, "");
  const temp = h("b", { class: "w-big" }, "–");
  const sub = h("small", { class: "help" }, "");
  const place = h("span", { translate: "no" }, city || t("Météo"));
  const card = h("div", { class: "card hw hw-weather" }, h("div", { class: "w-title" }, h("span", { class: "ico", "aria-hidden": "true" }, "\uE9CA"), place), h("div", { class: "w-row" }, icon, temp), sub);
  const every = throttle(120); // toutes les 5 minutes
  const tick = async () => {
    if (!every()) return;
    if (!city) { sub.textContent = t("Choisir la ville : Modifier la page, ⚙ sur le widget."); return; }
    try {
      const w = await api("GET", "/api/weather?city=" + encodeURIComponent(city));
      place.textContent = w.city; icon.textContent = WEATHER_ICONS(w.code);
      temp.textContent = Math.round(w.temp) + "°";
      sub.textContent = `${w.cond} · ${Math.round(w.min)}° / ${Math.round(w.max)}° · ${t("pluie")} ${Math.round(w.rain)} %`;
    } catch (e) { sub.textContent = t("Météo indisponible pour l'instant."); sub.title = e.message; }
  };
  return { card, tick };
}

function makeClipWidget() {
  const list = h("div", { class: "w-clips" });
  const card = h("div", { class: "card hw hw-clip" }, wTitle("\uE77F", t("Presse-papier")), list);
  const every = throttle(2);
  let sig = null;
  const tick = async () => {
    if (!every()) return;
    try {
      const all = (await api("GET", "/api/clip")) || [];
      const items = all.filter((c) => c.text).slice(0, 4);
      const s = items.map((c) => c.id).join("|");
      if (s === sig) return;
      sig = s;
      list.replaceChildren(...(items.length ? items.map((c) => h("button", { class: "w-clip", title: t("Recopier"), translate: "no", onclick: async () => {
        try { await api("POST", `/api/clip/${c.id}/copy`); toast(t("Copié.")); } catch (e) { toast(e.message, true); }
      } }, c.text.replace(/\s+/g, " ").slice(0, 90))) : [h("p", { class: "help" }, moduleOn("clipboard") ? t("Rien de copié pour l'instant.") : t("Historique du presse-papier masqué (Réglages › Fonctionnalités)."))]));
    } catch (_) {}
  };
  return { card, tick };
}

function makeNetWidget() {
  const down = h("b", {}, "–"), up = h("b", {}, "–"), sub = h("small", { class: "help", translate: "no" }, "");
  const rate = (b) => (b < 0 ? "–" : b >= 1e6 ? (b / 1e6).toFixed(b >= 1e7 ? 0 : 1) + " Mo/s" : Math.round(b / 1e3) + " ko/s");
  const card = h("div", { class: "card hw hw-net" }, wTitle("\uE968", t("Réseau")),
    h("div", { class: "w-rates" }, h("span", { class: "w-rate" }, h("span", { class: "w-arrow" }, "↓"), down), h("span", { class: "w-rate" }, h("span", { class: "w-arrow" }, "↑"), up)), sub);
  const tick = async () => {
    try {
      const n = await api("GET", "/api/net");
      down.textContent = rate(n.down); up.textContent = rate(n.up);
      sub.textContent = [n.ssid, n.ip].filter(Boolean).join(" · ");
    } catch (_) {}
  };
  return { card, tick };
}
// Batteries des souris, claviers, casques et manettes sans fil, lues sans
// logiciel du fabricant. Grisé : appareil éteint ou endormi (dernier niveau).
const BATT_ICONS = { mouse: "", keyboard: "", headset: "", gamepad: "", other: "" };
function makeBatteriesWidget() {
  const list = h("div", { class: "w-batts" }, h("p", { class: "help" }, "Recherche des appareils…"));
  const on = () => !!(S.data && S.data.config && S.data.config.batteryAlert);
  const bell = h("button", { class: "w-bell", "aria-pressed": String(on()), title: "Prévenir sous 15 %", "aria-label": "Prévenir sous 15 %",
    onclick: async () => {
      const v = !on();
      if (await saveConfig({ batteryAlert: v })) { bell.setAttribute("aria-pressed", String(v)); toast(v ? t("Une notification préviendra sous 15 %.") : t("Plus d'alerte de batterie.")); }
    } }, "");
  const title = wTitle("", t("Batteries"));
  title.append(bell);
  const card = h("div", { class: "card hw hw-batt" }, title, list);
  let low = 15;
  const row = (d) => {
    const lvl = d.level < 0 ? null : d.level;
    const charging = d.charging && d.connected;
    const state = [d.name, !d.connected ? t("hors ligne") : d.full ? t("chargé") : charging ? t("en charge") : "", d.approx ? t("Niveau estimé") : ""].filter(Boolean).join(" · ");
    return h("div", { class: "w-batt" + (d.connected ? "" : " off") + (charging ? " charging" : "") + (lvl !== null && lvl <= low && !d.charging ? " low" : ""), title: state },
      h("span", { class: "ico", "aria-hidden": "true" }, charging ? "" : BATT_ICONS[d.kind] || BATT_ICONS.other),
      h("span", { class: "w-batt-name", translate: "no" }, d.name),
      h("span", { class: "w-batt-bar", "aria-hidden": "true" }, h("i", { style: { width: (lvl ?? 0) + "%" } })),
      h("b", {}, lvl === null ? "–" : [(d.approx ? "≈" : "") + lvl, h("small", {}, "%")]));
  };
  const tick = async () => {
    try {
      const r = await api("GET", "/api/batteries");
      low = r.low || 15;
      bell.setAttribute("aria-pressed", String(on()));
      const devs = r.devices || [];
      list.replaceChildren(...(devs.length ? devs.map(row)
        : [h("p", { class: "help" }, "Aucun appareil sans fil trouvé. Sont pris en charge : souris et claviers Logitech (récepteur ou câble), et tout appareil Bluetooth dont Windows connaît la batterie (casques, manettes…).")]));
    } catch (_) {}
  };
  return { card, tick };
}

// Tailles : « CxR » (colonnes × rangées, jusqu'à 12 × 4), ou les noms
// d'origine (s, w, b : 1×1, 2×1, 2×2 ; l, xl : toute la ligne sur 1 ou 2
// rangées), gardés tels quels quand ils correspondent. La largeur se plie aux
// colonnes réelles de la page : un widget de 6 cases sur une page de 4 prend
// toute la ligne, et retrouve ses 6 cases si la page s'élargit.
const SIZE_ALIAS = { s: [1, 1], w: [2, 1], b: [2, 2], l: [99, 1], xl: [99, 2] };
function parseWSize(v) {
  if (SIZE_ALIAS[v]) return SIZE_ALIAS[v];
  const m = /^(\d{1,2})x([1-4])$/.exec(v || "");
  return m ? [Math.max(1, Math.min(12, +m[1])), +m[2]] : SIZE_ALIAS.w;
}
function wSizeName(c, r, cols) {
  if (c >= cols) return r === 1 ? "l" : r === 2 ? "xl" : "12x" + r;
  for (const [k, [ac, ar]] of Object.entries(SIZE_ALIAS)) if (ac === c && ar === r) return k;
  return c + "x" + r;
}
function wSizeLabel(c, r, cols) {
  const wide = c >= cols ? t("Toute la ligne") : c + " " + (c > 1 ? t("cases") : t("case"));
  return r > 1 ? wide + " × " + r + " " + t("rangées") : wide;
}
const gridColCount = (grid) => getComputedStyle(grid).gridTemplateColumns.split(" ").filter(Boolean).length || 4;
// Place chaque widget selon les colonnes réelles. La classe size-* sert à la
// mise en page du contenu (étroit, large, haut) ; la taille vraie est en style.
function fitWidgets(grid) {
  if (!grid || !grid.isConnected) return;
  const cols = gridColCount(grid);
  // Toutes les rangées ont au moins la hauteur d'une touche : un widget d'une
  // case est aussi haut qu'une touche, un widget de 3 rangées couvre 3 touches.
  const colW = parseFloat(getComputedStyle(grid).gridTemplateColumns) || 0;
  const rows = colW > 0 ? `minmax(${Math.round(colW * 0.92)}px, auto)` : "";
  if (grid.style.gridAutoRows !== rows) grid.style.gridAutoRows = rows;
  for (const cell of grid.querySelectorAll(":scope > .wcell[data-size]")) {
    const [c, r] = parseWSize(cell.dataset.size);
    const ec = Math.min(c, cols), full = ec >= cols;
    cell.style.gridColumn = full ? "1 / -1" : "span " + ec;
    cell.style.gridRow = r > 1 ? "span " + r : "";
    const cls = "size-" + (full ? (r >= 2 ? "xl" : "l") : ec === 1 ? "s" : r >= 2 ? "b" : "w");
    if (!cell.classList.contains(cls)) { cell.classList.remove("size-s", "size-w", "size-b", "size-l", "size-xl"); cell.classList.add(cls); }
    cell.classList.toggle("r1", r === 1);
    cell.style.setProperty("--wig", Math.min(0.6, 1.2 / Math.max(ec, r)).toFixed(2) + "deg");
  }
}
// Préréglages du menu de taille (la poignée permet toutes les autres).
const WIDGET_SIZES = [["s", "Petit", 1, 1], ["w", "Moyen", 2, 1], ["b", "Grand", 2, 2], ["l", "Bandeau (toute la ligne)", 4, 1], ["xl", "Très grand (toute la ligne, 2 rangées)", 4, 2]];
function sizeShape(w, hh) {
  return h("span", { class: "wshape", "aria-hidden": "true" }, [0, 1].flatMap((r) => [0, 1, 2, 3].map((c) => h("i", { class: r < hh && c < w ? "on" : "" }))));
}
// Glisser le coin d'un widget : le cadre s'aimante à la grille, case par case,
// et annonce la taille qu'il prendra ; on lâche, il la prend.
function startWidgetResize(cell, page, item, e) {
  e.preventDefault(); e.stopPropagation();
  const grid = cell.parentElement;
  const cs = getComputedStyle(grid);
  const cols = gridColCount(grid);
  const gap = parseFloat(cs.columnGap) || 18, rgap = parseFloat(cs.rowGap) || 20;
  const g = grid.getBoundingClientRect();
  const colW = (g.width - gap * (cols - 1)) / cols;
  const r0 = cell.getBoundingClientRect(), x0 = e.clientX, y0 = e.clientY;
  const before = (page.sizes || {})[item] || "w";
  const [, r0rows] = parseWSize(before);
  const key = grid.querySelector(".launch-cell:not(.wcell)");
  const rowH = key ? key.getBoundingClientRect().height : (r0.height - (r0rows - 1) * rgap) / r0rows;
  const startCol = Math.max(0, Math.min(cols - 1, Math.round((r0.left - g.left) / (colW + gap))));
  let size = before, px = x0, py = y0, raf = 0;
  const frame = h("div", { class: "wresize-frame" }, h("span", {}));
  document.body.append(frame);
  cell.classList.add("resizing");
  cell.draggable = false; // pas de déplacement pendant qu'on agrandit
  try { e.target.setPointerCapture(e.pointerId); } catch (_) {}
  // Étendue voulue en cases, d'après la taille du cadre (l'arrondi se fait au
  // milieu d'une case) ; le bord droit de la page vaut « toute la ligne ».
  const spanFor = () => {
    const w = r0.width + px - x0, hh = r0.height + py - y0;
    let c = Math.max(1, Math.min(cols, Math.round((w + gap) / (colW + gap))));
    if (px > g.right - colW * 0.25) c = cols;
    const r = Math.max(1, Math.min(4, Math.round((hh + rgap) / (rowH + rgap))));
    return [c, r];
  };
  const draw = () => {
    raf = 0;
    const [c, r] = spanFor();
    size = wSizeName(c, r, cols);
    const left = c >= cols ? g.left : startCol + c > cols ? g.left + (cols - c) * (colW + gap) : r0.left;
    frame.style.transform = `translate(${left}px, ${r0.top}px)`;
    frame.style.width = (c * colW + (c - 1) * gap) + "px";
    frame.style.height = (r * rowH + (r - 1) * rgap) + "px";
    frame.firstChild.textContent = wSizeLabel(c, r, cols);
  };
  const move = (ev) => { px = ev.clientX; py = ev.clientY; if (!raf) raf = requestAnimationFrame(draw); };
  const up = async () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
    window.removeEventListener("pointercancel", up);
    if (raf) cancelAnimationFrame(raf);
    frame.remove();
    cell.classList.remove("resizing");
    cell.draggable = true;
    if (size !== before) await savePages(pages().map((p) => (p.id === page.id ? { ...p, sizes: { ...(p.sizes || {}), [item]: size } } : p)));
  };
  draw();
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
  window.addEventListener("pointercancel", up);
}
S.widgetTicks = [];

const mediaTime = (ms) => {
  const s = Math.floor(ms / 1000), h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), ss = String(s % 60).padStart(2, "0");
  return h ? h + ":" + String(m).padStart(2, "0") + ":" + ss : m + ":" + ss;
};

function makeMediaWidget() {
  // Titre en grand, artiste dessous (sans le nom du lecteur), puis la barre de
  // lecture et trois touches de transport. Sur une case étroite, l'essentiel.
  const title = h("strong", { translate: "no" }, "…"), sub = h("span", { translate: "no" }, "");
  const play = h("button", { class: "hw-btn main", "aria-label": "Lecture ou pause", title: "Lecture ou pause", onclick: () => op("playpause") }, "");
  const op = async (o) => { try { await api("POST", "/api/media/" + o); } catch (e) { toast(e.message, true); } setTimeout(tick, 350); setTimeout(tick, 1300); };
  const cur = h("span", { class: "hw-t" }, "0:00"), dur = h("span", { class: "hw-t" }, "0:00");
  const fill = h("i", {}), bar = h("span", { class: "hw-progress" }, fill);
  const pos = h("div", { class: "hw-pos", hidden: true }, cur, bar, dur);
  const tick = async () => {
    try {
      const m = await api("GET", "/api/media");
      title.textContent = m.title || (m.error ? t("Rien en lecture") : t("Lecture en cours"));
      sub.textContent = m.artist || "";
      sub.hidden = !m.artist;
      play.textContent = m.playing ? "" : "";
      card.classList.toggle("playing", !!m.playing);
      card.classList.toggle("music", !!(m.playing && m.music));
      card.dataset.track = m.title || "";
      stuck.hidden = !m.stuck;
      st = { pos: m.positionMs || 0, dur: m.durationMs || 0, playing: !!m.playing, at: performance.now() };
      card.classList.toggle("guess", !!m.guess);
      paint();
      if ((m.art || "") !== artId) {
        artId = m.art || "";
        if (artURL) { URL.revokeObjectURL(artURL); artURL = ""; }
        if (artId) {
          try {
            const r = await fetch("/api/media/art?v=" + artId, { headers: { "X-Declic-Secret": SECRET } });
            if (r.ok) artURL = URL.createObjectURL(await r.blob());
          } catch (_) {}
        }
        art.style.backgroundImage = artURL ? `url(${artURL})` : "";
        art.classList.toggle("has-art", !!artURL);
      }
    } catch (_) {}
  };
  // La position avance ici chaque seconde entre deux relevés (toutes les 2,5 s).
  let st = null;
  const paint = () => {
    pos.hidden = !(st && st.dur > 0);
    if (pos.hidden) return;
    const p = Math.min(st.dur, st.pos + (st.playing ? performance.now() - st.at : 0));
    fill.style.width = Math.min(100, (100 * p) / st.dur).toFixed(2) + "%";
    setLcdTime(cur, mediaTime(p)); setLcdTime(dur, mediaTime(st.dur));
  };
  let shown = false;
  const clock = setInterval(() => {
    if (card.isConnected) shown = true;
    else if (shown) return clearInterval(clock);
    if (!document.hidden && card.isConnected) paint();
  }, 1000);
  let artId = "", artURL = "";
  const stuck = h("button", { class: "btn small hw-stuck", hidden: true, title: t("Le service de lecture de Windows ne répond plus : titres et commandes sont limités. Le relancer prend quelques secondes, rien ne s'arrête."), onclick: async () => {
    stuck.disabled = true; stuck.textContent = t("Relance…");
    try { await api("POST", "/api/media/repair"); toast(t("Lecture de Windows relancée.")); } catch (e) { toast(e.message, true); }
    stuck.disabled = false; stuck.textContent = t("Windows bloqué : relancer");
    setTimeout(tick, 1500);
  } }, t("Windows bloqué : relancer"));
  const art = h("span", { class: "hw-art", "aria-hidden": "true" }, "");
  const card = h("div", { class: "card hw hw-media" },
    h("div", { class: "hw-now" }, art, h("div", { class: "hw-meta" }, title, sub, stuck)),
    h("div", { class: "hw-transport" }, pos,
      h("div", { class: "hw-ctl" },
        h("button", { class: "hw-btn", "aria-label": "Précédent", title: "Précédent", onclick: () => op("prev") }, ""),
        play,
        h("button", { class: "hw-btn", "aria-label": "Suivant", title: "Suivant", onclick: () => op("next") }, ""))));
  return { card, tick };
}

// Jeu en cours : durée, charge du PC, micro, sons, capture et film.
function makeGameWidget() {
  const name = h("strong", { translate: "no" }), time = h("span", { class: "help" });
  const nums = h("div", { class: "w-game-nums" });
  const act = (op, icon, label) => h("button", { class: "w-btn", title: label, "aria-label": label, onclick: async () => {
    try {
      const r = await api("POST", "/api/game/" + op);
      if (r.file) toast(t("Enregistré :") + " " + r.file);
      tick();
    } catch (e) { toast(e.message, true); }
  } }, icon);
  const mic = act("mic", "\uE720", t("Couper ou rétablir le micro")), rec = act("record", "\uE7C8", t("Filmer l'écran")), shot = act("shot", "\uE722", t("Capturer l'écran"));
  const card = h("div", { class: "card hw hw-game" }, wTitle("\uE7FC", t("Jeu")), h("div", { class: "w-game-head" }, name, time), nums, h("div", { class: "w-game-acts" }, mic, shot, rec));
  const tick = async () => {
    try {
      const g = await api("GET", "/api/game");
      name.textContent = g.name || t("Aucun jeu en plein écran");
      time.textContent = g.since ? gameTime(g.since) : "";
      const p = g.perf;
      nums.replaceChildren(...[["CPU", p.cpu], ["GPU", p.gpu], ["RAM", p.ram]].map(([l, v]) => h("span", { class: v >= 90 ? "hot" : "" }, h("small", {}, l), h("b", {}, v < 0 ? "–" : v + " %"))));
      mic.classList.toggle("on", g.micOff); mic.textContent = g.micOff ? "\uEC54" : "\uE720";
      rec.classList.toggle("on", g.rec);
    } catch (_) {}
  };
  return { card, tick };
}
function gameTime(since) {
  const m = Math.max(0, Math.round((Date.now() - since) / 60000));
  return m < 60 ? m + " min" : Math.floor(m / 60) + " h " + String(m % 60).padStart(2, "0");
}

function makePerfWidget() {
  const g = {};
  const card = h("div", { class: "card hw hw-perf" },
    ...[["cpu", "Processeur"], ["gpu", "Graphique"], ["ram", "Mémoire"], ["disk", "Disque"]].map(([k, l]) => {
      const bar = h("i", {}), val = h("b", {}, "–"), sub = h("small", {}, "");
      const el = h("div", { class: "hw-gauge hw-" + k }, h("span", { class: "lbl" }, l), h("span", { class: "lbl lbl-s", "aria-hidden": "true" }, { cpu: "CPU", gpu: "GPU", ram: "RAM", disk: "SSD" }[k]), val, h("span", { class: "hw-bar" }, bar), sub);
      g[k] = { bar, val, sub, el };
      return el;
    }));
  const tick = async () => {
    try {
      const p = await api("GET", "/api/perf");
      const num = (x) => (x >= 20 ? String(Math.round(x)) : x.toFixed(1));
      const set = (k, v, sub, color) => {
        const x = g[k];
        if (v < 0) x.val.textContent = "–"; else x.val.replaceChildren(String(v), h("small", {}, "%"));
        x.bar.style.width = (v < 0 ? 0 : v) + "%";
        x.el.classList.toggle("hot", !color && v >= 85);
        x.sub.textContent = sub || "";
      };
      set("cpu", p.cpu);
      set("gpu", p.gpu, p.gpu < 0 ? t("indisponible") : "");
      set("ram", p.ram, p.ramTotal ? `${num(p.ramUsed)}/${num(p.ramTotal)} ${t("Go")}` : "");
      set("disk", p.diskTotal ? Math.round(100 - (p.diskFree * 100) / p.diskTotal) : -1, p.diskTotal ? `${num(p.diskFree)} ${t("Go")} ${t("libres")}` : "", "#007aff");
    } catch (_) {}
  };
  return { card, tick };
}

function makeAppsWidget() {
  const row = h("div", { class: "hw-apps-row" });
  const card = h("div", { class: "card hw hw-apps" }, wTitle("\uE71D", t("Applis récentes")), row);
  let n = 0, sig = null;
  const tick = async () => {
    if (n++ % 4) return; // toutes les 10 s
    try {
      const list = await api("GET", "/api/launcher/recents");
      const s = list.map((x) => x.id).join("|");
      if (s === sig) return;
      sig = s;
      row.replaceChildren(...(list.length ? list.slice(0, 8).map((it) => {
        const ico = h("span", { class: "hw-app-ico", "aria-hidden": "true" }, "\uE71D");
        iconBlob(it.id).then((u) => { if (u) ico.replaceChildren(h("img", { src: u, alt: "" })); });
        return h("button", { class: "hw-app", title: it.title, onclick: async () => {
          try { await api("POST", "/api/launcher/run", { id: it.id, action: "open" }); } catch (e) { toast(e.message, true); }
        } }, ico, h("span", { translate: "no" }, it.title));
      }) : [h("p", { class: "help" }, "Les applis ouvertes depuis la recherche apparaîtront ici.")]));
    } catch (_) {}
  };
  return { card, tick };
}

// Deux familles de widgets : les écrans (une valeur qui vit : lecture,
// performances, batteries, heure…) et les modules qu'on manipule (volume,
// OBS, connexions…). Les écrans voisins se soudent en un seul.
// Ce qui affiche (rangé sous « Affichage » dans le menu d'ajout) et ce qu'on
// manipule (« Commandes ») ; les deux sont dessinés comme des écrans.
const DISPLAY_WIDGETS = new Set(["media", "perf", "batteries", "clock", "date", "weather", "net", "var", "timer"]);
const LCD_WIDGETS = new Set([...DISPLAY_WIDGETS, "volume", "mixer", "obs", "clip", "game"]);
// Tout est écran, sauf les applis récentes (leurs vraies icônes, comme des touches).
const isLcdWidget = (kind) => LCD_WIDGETS.has(kind) || kind.startsWith("p.");
function joinScreens(grid) {
  if (!grid || !grid.isConnected) return;
  const cells = [...grid.querySelectorAll(":scope > .wcell")];
  cells.forEach((c) => c.classList.remove("join-l", "join-r", "join-t", "join-b"));
  if (grid.classList.contains("editing")) return;
  const cs = getComputedStyle(grid);
  const gx = parseFloat(cs.columnGap) || 16, gy = parseFloat(cs.rowGap) || 20;
  grid.style.setProperty("--gx", gx + "px"); grid.style.setProperty("--gy", gy + "px");
  // Deux écrans voisins de même couleur se soudent (affichage ou commandes) ;
  // une autre couleur les garde à part.
  const lcd = cells.filter((c) => c.classList.contains("lcd")).map((c) => [c, c.getBoundingClientRect()]);
  for (const [a, ra] of lcd) {
    for (const [b, rb] of lcd) {
      if (a === b || (a.dataset.scr || "") !== (b.dataset.scr || "")) continue;
      if (Math.abs(ra.top - rb.top) <= 1 && Math.abs(ra.height - rb.height) <= 1 && Math.abs(rb.left - ra.right - gx) <= 2) { a.classList.add("join-r"); b.classList.add("join-l"); }
      if (Math.abs(ra.left - rb.left) <= 1 && Math.abs(ra.width - rb.width) <= 1 && Math.abs(rb.top - ra.bottom - gy) <= 2) { a.classList.add("join-b"); b.classList.add("join-t"); }
    }
  }
}
function layoutGrid(grid) { fitWidgets(grid); joinScreens(grid); }
function watchScreens(grid) {
  fitWidgets(grid);
  if (!window.ResizeObserver) { requestAnimationFrame(() => layoutGrid(grid)); return; }
  S.joinRO = S.joinRO || new ResizeObserver((es) => es.forEach((e) => layoutGrid(e.target)));
  S.joinRO.disconnect();
  S.joinRO.observe(grid);
  requestAnimationFrame(() => layoutGrid(grid));
}

// Ce que la vue en grand (widget-big.js) demande à l'éditeur.
const bigHost = {
  api, toast,
  art: async (id) => { const r = await fetch("/api/media/art?v=" + id, { headers: { "X-Declic-Secret": SECRET } }); return r.ok ? URL.createObjectURL(await r.blob()) : ""; },
  clips: async () => ((await api("GET", "/api/clip")) || []).filter((c) => c.text),
  copy: async (c) => { await api("POST", `/api/clip/${c.id}/copy`); toast(t("Copié.")); },
  mascot: () => (S.data?.config?.mascotRoam || "some") !== "off",
  locked: () => launcherEdit,
};
// Une page entière pour un seul widget (« Affichage » dans la barre de la
// page). Le minuteur garde son décompte quand on change de page.
const FULL_WIDGETS = () => (window.WidgetBig ? [...Object.keys(WIDGETS).filter((k) => !WIDGETS[k].plugin && WidgetBig.has(k === "game" ? "perf" : k)), ...pluginWidgetList().map((w) => w.id)] : []);
const isPluginKind = (k) => k.startsWith("p.");
// Le nom d'un widget en plein. Celui d'une connexion absente ou désactivée
// reste choisi : la page l'explique, et revient avec elle.
function fullName(k) {
  if (!isPluginKind(k)) return WIDGETS[k].name;
  const w = pluginWidgetList().find((x) => x.id === k);
  return w ? w.name + " (" + w.plugin + ")" : t("Connexion indisponible") + " (" + k.slice(2).split(".")[0] + ")";
}
const fullTimers = {};
const IDLE_CHOICES = [0, 1, 5, 15, 30];
const fullOptions = (sel) => [...new Set([...FULL_WIDGETS(), ...(sel ? [sel] : [])])].map((k) => h("option", { value: "w:" + k, selected: sel === k, translate: isPluginKind(k) ? "no" : null }, fullName(k)));
// Nouvelle page : son nom, et ce qu'elle montre.
function newPageDialog(name, done) {
  const input = h("input", { type: "text", value: name, maxlength: "40", "aria-label": "Nom de la page" });
  const kinds = moduleOn("widgets") && FULL_WIDGETS().length;
  const which = kinds ? h("select", { "aria-label": "Widget en plein" }, fullOptions("media")) : null;
  const radio = (v, title, sub, extra) => h("label", { class: "page-kind" }, h("input", { type: "radio", name: "page-kind", value: v, checked: v === "" }),
    h("span", {}, h("strong", {}, title), h("small", {}, sub), extra));
  const box = kinds ? h("div", { class: "page-kinds" }, radio("", "Touches et widgets", "Une grille à remplir et à ranger"), radio("full", "Un seul widget, en plein", "La musique, la météo, l'heure… sur toute la page", which)) : null;
  if (which) which.addEventListener("pointerdown", () => { box.querySelector('[value="full"]').checked = true; });
  if (which) which.addEventListener("change", () => { box.querySelector('[value="full"]').checked = true; });
  const ok = () => {
    const n = input.value.trim(); if (!n) { input.focus(); return; }
    const full = box && box.querySelector('[value="full"]').checked ? which.value : "";
    closeDialog(); done(n, full);
  };
  input.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); ok(); } });
  openDialog(h("div", { class: "dlg" }, h("h2", {}, "Nouvelle page"), h("label", { class: "field" }, h("span", {}, "Nom de la page"), input), box,
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: closeDialog }, "Annuler"), h("button", { class: "btn primary", onclick: ok }, "Créer la page"))));
  input.focus(); input.select();
}
function pageFull(page) {
  const k = moduleOn("widgets") && page && page.full ? page.full.slice(2) : "";
  return FULL_WIDGETS().includes(k) || (window.WidgetBig && isPluginKind(k)) ? k : "";
}
function fullWidget(page, kind) {
  const opts = (page.wopts || {})["w:" + kind] || {}, slot = h("div", { class: "full-slot" });
  const id = page.id + JSON.stringify(opts);
  const timer = kind === "timer" ? (fullTimers[id] = fullTimers[id] || makeTimerWidget(opts).timer) : null;
  return { slot, show: () => WidgetBig.mount(slot, { kind: kind === "game" ? "perf" : kind, title: fullName(kind), opts, timer, idle: page.idle || 0 }, bigHost) };
}
// Une case de page qui contient un widget.
function widgetCell(item, page, edit) {
  const kind = item.slice(2);
  const pw = kind.startsWith("p.") ? pluginWidgetList().find((x) => x.id === kind) : null;
  const def = pw ? { name: pw.name, make: () => makePluginWidget(kind.slice(2), pw.icon) } : WIDGETS[kind];
  if (!def) return null;
  const size = (page.sizes || {})[item] || "w";
  const opts = (page.wopts || {})[item] || {};
  const w = def.make(opts);
  const [sc, sr] = parseWSize(size);
  const cell = h("div", { class: "launch-cell wcell size-" + (sc >= 99 ? (sr > 1 ? "xl" : "l") : sc === 1 ? "s" : sr > 1 ? "b" : "w") + (isLcdWidget(kind) ? " lcd" : " ctl") + (DISPLAY_WIDGETS.has(kind) ? " disp" : ""), "data-id": item, "data-size": size,
    "data-scr": isLcdWidget(kind) && SCREEN_COLORS.some((c) => c[0] === opts.scr) ? opts.scr : null,
    oncontextmenu: (e) => { if (e.target.closest("input, textarea")) return; e.preventDefault(); widgetMenu(e, page, item, def, isLcdWidget(kind)); } }, w.card);
  S.widgetTicks.push({ card: w.card, tick: w.tick });
  if (!edit && window.WidgetBig) WidgetBig.attach(w.card, () => ({ kind: kind === "game" ? "perf" : kind, title: def.name, opts, timer: w.timer, host: bigHost }));
  if (!edit) return cell;
  // En modification : le widget reste vivant et visible, mais ne réagit plus
  // (on le déplace, on l'agrandit, on ne lance rien).
  w.card.inert = true;
  makeDraggable(cell, edit);
  cell.append(...[
    h("button", { class: "launch-remove", title: "Retirer de la page", "aria-label": "Retirer le widget « " + t(def.name) + " »", onclick: async () => {
      await savePages(pages().map((p) => (p.id === page.id ? { ...p, items: p.items.filter((x) => x !== item) } : p)));
    } }, "×"),
    def.opts ? h("button", { class: "wopts", title: "Réglages du widget", "aria-label": "Réglages du widget", onclick: () => widgetOptsDialog(page, item) }, "\uE713") : null,
    isLcdWidget(kind) ? h("button", { class: "wscr", title: t("Couleur de l'écran"), "aria-label": t("Couleur de l'écran"), "aria-haspopup": "menu",
      onclick: (e) => widgetMenu(e, page, item, def, true) }) : null,
    h("div", { class: "wsize", role: "group", "aria-label": "Taille du widget (sur le PC)" }, WIDGET_SIZES.map(([v, l, cw, ch]) => h("button", { "aria-pressed": String(size === v), title: t(l), "aria-label": t(l), onclick: async () => {
      await savePages(pages().map((p) => (p.id === page.id ? { ...p, sizes: { ...(p.sizes || {}), [item]: v } } : p)));
    } }, sizeShape(cw, ch)))),
    h("span", { class: "wresize", role: "presentation", title: t("Glisser pour changer la taille"), onpointerdown: (e) => startWidgetResize(cell, page, item, e) })].filter(Boolean));
  return cell;
}

// Les widgets visibles se mettent à jour toutes les 2,5 s.
function startWidgetTicks() {
  clearInterval(S.hwTimer);
  const run = () => {
    if (S.tab !== "launcher" || document.hidden) return;
    S.widgetTicks = S.widgetTicks.filter((w) => w.card.isConnected);
    // Un widget dont la réponse tarde n'en demande pas une autre par-dessus.
    S.widgetTicks.forEach((w) => {
      if (w.busy && Date.now() - w.busy < 15000) return;
      const mine = (w.busy = Date.now());
      Promise.resolve().then(w.tick).catch(() => {}).then(() => { if (w.busy === mine) w.busy = 0; });
    });
  };
  S.hwTimer = setInterval(run, 2500);
  setTimeout(run, 50);
}

function addWidgetMenu(page) {
  for (const pw of pluginWidgetList()) if (!WIDGETS[pw.id]) WIDGETS[pw.id] = { name: pw.name + " (" + pw.plugin + ")", icon: pw.icon, plugin: true };
  const missing = Object.keys(WIDGETS).filter((k) => !page.items.includes("w:" + k) && (!WIDGETS[k].plugin || pluginWidgetList().some((x) => x.id === k)));
  if (!missing.length) { toast(t("Tous les widgets sont déjà sur cette page.")); return; }
  // Rangés par famille : les écrans (ce qui s'affiche), les commandes, puis
  // les widgets des connexions. Une tuile par widget, l'icône dit l'essentiel.
  const tile = (k) => h("button", { class: "wpick-tile" + (isLcdWidget(k) ? " lcd" : ""), title: t(WIDGETS[k].name), onclick: async () => {
    closeDialog();
    await savePages(pages().map((p) => (p.id === page.id ? { ...p, items: ["w:" + k, ...p.items], sizes: { ...(p.sizes || {}), ["w:" + k]: "w" } } : p)));
  } }, h("span", { class: "wpick-ico", "aria-hidden": "true" }, WIDGETS[k].icon), h("span", { class: "wpick-name" }, WIDGETS[k].name));
  const group = (label, keys) => keys.length ? [h("h3", { class: "wpick-head" }, label), h("div", { class: "wpick" }, keys.map(tile))] : [];
  openDialog(h("div", { class: "dlg dlg-wpick" }, h("h2", {}, "Ajouter un widget"),
    h("div", { class: "wpick-scroll" },
      ...group("Affichage", missing.filter((k) => DISPLAY_WIDGETS.has(k))),
      ...group("Commandes", missing.filter((k) => !DISPLAY_WIDGETS.has(k) && !WIDGETS[k].plugin)),
      ...group("Connexions", missing.filter((k) => WIDGETS[k].plugin))),
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: closeDialog }, "Annuler"))));
}

// Épingler une appli : une touche qui l'ouvre, avec sa vraie icône.
function pinAppDialog() {
  openPicker("app", async (value, it) => {
    if (!it || !it.id) return;
    try {
      const r = await api("POST", "/api/launcher/pin", { id: it.id });
      toast(r.message);
      S.data = await api("GET", "/api/state");
      S.selected = r.shortcut.id;
      setLibFilter("@apps");
      render();
    } catch (e) { toast(e.message, true); }
  });
}

// Couleurs d'écran (vert par défaut) : de quoi distinguer d'un coup d'œil
// deux groupes de widgets, ou casser une soudure.
const SCREEN_COLORS = [["", "Vert", "#c9f6cc"], ["amber", "Ambre", "#ffd28a"], ["blue", "Bleu", "#bfe6ff"],
  ["red", "Rouge", "#ffb3ad"], ["violet", "Violet", "#e2c9ff"], ["white", "Blanc", "#eef0f2"]];

async function setWidgetOpt(page, item, key, value) {
  await refreshPages();
  await savePages(pages().map((p) => {
    if (p.id !== page.id) return p;
    const o = { ...((p.wopts || {})[item] || {}) };
    if (value) o[key] = value; else delete o[key];
    return { ...p, wopts: { ...(p.wopts || {}), [item]: o } };
  }));
}

// Menu d'un widget (clic droit, ou la pastille en mode Modifier) : couleur
// de l'écran, réglages, rangement de la page.
function widgetMenu(e, page, item, def, lcd) {
  closeWidgetMenu();
  const cur = ((page.wopts || {})[item] || {}).scr || "";
  const pick = (v) => { closeWidgetMenu(); if (v !== cur) setWidgetOpt(page, item, "scr", v); };
  const menu = h("div", { class: "ctx-menu", role: "menu", "aria-label": t(def.name) },
    lcd ? h("div", { class: "ctx-head" }, "Couleur de l'écran") : null,
    lcd ? h("div", { class: "ctx-swatches", role: "group", "aria-label": t("Couleur de l'écran") },
      SCREEN_COLORS.map(([v, l, c]) => h("button", { class: "ctx-swatch", role: "menuitemradio", "aria-checked": String(cur === v), title: t(l), "aria-label": t(l),
        style: { "--sw": c }, onclick: () => pick(v) }))) : null,
    def.opts ? h("button", { class: "ctx-item", role: "menuitem", onclick: () => { closeWidgetMenu(); widgetOptsDialog(page, item); } }, "Réglages du widget…") : null,
    launcherEdit ? null : h("button", { class: "ctx-item", role: "menuitem", onclick: async () => { closeWidgetMenu(); await refreshPages(); launcherEdit = true; renderLauncher(); } }, "Modifier la page"));
  document.body.append(menu);
  // Au pointeur (ou sous la pastille), sans déborder de la fenêtre.
  const r = e.currentTarget && e.clientX === 0 && e.clientY === 0 ? e.currentTarget.getBoundingClientRect() : null;
  const x = r ? r.left : e.clientX, y = r ? r.bottom + 4 : e.clientY;
  const mw = menu.offsetWidth, mh = menu.offsetHeight;
  menu.style.left = Math.max(8, Math.min(x, innerWidth - mw - 8)) + "px";
  menu.style.top = Math.max(8, Math.min(y, innerHeight - mh - 8)) + "px";
  const first = menu.querySelector('[aria-checked="true"]') || menu.querySelector("button");
  first && first.focus();
  const items = () => [...menu.querySelectorAll("button")];
  menu.addEventListener("keydown", (k) => {
    const list = items(), i = list.indexOf(document.activeElement);
    if (k.key === "Escape") { k.preventDefault(); closeWidgetMenu(); }
    else if (k.key === "ArrowRight" || k.key === "ArrowDown") { k.preventDefault(); list[(i + 1) % list.length].focus(); }
    else if (k.key === "ArrowLeft" || k.key === "ArrowUp") { k.preventDefault(); list[(i - 1 + list.length) % list.length].focus(); }
  });
  S.ctxMenu = menu;
  setTimeout(() => {
    S.ctxOff = (ev) => { if (ev.type !== "pointerdown" || !menu.contains(ev.target)) closeWidgetMenu(); };
    ["pointerdown", "blur", "resize"].forEach((t) => window.addEventListener(t, S.ctxOff));
    document.addEventListener("scroll", S.ctxOff, true);
  }, 0);
}
function closeWidgetMenu() {
  if (S.ctxMenu) { S.ctxMenu.remove(); S.ctxMenu = null; }
  if (S.ctxOff) { ["pointerdown", "blur", "resize"].forEach((t) => window.removeEventListener(t, S.ctxOff)); document.removeEventListener("scroll", S.ctxOff, true); S.ctxOff = null; }
}

// Réglages d'un widget (ville, variable, durée…).
function widgetOptsDialog(page, item) {
  const def = WIDGETS[item.slice(2)];
  const cur = { ...((page.wopts || {})[item] || {}) };
  const inputs = def.opts.map(([k, label, ph]) => {
    const i = h("input", { type: "text", value: cur[k] || "", placeholder: ph, "aria-label": label });
    return [k, i, h("label", { class: "field" }, h("span", {}, label), i)];
  });
  openDialog(h("div", { class: "dlg" }, h("h2", {}, t(def.name)),
    ...inputs.map((x) => x[2]),
    h("div", { class: "dlg-foot" },
      h("button", { class: "btn", onclick: closeDialog }, "Annuler"),
      h("button", { class: "btn primary", onclick: async () => {
        const o = cur.scr ? { scr: cur.scr } : {};
        inputs.forEach(([k, i]) => { if (i.value.trim()) o[k] = i.value.trim(); });
        closeDialog();
        await refreshPages();
        await savePages(pages().map((p) => (p.id === page.id ? { ...p, wopts: { ...(p.wopts || {}), [item]: o } } : p)));
      } }, "Enregistrer"))));
  inputs[0] && inputs[0][1].focus();
}
