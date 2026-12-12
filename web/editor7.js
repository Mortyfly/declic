"use strict";
// Connexions : des applis pilotées par Déclic (OBS…). Leurs actions sont des
// étapes de raccourci, leurs événements des automatisations, leur état des
// variables ({{obs.scene}}).

function pluginList() { return (S.data && S.data.plugins) || []; }
function pluginById(id) { return pluginList().find((p) => p.id === id); }
function pluginOn(id) { const p = pluginById(id); return !!(p && p.enabled); }

// Étapes du catalogue : celles des connexions désactivées sont cachées.
function visibleCatalog() { return S.data.catalog.filter((d) => !d.plugin || pluginOn(d.plugin)); }
function catColor(cat) {
  if (CAT_COLORS[cat]) return CAT_COLORS[cat];
  const p = pluginList().find((x) => x.name === cat);
  return (p && p.color) || "#8E8E93";
}

// Automatisations des connexions : [type, libellé, connexion, événement].
function pluginTriggerTypes(current) {
  const out = [];
  for (const p of pluginList()) {
    for (const ev of p.events || []) {
      const type = p.id + "." + ev.id;
      if (p.enabled || type === current) out.push([type, ev.name, p, ev]);
    }
  }
  return out;
}
function pluginEvent(type) { return pluginTriggerTypes(type).find((x) => x[0] === type); }

// Le sélecteur d'automatisation, avec un groupe par connexion.
// Les déclencheurs rangés par thème dans la liste déroulante.
const TRIGGER_GROUPS = [
  ["Moment", ["startup", "time", "interval", "wake"]],
  ["Applis", ["app_start", "app_stop", "app_focus"]],
  ["Appareils et réseau", ["device_on", "device_off", "usb", "display_on", "display_off", "wifi_on", "wifi_off", "online", "offline"]],
  ["Alimentation et présence", ["power_ac", "power_battery", "battery_low", "battery_full", "lock", "unlock", "idle"]],
  ["Fichiers et contenu", ["folder_file", "clipboard", "iphone_file", "media_change", "webhook"]],
];

function triggerOptions(t) {
  const label = Object.fromEntries(TRIGGER_TYPES);
  const placed = new Set(TRIGGER_GROUPS.flatMap(([, l]) => l));
  const base = [
    ...TRIGGER_GROUPS.map(([g, list]) => h("optgroup", { label: window.t ? window.t(g) : g },
      list.filter((v) => label[v]).map((v) => h("option", { value: v, selected: v === t.type }, label[v])))),
    ...TRIGGER_TYPES.filter(([v]) => !placed.has(v)).map(([v, l]) => h("option", { value: v, selected: v === t.type }, l)),
  ];
  const groups = new Map();
  for (const [v, l, p] of pluginTriggerTypes(t.type)) {
    if (!groups.has(p.id)) groups.set(p.id, h("optgroup", { label: p.name }));
    groups.get(p.id).append(h("option", { value: v, selected: v === t.type }, l));
  }
  return [...base, ...groups.values()];
}

// part « fields » : le filtre (avant les boutons) ; « help » : l'explication.
function pluginTriggerExtras(t, textIn, part) {
  const ev = pluginEvent(t.type);
  if (!ev) return [];
  const [, , p, e] = ev;
  if (part === "fields") return e.match ? [textIn("match", e.match, e.match)] : [];
  const help = [e.description, p.enabled ? "" : `${p.name} est désactivé : page Connexions.`].filter(Boolean);
  return help.length ? [h("p", { class: "help", style: { flexBasis: "100%", margin: 0 } }, ...help.flatMap((x, i) => (i ? [" ", x] : [x])))] : [];
}

function triggerLabel(t) {
  const ev = pluginEvent(t.type);
  if (ev) return h("span", {}, h("span", { translate: "no" }, ev[2].name), " : ", h("span", {}, ev[1]));
  return h("span", {}, (TRIGGER_TYPES.find(([v]) => v === t.type) || [t.type, t.type])[1]);
}

// Variables des connexions actives, pour la barre « Insérer ».
function pluginVarChips() {
  const out = [];
  for (const p of pluginList()) {
    if (!p.enabled) continue;
    for (const st of p.states || []) out.push([`${p.name} : ${st.name}`, p.id + "." + st.id]);
  }
  return out;
}

// Champ « suggest » : liste proposée par la connexion (scènes, sources…).
function suggestList(input, pluginId, source) {
  const id = "sugg-" + Math.random().toString(36).slice(2);
  const dl = h("datalist", { id });
  input.setAttribute("list", id);
  let loaded = 0;
  input.addEventListener("focus", async () => {
    if (Date.now() - loaded < 10000) return;
    loaded = Date.now();
    try {
      const list = await api("GET", `/api/plugins/${pluginId}/options/${source}`);
      dl.replaceChildren(...(list || []).map((v) => h("option", { value: v })));
    } catch (_) {}
  });
  return dl;
}

