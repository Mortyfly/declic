"use strict";
/* Declic 0.2 — automatisations, galerie, presse-papier, rangement, diagnostic. */

const TRIGGER_TYPES = [
  ["startup", "Au démarrage de Declic"],
  ["time", "À une heure précise"],
  ["app_start", "Quand une appli s'ouvre"],
  ["app_stop", "Quand une appli se ferme"],
  ["usb", "Quand une clé USB ou un disque est branché"],
  ["device_on", "Quand un appareil se connecte (Bluetooth, USB…)"],
  ["device_off", "Quand un appareil se déconnecte"],
  ["wifi_on", "Quand je me connecte à un Wi-Fi"],
  ["wifi_off", "Quand je quitte un Wi-Fi"],
  ["power_ac", "Quand je branche le chargeur"],
  ["power_battery", "Quand je débranche le chargeur"],
  ["battery_low", "Quand la batterie passe sous…"],
  ["lock", "Quand je verrouille le PC"],
  ["unlock", "Quand je reviens (déverrouillage)"],
  ["idle", "Quand je suis absent depuis…"],
  ["display_on", "Quand je branche un écran"],
  ["display_off", "Quand je débranche un écran"],
  ["folder_file", "Quand un fichier arrive dans un dossier"],
  ["clipboard", "Quand je copie…"],
  ["iphone_file", "Quand un fichier arrive du téléphone"],
  ["webhook", "Quand son adresse web est appelée (webhook)"],
  ["wake", "Quand le PC sort de veille"],
  ["app_focus", "Quand une appli passe au premier plan"],
  ["interval", "Toutes les…"],
  ["online", "Quand Internet revient"],
  ["offline", "Quand Internet est perdu"],
  ["media_change", "Quand le morceau change"],
  ["battery_full", "Quand la batterie est chargée à…"],
];
const TRIGGER_HELP = {
  startup: "Avec le démarrage automatique (Réglages), cela revient à « à l'ouverture de session ».",
  usb: "La lettre du lecteur (ex. E:\\) est transmise dans {{entrée}}.",
  iphone_file: "Le chemin du fichier reçu est transmis dans {{entrée}}.",
  app_start: "Nom du programme (Gestionnaire des tâches, onglet Détails). Plusieurs possibles, séparés par des virgules. Le programme reçu est dans {{entrée}}.",
  app_stop: "Nom du programme (Gestionnaire des tâches, onglet Détails). Plusieurs possibles, séparés par des virgules.",
  device_on: "Une partie du nom de l'appareil (ex. AirPods, Manette, Casque). « Détecter » le trouve automatiquement. Le nom de l'appareil est dans {{entrée}}.",
  device_off: "Une partie du nom de l'appareil. « Détecter » : le connecter d'abord, puis le débrancher après avoir lancé la détection… ou écrire son nom.",
  wifi_on: "Nom du réseau (vide = n'importe lequel). Le nom est dans {{entrée}}.",
  wifi_off: "Nom du réseau (vide = n'importe lequel).",
  power_ac: "Pour les PC portables. Le niveau de batterie est dans {{entrée}}.",
  power_battery: "Pour les PC portables. Le niveau de batterie est dans {{entrée}}.",
  battery_low: "Une fois, au passage du seuil, sur batterie. Le niveau est dans {{entrée}}.",
  unlock: "Aussi au retour de veille, une fois le code retapé.",
  idle: "Une fois par absence : clavier et souris inutilisés pendant ce temps.",
  webhook: "Un appel (GET ou POST) à cette adresse lance le raccourci, depuis le réseau local (Stream Deck, Home Assistant, IFTTT par un relais…). Le texte envoyé (corps, ou ?input=…) est dans {{entrée}}. L'adresse est secrète : la garder pour soi.",
  wake: "Au retour de veille ou de veille prolongée, avant même le déverrouillage. La durée du sommeil (minutes) est dans {{entrée}}.",
  app_focus: "Quand la fenêtre de l'appli devient la fenêtre active : un profil par appli (touches, son, lumières…). Plusieurs programmes possibles, séparés par des virgules. Le programme est dans {{entrée}}.",
  interval: "À compter du démarrage de Declic, tant que le PC est allumé.",
  online: "Quand la connexion revient après une coupure (vérifié sur deux relevés).",
  offline: "Quand Internet ne répond plus (vérifié sur deux relevés, environ 20 secondes).",
  media_change: "Quand un nouveau morceau ou une nouvelle vidéo démarre (Spotify, navigateur…). « Artiste – Titre » est dans {{entrée}}. Filtre facultatif : un mot du titre, de l'artiste ou de l'appli.",
  battery_full: "Une fois par charge, chargeur branché. Le niveau est dans {{entrée}}.",
  folder_file: "Quand un fichier fini d'écrire y apparaît (téléchargement, capture…). Son chemin est dans {{entrée}}. Motif facultatif : *.pdf, *.jpg, facture*.",
  clipboard: "Le texte copié est dans {{entrée}} (les fichiers copiés : leurs chemins). Les mots de passe copiés depuis un gestionnaire sont ignorés.",
};

// Détection d'un appareil : photo de la liste, puis ce qui apparaît.
async function detectDevice(onPick) {
  const status = h("p", { class: "help" }, "Connecter ou brancher l'appareil maintenant (casque Bluetooth, manette, souris, clé…).");
  const found = h("div", { class: "pick-list" });
  let stop = false;
  openDialog(h("div", { class: "dlg" }, h("h2", {}, "Détecter un appareil"), status, found,
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: () => { stop = true; closeDialog(); } }, "Annuler"))));
  try { await api("POST", "/api/devices/watch"); } catch (e) { status.textContent = e.message; return; }
  const seen = new Set();
  for (let i = 0; i < 40 && !stop; i++) {
    await new Promise((r) => setTimeout(r, 1500));
    let list = [];
    try { list = await api("GET", "/api/devices/watch"); } catch (_) {}
    for (const n of list) {
      if (seen.has(n)) continue;
      seen.add(n);
      found.append(h("button", { class: "btn", style: { justifyContent: "flex-start" }, onclick: () => { stop = true; closeDialog(); onPick(n); } }, n));
    }
    if (seen.size) status.textContent = "Choisir l'appareil (le nom le plus parlant) :";
  }
  if (!stop && !seen.size) status.textContent = "Rien de nouveau détecté. Vérifier qu'il est bien connecté, ou écrire son nom à la main.";
}
const DAYS = ["L", "M", "M", "J", "V", "S", "D"];
const DAY_NAMES = ["lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi", "dimanche"];

let processCache = null;
async function processList() {
  if (!processCache) {
    try { processCache = await api("GET", "/api/processes"); } catch (_) { processCache = []; }
    setTimeout(() => (processCache = null), 15000);
  }
  return processCache;
}

// ------------------------------------------------------------ automatisations

function triggersSection(sc) {
  sc.triggers = sc.triggers || [];
  const box = h("div", { class: "card triggers" });
  const list = h("div", { style: { display: "grid", gap: "8px" } });
  const draw = () => {
    list.replaceChildren(...sc.triggers.map((t, i) => triggerRow(sc, t, i, draw)));
    if (!sc.triggers.length) list.append(h("p", { class: "help" }, "Aucune : ce raccourci se lance seulement à la demande (icône, clavier, menu, téléphone)."));
  };
  draw();
  box.append(
    h("div", { class: "triggers-head" },
      h("h3", {}, "Automatisations"),
      h("button", { class: "btn small", onclick: () => { sc.triggers.push({ type: "app_start", process: "" }); changed(sc); draw(); } }, h("span", { class: "ico" }, "\uE710"), "Ajouter")),
    list);
  return box;
}