// ------------------------------------------------------------ page

const PLUGIN_STATUS = {
  ok: ["Connecté", "ok"],
  connecting: ["Connexion…", "wait"],
  waiting: ["En attente", "wait"],
  error: ["Erreur", "err"],
  off: ["Désactivé", "off"],
};

function pluginStatusPill(p) {
  const [label, cls] = p.enabled ? (PLUGIN_STATUS[p.status] || PLUGIN_STATUS.waiting) : PLUGIN_STATUS.off;
  return h("span", { class: "plug-status " + cls }, label);
}

function pluginStates(p) {
  if (!p.enabled || p.status !== "ok" || !(p.states || []).length) return null;
  return h("div", { class: "plug-states" }, p.states.map((st) => {
    const v = (p.stateValues || {})[st.id] || "";
    return h("div", { class: "plug-state" + (st.kind === "bool" && /^(oui|yes)$/i.test(v) ? " on" : "") },
      h("span", {}, st.name),
      h("strong", { translate: st.kind === "bool" ? null : "no" }, v || "—"),
      h("code", { title: "Variable à insérer dans une étape", translate: "no" }, `{{${p.id}.${st.id}}}`));
  }));
}

async function savePlugin(id, body) {
  try {
    S.data.plugins = await api("PUT", "/api/plugins/" + id, body);
    return true;
  } catch (e) { toast(e.message, true); return false; }
}

const isTrue = (v) => /^(true|oui|yes|1|on)$/i.test(String(v || "").trim());

function pluginCard(p) {
  const form = {};
  const fields = (p.settings || []).map((f) => {
    let input;
    if (f.kind === "password") {
      input = h("input", { type: "password", autocomplete: "new-password", placeholder: p.secretsSet[f.key] ? "•••••••• (enregistré, laisser vide pour le garder)" : "" });
    } else if (f.kind === "bool") {
      const box = h("input", { type: "checkbox", checked: isTrue((p.values || {})[f.key]) });
      form[f.key] = { get value() { return box.checked ? "true" : "false"; } };
      return h("div", { class: "field" }, h("label", { class: "switch" }, box, f.label), f.help ? h("p", { class: "help" }, f.help) : null);
    } else if (f.kind === "textarea") {
      input = h("textarea", { rows: 3, placeholder: f.placeholder || "", spellcheck: "false", translate: "no" });
      input.value = (p.values || {})[f.key] || "";
    } else if (f.kind === "keys") {
      // Combinaison de touches : capturée au clavier, gardée sous sa forme brute.
      const holder = { value: (p.values || {})[f.key] || "" };
      input = hotkeyInput(holder.value, false, (v) => { holder.value = v; });
      form[f.key] = holder;
    } else {
      input = h("input", { type: "text", inputmode: f.kind === "number" ? "numeric" : null, value: (p.values || {})[f.key] || "", translate: "no" });
    }
    if (!form[f.key]) form[f.key] = input;
    const sugg = f.suggest && input.tagName === "INPUT" ? suggestList(input, p.id, f.suggest) : null;
    if (f.pick && window.declicPickPath && input.tagName === "INPUT") {
      const browse = h("button", { type: "button", class: "btn small pick-btn", onclick: async (e) => {
        e.preventDefault();
        let v = ""; try { v = await window.declicPickPath(f.pick); } catch (_) {}
        if (v) input.value = v;
      } }, "Parcourir…");
      return h("label", { class: "field" }, h("span", {}, f.label), h("div", { class: "pick-wrap" }, input, browse), sugg, f.help ? h("p", { class: "help" }, f.help) : null);
    }
    return h("label", { class: "field" }, h("span", {}, f.label), input, sugg, f.help ? h("p", { class: "help" }, f.help) : null);
  });
  const msg = h("p", { class: "help plug-msg" }, p.enabled && p.message ? p.message : "");
  const save = h("button", { class: "btn primary", onclick: async () => {
    const settings = {};
    for (const [k, el] of Object.entries(form)) settings[k] = el.value;
    save.disabled = true;
    if (await savePlugin(p.id, { settings })) { toast("Réglages de " + p.name + " enregistrés."); pollPlugins(true); }
    save.disabled = false;
  } }, "Enregistrer et se connecter");
  const actions = (p.actions || []).map((a) => h("li", {}, h("strong", {}, a.name), " — ", a.description));
  const events = (p.events || []).map((e) => h("li", {}, e.name));
  return h("div", { class: "card panel plug", id: "plug-" + p.id },
    h("div", { class: "plug-head" },
      h("span", { class: "ico-badge", style: { background: p.color || "#8E8E93" }, "aria-hidden": "true" }, glyphChar(p.glyph) || ""),
      h("div", { class: "plug-title" }, h("h2", { translate: "no" }, p.name), h("p", { class: "help" }, p.description)),
      h("span", { class: "plug-pill" }, pluginStatusPill(p))),
    toggle("Activer la connexion à " + p.name, p.enabled, async (v) => { if (await savePlugin(p.id, { enabled: v })) { renderConnections(); pollPlugins(true); } }),
    p.enabled ? [
      p.help ? h("p", { class: "help plug-help" }, p.help) : null,
      h("div", { class: "plug-form" }, fields),
      h("div", { class: "toolbar" }, save),
      msg,
      h("div", { class: "plug-live" }, pluginStates(p)),
    ] : null,
    p.installed ? h("p", { class: "help plug-origin" }, `Connexion ajoutée depuis un fichier · version ${p.version || "?"}${p.author ? " · " + p.author : ""}`,
      " ", h("button", { class: "btn small ghost danger", onclick: () => uninstallPluginUI(p) }, "Retirer")) : null,
    S.data.config.devMode && p.enabled ? devPluginTools(p) : null,
    h("details", { class: "plug-more" },
      h("summary", {}, "Ce que ça apporte"),
      h("h3", {}, "Étapes de raccourci"), h("ul", {}, actions),
      h("h3", {}, "Automatisations"), h("ul", {}, events),
      h("p", { class: "help" }, "Les étapes sont dans « Ajouter une étape », les automatisations dans la section Automatisations d'un raccourci, et l'état dans la barre « Insérer » d'un champ.")));
}