function triggerRow(sc, t, i, redraw) {
  const row = h("div", { class: "trigger" + (t.disabled ? " off" : "") });
  if (t.disabled) row.append(h("div", { class: "trigger-paused" },
    h("span", {}, "En pause : cette automatisation ne se déclenche pas."),
    h("button", { class: "btn small primary", onclick: () => { t.disabled = false; changed(sc); redraw(); toast("Automatisation activée."); } }, "Activer")));
  const type = h("select", { "aria-label": "Type d'automatisation", onchange: (e) => {
    t.type = e.target.value;
    if (t.type === "time" && !t.time) t.time = "08:00";
    if (t.type === "folder_file" && !t.folder) t.folder = "{{téléchargements}}";
    if (t.type === "clipboard" && !t.op) t.op = "link";
    if (t.type === "webhook" && !(t.match && t.match.length >= 16)) t.match = [...crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, "0")).join("");
    changed(sc); redraw();
  } }, triggerOptions(t));
  row.append(type);

  if (t.type === "time") {
    const time = h("input", { type: "text", class: "time", value: t.time || "", placeholder: "08:30", "aria-label": "Heure",
      oninput: (e) => { t.time = e.target.value.trim(); changed(sc); } });
    const days = h("span", { class: "days", role: "group", "aria-label": "Jours" },
      DAYS.map((d, k) => {
        const n = k + 1;
        const on = !t.days || !t.days.length || t.days.includes(n);
        return h("button", { type: "button", title: DAY_NAMES[k], "aria-pressed": String(on), onclick: (e) => {
          let cur = (!t.days || !t.days.length) ? [1, 2, 3, 4, 5, 6, 7] : [...t.days];
          cur = cur.includes(n) ? cur.filter((x) => x !== n) : [...cur, n].sort();
          if (!cur.length) { toast("Au moins un jour."); return; }
          t.days = cur.length === 7 ? [] : cur;
          e.currentTarget.setAttribute("aria-pressed", String(cur.includes(n)));
          changed(sc);
        } }, d);
      }));
    row.append(time, days);
  }
  if (t.type === "app_start" || t.type === "app_stop" || t.type === "app_focus") {
    const id = "procs-" + sc.id + "-" + i;
    const dl = h("datalist", { id });
    const input = h("input", { type: "text", value: t.process || "", list: id, placeholder: "jeu.exe, autre.exe", "aria-label": "Programmes", class: t.process ? "" : "missing",
      onfocus: async () => { if (!dl.children.length) dl.append(...(await processList()).map((p) => h("option", { value: p }))); },
      oninput: (e) => { t.process = e.target.value.trim(); e.target.classList.toggle("missing", !t.process); changed(sc); } });
    row.append(input, dl);
  }
  const textIn = (key, ph, label, cls) => h("input", { type: "text", value: t[key] || "", placeholder: ph, "aria-label": label, class: cls || "",
    oninput: (e) => { t[key] = e.target.value.trim(); changed(sc); } });
  const numIn = (ph, label, unit, def) => h("span", { class: "unit-in" }, h("input", { type: "number", min: "1", value: t.level || def, "aria-label": label, style: { width: "70px" },
    oninput: (e) => { t.level = parseInt(e.target.value, 10) || 0; changed(sc); } }), unit);
  if (t.type === "device_on" || t.type === "device_off") {
    const input = textIn("match", "AirPods, Manette…", "Nom de l'appareil", t.match ? "" : "missing");
    row.append(input, h("button", { class: "btn small", onclick: () => detectDevice((n) => { t.match = n; changed(sc); redraw(); }) }, "Détecter"));
    if (!(t.match || "").trim()) row.append(h("p", { class: "warn", style: { flexBasis: "100%", margin: 0 } }, "Sans nom d'appareil, cette automatisation ne se déclenche jamais : « Détecter » le trouve."));
  }
  if (t.type === "wifi_on" || t.type === "wifi_off") {
    const input = textIn("match", "Nom du Wi-Fi (vide = tous)", "Nom du Wi-Fi");
    row.append(input, h("button", { class: "btn small", onclick: async () => {
      try { const d = await api("GET", "/api/devices"); if (!d.wifi) return toast("Pas de Wi-Fi connecté en ce moment."); t.match = d.wifi; changed(sc); redraw(); } catch (e) { toast(e.message, true); }
    } }, "Wi-Fi actuel"));
  }
  if (t.type === "battery_low") row.append(numIn("20", "Seuil de batterie", "%", 20));
  if (t.type === "idle") row.append(numIn("10", "Minutes d'absence", "minutes", 10));
  if (t.type === "interval") row.append(numIn("30", "Intervalle", "minutes", 30));
  if (t.type === "battery_full") row.append(numIn("100", "Niveau de batterie", "%", 100));
  if (t.type === "media_change") row.append(textIn("match", "Filtre (facultatif) : Spotify, un artiste…", "Filtre"));
  if (t.type === "folder_file") {
    row.append(textIn("folder", "{{téléchargements}}", "Dossier surveillé", t.folder ? "" : "missing"), textIn("match", "*.pdf (facultatif)", "Motif de fichier"));
  }
  if (t.type === "clipboard") {
    row.append(h("select", { "aria-label": "Quoi", onchange: (e) => { t.op = e.target.value; changed(sc); redraw(); } },
      [["link", "un lien"], ["text", "n'importe quel texte"], ["contains", "un texte qui contient…"], ["image", "une image"], ["files", "des fichiers (Explorateur)"]]
        .map(([v, l]) => h("option", { value: v, selected: v === (t.op || "link") }, l))));
    if (t.op === "contains") row.append(textIn("match", "mot ou phrase", "Texte recherché", t.match ? "" : "missing"));
  }
  if (t.type === "webhook") {
    let base = "";
    try { base = new URL(S.data.remoteURL).origin; } catch (_) {}
    const url = (base || "http://adresse-du-pc:" + (S.data.config.bridgePort || 8787)) + "/hook/" + (t.match || "");
    row.append(h("code", { class: "hook-url", translate: "no" }, url),
      h("button", { class: "btn small", onclick: () => { navigator.clipboard?.writeText(url).then(() => toast(window.t("Adresse copiée."))).catch(() => toast(url)); } }, "Copier"),
      h("button", { class: "btn small ghost", title: "Nouvelle adresse (l'ancienne ne marchera plus)", onclick: () => {
        t.match = [...crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, "0")).join("");
        changed(sc); redraw();
      } }, "Changer"));
    if (!moduleOn("phone")) row.append(h("p", { class: "warn", style: { flexBasis: "100%", margin: 0 } }, "Le pont du téléphone est arrêté (Réglages › Fonctionnalités) : l'adresse ne répondra pas."));
  }
  row.append(...pluginTriggerExtras(t, textIn, "fields"));
  row.append(
    h("button", { class: "icon-btn", title: t.disabled ? "Réactiver" : "Désactiver", "aria-label": t.disabled ? "Réactiver" : "Désactiver",
      onclick: () => { t.disabled = !t.disabled; changed(sc); redraw(); } }, t.disabled ? "\uE768" : "\uE769"),
    h("button", { class: "icon-btn danger", title: "Supprimer", "aria-label": "Supprimer l'automatisation",
      onclick: () => { sc.triggers.splice(i, 1); changed(sc); redraw(); } }, "\uE74D"));
  row.append(...pluginTriggerExtras(t, textIn, "help"));
  if (TRIGGER_HELP[t.type]) row.append(h("p", { class: "help", style: { flexBasis: "100%", margin: 0 } }, TRIGGER_HELP[t.type]));
  return row;
}

// ------------------------------------------------------------ galerie

// ------------------------------------------------------------ icône : test

function testIconButton(sc, status) {
  const btn = h("button", { class: "btn" }, "Tester l'icône");
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    status.textContent = "Double-clic simulé sur l'icône… (le raccourci va se lancer)";
    try {
      const r = await api("POST", `/api/shortcuts/${sc.id}/test-icon`);
      status.textContent = r.message;
      status.style.color = r.ok ? "var(--ok)" : "var(--danger)";
    } catch (e) { status.textContent = e.message; status.style.color = "var(--danger)"; }
    btn.disabled = false;
  });
  return h("div", {}, btn);
}

// ------------------------------------------------------------ presse-papier

function ago(ms) {
  const d = (Date.now() - ms) / 1000;
  if (d < 60) return "à l'instant";
  if (d < 3600) return `il y a ${Math.floor(d / 60)} min`;
  const date = new Date(ms);
  if (d < 86400 && date.getDate() === new Date().getDate()) return date.toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" });
  return date.toLocaleDateString("fr-FR", { day: "numeric", month: "short" }) + " " + date.toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" });
}

async function renderClipboard() {
  const view = $("#view-clipboard");
  const cfg = S.data.config;
  const search = h("input", { type: "search", placeholder: "Rechercher dans l'historique", "aria-label": "Rechercher dans l'historique" });
  const list = h("div", { class: "clips" });
  let entries = [];
  const draw = () => {
    const q = search.value.trim().toLowerCase();
    const shown = entries.filter((e) => !q || e.text.toLowerCase().includes(q));
    shown.sort((a, b) => (b.pinned - a.pinned) || (b.at - a.at));
    list.replaceChildren(...shown.map((e) => h("div", { class: "clip" + (e.pinned ? " pinned" : "") },
      h("div", { class: "clip-text", translate: "no", title: "Cliquer pour copier", onclick: async () => {
        try { await api("POST", `/api/clip/${e.id}/copy`); toast("Copié. Ctrl+V pour coller."); load2Clips(); } catch (err) { toast(err.message, true); }
      } }, e.text),
      h("time", {}, ago(e.at)),
      h("button", { class: "icon-btn", title: e.pinned ? "Désépingler" : "Épingler", "aria-label": e.pinned ? "Désépingler" : "Épingler",
        style: e.pinned ? { color: "var(--accent)" } : null,
        onclick: async () => { await api("POST", `/api/clip/${e.id}/pin`, { pinned: !e.pinned }); load2Clips(); } }, e.pinned ? "\uE840" : "\uE718"),
      h("button", { class: "icon-btn danger", title: "Supprimer", "aria-label": "Supprimer", onclick: async () => { await api("DELETE", `/api/clip/${e.id}`); load2Clips(); } }, "\uE74D"))));
    if (!shown.length) list.append(h("p", { class: "help empty-well" }, q ? "Aucun résultat." : (cfg.clipHistory ? "Le texte copié n'importe où apparaîtra ici." : "L'historique est désactivé.")));
  };
  const load2Clips = async () => {
    try { entries = await api("GET", "/api/clip"); draw(); } catch (_) {}
  };
  window.load2Clips = load2Clips;
  search.addEventListener("input", draw);
  const max = h("input", { type: "number", value: cfg.clipMax, min: "10", max: "1000", style: { width: "90px" } });
  max.addEventListener("change", () => saveConfig({ clipMax: parseInt(max.value, 10) || 150 }));

  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" },
    h("div", {},
      h("h1", {}, "Presse-papier"),
      h("p", { class: "lead" }, "Tout ce qui est copié est gardé ici, cherchable et réutilisable, aussi depuis le téléphone. Les mots de passe copiés depuis un gestionnaire de mots de passe sont ignorés.")),
    h("div", { class: "card panel" },
      h("div", { class: "toolbar" },
        toggle("Garder l'historique", cfg.clipHistory, async (v) => { await saveConfig({ clipHistory: v }); renderClipboard(); }),
        h("label", { class: "toolbar" }, h("span", { class: "help" }, "Éléments gardés"), max),
        h("button", { class: "btn small danger", style: { marginLeft: "auto" }, onclick: async () => {
          if (!confirm("Effacer l'historique ? Les éléments épinglés sont conservés.")) return;
          await api("POST", "/api/clip/clear"); load2Clips();
        } }, "Effacer l'historique")),
      h("p", { class: "help" }, "Astuce : le menu de l'icône Declic (clic droit) ouvre directement cette page. Les éléments épinglés ne sont jamais effacés.")),
    search, list)));
  await load2Clips();
  clearTimeout(S.clipTimer);
  const poll = async () => { if (S.tab !== "clipboard") return; if (document.activeElement !== search) await load2Clips(); S.clipTimer = setTimeout(poll, 2500); };
  S.clipTimer = setTimeout(poll, 2500);
}