function renderConnections() {
  const view = $("#view-connections");
  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" },
    h("div", {}, h("h1", {}, "Connexions"),
      h("p", { class: "lead" }, "Déclic pilote d'autres applis. Leurs actions deviennent des étapes de raccourci, leurs événements des automatisations, et leur état des variables.")),
    h("div", { class: "toolbar" },
      h("button", { class: "btn", onclick: pickPluginFile }, h("span", { class: "ico" }, "\uE8B5"), "Importer une connexion (.declicplugin)"),
      S.data.config.devMode ? h("button", { class: "btn", onclick: () => api("POST", "/api/plugins/example").then((r) => toast(t("Exemple et documentation dans Téléchargements : ") + r.path)).catch((e) => toast(e.message, true)) }, "Exemple et documentation") : null),
    S.data.config.devMode ? devManifestCard() : null,
    pluginList().filter((p) => p.enabled).map(pluginCard),
    (() => {
      const off = pluginList().filter((p) => !p.enabled);
      if (!off.length) return null;
      return h("div", {},
        h("h2", { class: "plug-sect" }, pluginList().some((p) => p.enabled) ? "Autres connexions" : "Connexions disponibles"),
        h("div", { class: "plug-grid" }, off.map((p) => h("div", { class: "card plug-mini" },
          h("span", { class: "ico-badge", style: { background: p.color || "#8E8E93" }, "aria-hidden": "true" }, glyphChar(p.glyph) || ""),
          h("div", { class: "plug-mini-tx" }, h("strong", { translate: "no" }, p.name), h("span", {}, p.description)),
          h("button", { class: "btn small", onclick: async () => { if (await savePlugin(p.id, { enabled: true })) { renderConnections(); pollPlugins(true); setTimeout(() => document.getElementById("plug-" + p.id)?.scrollIntoView({ behavior: "smooth", block: "start" }), 80); } } }, "Activer")))));
    })(),
    h("div", { class: "card panel" },
      h("h2", {}, "Et ensuite"),
      h("p", { class: "help" }, "Une appli manque ? Une connexion se décrit dans un simple fichier (.declicplugin) : en créer une avec le mode développeur (Réglages › Avancé), ou en proposer une : Réglages › Diagnostic › « Signaler un problème », avec son nom.")))));
  pollPlugins();
}

// Rafraîchit l'état (connecté, scène…) tant que la page est ouverte.
function pollPlugins(soon) {
  clearTimeout(S.plugTimer);
  if (S.tab !== "connections") return;
  S.plugTimer = setTimeout(async () => {
    if (S.tab !== "connections") return;
    try {
      S.data.plugins = await api("GET", "/api/plugins");
      for (const p of S.data.plugins) {
        const card = document.getElementById("plug-" + p.id);
        if (!card) continue;
        card.querySelector(".plug-pill")?.replaceChildren(pluginStatusPill(p));
        const m = card.querySelector(".plug-msg");
        if (m) m.textContent = p.enabled && p.message ? p.message : "";
        card.querySelector(".plug-live")?.replaceChildren(...[pluginStates(p)].filter(Boolean));
      }
    } catch (_) {}
    pollPlugins();
  }, soon ? 600 : 2000);
}