// ------------------------------------------------------------ rangement

// ------------------------------------------------------------ réglages : notifications et diagnostic

function notifCard(cfg) {
  return h("div", { class: "card panel", id: "set-notif" },
    h("h2", {}, "Notifications"),
    toggle("Prévenir quand un raccourci échoue (icône, menu, clavier, automatisation, téléphone)", cfg.notifyErrors, (v) => saveConfig({ notifyErrors: v })),
    toggle("Confirmer chaque lancement par une notification", cfg.notifyRuns, (v) => saveConfig({ notifyRuns: v })),
    h("p", { class: "help" }, "Utile pour vérifier qu'une icône ou une automatisation fonctionne quand le raccourci n'a pas d'effet visible."));
}

function runsCard() {
  return h("div", { class: "card panel", id: "set-runs" },
    h("h2", {}, "Dernières exécutions"),
    h("table", { class: "runs", id: "runs" }, h("tr", {}, h("td", { class: "help" }, "Chargement…"))));
}

const SOURCE_LABELS = { "éditeur": "Éditeur", "recherche": "Recherche", "lanceur": "Accueil", "icône": "Icône", "menu": "Menu", "raccourci clavier": "Clavier", "iPhone": "Téléphone", "automatisation": "Automatique" };

async function loadRuns() {
  const t = $("#runs");
  try {
    const hist = await api("GET", "/api/history");
    if (!t) return;
    const runs = Array.isArray(hist && hist.runs) ? hist.runs : [];
    t.replaceChildren(...(runs.length ? runs.slice(0, 20).map((r) => h("tr", {},
      h("td", { style: { whiteSpace: "nowrap", color: "var(--muted)" } }, new Date(r.startedAt).toLocaleTimeString("fr-FR")),
      h("td", { style: { fontWeight: 600 } }, r.name),
      h("td", {}, SOURCE_LABELS[r.source] || r.source),
      h("td", { class: r.ok ? "" : "err" }, r.ok ? (r.stopped ? "Arrêté par une condition" : `OK (${r.durationMs} ms)`) : (r.error || "Échec")))) : [h("tr", {}, h("td", { class: "help" }, "Aucune exécution depuis le démarrage de Declic."))]));
  } catch (e) {
    if (t) t.replaceChildren(h("tr", {}, h("td", { class: "help" }, "Impossible de lire l'historique : " + e.message)));
  }
}

// Ce qui se lance tout seul, au même endroit : pour comprendre (et couper)
// une automatisation sans fouiller chaque raccourci.
function activeAutomations() {
  const pretty = (v) => String(v).replace(/\{\{([^}]+)\}\}/g, (_, k) => k.charAt(0).toUpperCase() + k.slice(1));
  const label = (t) => h("span", {}, triggerLabel(t),
    (t.folder ? ` (${pretty(t.folder)})` : t.match ? ` (${t.match})` : t.process ? ` (${t.process})` : t.time ? ` (${t.time})` : ""));
  const list = S.data.shortcuts.filter((sc) => (sc.triggers || []).some((t) => !t.disabled));
  const rows = list.map((sc) => h("tr", {},
    h("td", { style: { fontWeight: 600 } }, sc.name),
    h("td", {}, sc.triggers.filter((t) => !t.disabled).flatMap((t, i) => (i ? ["; ", label(t)] : [label(t)]))),
    h("td", { style: { whiteSpace: "nowrap", textAlign: "right" } },
      h("button", { class: "btn small ghost", onclick: () => { S.selected = sc.id; switchTab("shortcuts"); render(); } }, "Ouvrir"),
      h("button", { class: "btn small", onclick: async () => {
        sc.triggers = sc.triggers.map((t) => ({ ...t, disabled: true }));
        try { await api("PUT", "/api/shortcuts/" + sc.id, sc); toast(`« ${sc.name} » ne se lance plus tout seul.`); render(); } catch (e) { toast(e.message, true); }
      } }, "Couper"))));
  return h("div", { class: "card panel", id: "set-autos" },
    h("h2", {}, "Automatismes actifs"),
    h("p", { class: "help" }, list.length ? "Ces raccourcis se lancent tout seuls. « Couper » les garde, mais ils ne se lanceront plus qu'à la main." : "Aucun raccourci ne se lance tout seul."),
    list.length ? h("table", { class: "runs" }, rows) : null);
}

