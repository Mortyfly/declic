"use strict";
// Fonctions à la carte : masquer ce qui ne sert pas, profils de l'accueil,
// « Plus d'étapes » et « Options avancées » dans l'éditeur.

// ------------------------------------------------------------ fonctions

// tab : la page de la barre de gauche ; une fonction masquée est aussi arrêtée
// côté PC (raccourci de la recherche, pont, historique, abréviations, rangement).
const MODULES = [
  { id: "search", icon: "", tab: "search", title: "Recherche", desc: "Le mini-lanceur, de n'importe où : applis, fichiers, calculs. Son raccourci clavier est coupé si elle est masquée." },
  { id: "share", icon: "", tab: "share", title: "Partage", desc: "Envoyer des fichiers aux PC et téléphones du réseau local, façon AirDrop." },
  { id: "phone", icon: "", tab: "bridge", title: "Téléphone", desc: "La télécommande, le presse-papier partagé, les envois entre le téléphone et le PC. Le pont est arrêté si elle est masquée." },
  { id: "gallery", icon: "", tab: "gallery", title: "Galerie", desc: "Des raccourcis tout faits à ajouter en un clic." },
  { id: "connections", icon: "", tab: "connections", title: "Connexions", desc: "Piloter OBS Studio et d'autres applis." },
  { id: "clipboard", icon: "", tab: "clipboard", title: "Historique du presse-papier", desc: "Retrouver ce qui a été copié. Rien n'est gardé si elle est masquée." },
  { id: "abbrevs", icon: "", tab: "abbrevs", title: "Abréviations", desc: "« ;adr » devient l'adresse complète pendant la frappe." },
  { id: "sort", icon: "", tab: "sort", title: "Rangement", desc: "Ranger les téléchargements et d'autres dossiers, selon des règles." },
  { id: "states", icon: "", title: "Boutons à états", desc: "Des touches qui changent d'apparence : Wi-Fi, micro, OBS, appli ouverte…" },
  { id: "automations", icon: "", title: "Automatisations", desc: "Des raccourcis qui se lancent tout seuls : à une heure, en branchant un casque, à l'ouverture d'une appli…" },
  { id: "basket", icon: "\uE7B8", opt: "basket", title: "Bac à ingrédients", desc: "Une languette au bord de l'écran où empiler fichiers, textes et images, puis un raccourci traite le tout." },
  { id: "webext", icon: "\uE774", opt: "webExt", title: "Extension de navigateur", desc: "La liste d'attente, une pochette nette et toutes les commandes pour YouTube, Spotify, Deezer et FlaviBot, dans le widget Média." },
  { id: "widgets", icon: "", title: "Widgets", desc: "Lecture en cours et performances du PC, sur l'Accueil et le téléphone." },
];

// « opt » : une fonction à choisir (éteinte d'office), rangée dans son propre réglage.
function moduleOn(id) {
  const m = MODULES.find((x) => x.id === id);
  if (m && m.opt) return !!(S.data && S.data.config && S.data.config[m.opt]);
  return !((S.data && S.data.config && S.data.config.modulesOff) || []).includes(id);
}

async function setModulesOff(off, extra = {}) {
  const ok = await saveConfig({ modulesOff: off, ...extra });
  applyModules();
  return ok;
}

async function setModule(id, on) {
  const m = MODULES.find((x) => x.id === id);
  if (m && m.opt) {
    if (await saveConfig({ [m.opt]: on })) toast(on ? t("Fonction affichée.") : t("Fonction masquée. Elle revient depuis Réglages › Fonctionnalités."));
    return;
  }
  const off = new Set(S.data.config.modulesOff || []);
  on ? off.delete(id) : off.add(id);
  await setModulesOff([...off]);
  toast(on ? t("Fonction affichée.") : t("Fonction masquée. Elle revient depuis Réglages › Fonctionnalités."));
}

// Barre de gauche et entrées liées au téléphone.
function applyModules() {
  if (!S.data || !S.data.config) return;
  for (const m of MODULES) {
    if (!m.tab) continue;
    const b = document.querySelector(`.nav .navitem[data-tab="${m.tab}"]`);
    if (b) b.hidden = !moduleOn(m.id);
  }
  // Un titre de groupe sans page visible disparaît avec elles.
  document.querySelectorAll(".nav .nav-group").forEach((g) => {
    let any = false;
    for (let n = g.nextElementSibling; n && n.classList.contains("navitem"); n = n.nextElementSibling) if (!n.hidden) any = true;
    g.hidden = !any;
  });
  const phone = moduleOn("phone");
  const drop = $("#navDrop"), status = $("#navStatus");
  if (drop) drop.hidden = !phone;
  if (status) status.hidden = !phone;
}

// Bac à ingrédients : où il se tient et comment il se montre.
const BASKET_SPOTS = [["left-top", "À gauche, en haut"], ["left", "À gauche, au milieu"], ["left-bottom", "À gauche, en bas"],
  ["", "À droite, au milieu"], ["right-top", "À droite, en haut"], ["right-bottom", "À droite, en bas"],
  ["top-left", "En haut, à gauche"], ["top", "En haut, au milieu"], ["top-right", "En haut, à droite"],
  ["bottom-left", "En bas, à gauche"], ["bottom", "En bas, au milieu"], ["bottom-right", "En bas, à droite"]];
const BASKET_SHOWS = [["", "Toujours visible"], ["hover", "Cachée, sort quand la souris touche ce bord"], ["open", "Cachée, la souris à cet endroit ouvre le bac"]];
function basketOptions() {
  const cfg = S.data.config;
  const row = (label, key, list) => h("label", { class: "basket-opt" }, h("span", {}, label),
    h("select", { onchange: (e) => saveConfig({ [key]: e.target.value }) }, list.map(([v, l]) => h("option", { value: v, selected: v === (cfg[key] || "") }, l))));
  return h("div", { class: "basket-opts" },
    row("Emplacement", "basketSide", BASKET_SPOTS),
    row("Affichage", "basketShow", BASKET_SHOWS),
    row("Écran", "basketScreen", [["", "Écran principal"], ["mouse", "Celui où est la souris"]]),
    h("p", { class: "help" }, "Cachée, la languette sort aussi quand un fichier est glissé vers ce bord. Rien ne sort pendant un jeu ou une vidéo en plein écran."));
}

// Mode d'emploi de l'extension : ses fichiers sont écrits par Declic, le
// navigateur les prend tels quels (aucune boutique, aucun compte).
function webExtHelp() {
  const state = h("p", { class: "webext-note", role: "status" }), dir = h("code", { class: "webext-dir" });
  const box = h("div", { class: "webext" },
    h("ol", {},
      h("li", {}, h("span", {}, "Dans le navigateur (Chrome, Edge, Brave, Helium, Opera, Vivaldi), ouvrir cette adresse :"), h("span", { class: "webext-line" }, h("code", {}, "chrome://extensions"), copyBtn("chrome://extensions"))),
      h("li", {}, "Activer « Mode développeur »."),
      h("li", {}, h("span", {}, "Cliquer sur « Charger l'extension non empaquetée » et choisir ce dossier :"), h("span", { class: "webext-line" }, dir, h("button", { class: "btn small", onclick: async () => {
        try { await navigator.clipboard.writeText(dir.textContent); toast("Copié."); } catch (_) { toast("Copie impossible ici : sélectionner le texte à la main.", true); } } }, "Copier"),
        h("button", { class: "btn small", onclick: () => api("POST", "/api/webext/open").catch((e) => toast(e.message, true)) }, "Ouvrir"))),
      h("li", {}, "Dans l'onglet qui s'ouvre, autoriser les sites voulus.")),
    state,
    h("p", { class: "webext-note" }, "Seuls les sites autorisés sont lus : titre, pochette, position et liste d'attente. L'extension ne parle qu'à Declic, sur ce PC. Declic demande seulement les pochettes aux serveurs d'images de ces sites. Firefox n'est pas pris en charge."));
  const look = async () => {
    if (box.isConnected || !box._seen) try {
      const x = await api("GET", "/api/webext");
      box._seen = true; dir.textContent = x.dir;
      state.textContent = x.apps.length ? t("Relié. En ce moment :") + " " + x.apps.join(", ") : t(x.seen ? "Relié. Rien ne joue dans les sites autorisés." : "Pas encore relié à un navigateur.");
    } catch (_) {}
    if (box.isConnected) setTimeout(look, 3000);
  };
  setTimeout(look);
  return box;
}

function featuresCard() {
  const rows = MODULES.map((m) => h("div", { class: "feat-row" },
    h("span", { class: "ico", "aria-hidden": "true" }, m.icon),
    h("span", { class: "tx" }, h("strong", {}, m.title), h("span", {}, m.desc),
      m.id === "basket" && moduleOn("basket") ? basketOptions() : m.id === "webext" && moduleOn("webext") ? webExtHelp() : null),
    h("label", { class: "switch", title: m.title }, h("input", { type: "checkbox", checked: moduleOn(m.id), "aria-label": m.title,
      onchange: async (e) => { await setModule(m.id, e.target.checked); renderSettings(); } }))));
  return h("div", { class: "card panel", id: "set-features" },
    h("h2", {}, "Fonctionnalités"),
    h("p", { class: "help" }, "Masquer ce qui ne sert pas : la page disparaît de la barre de gauche, et la fonction s'arrête. Rien n'est supprimé, tout revient en un clic."),
    // Un choix parmi plusieurs : touches dans un creux, celle choisie enfoncée.
    h("div", { class: "seg", role: "group", "aria-label": t("Profil") }, PROFILES.map((p) => h("button", { "aria-pressed": String(S.data.config.profile === p.key), title: p.text,
      onclick: async () => { await setModulesOff(p.off, { profile: p.key }); toast(t("Profil appliqué :") + " " + t(p.title)); renderSettings(); } }, p.title))),
    h("div", { class: "feat-list" }, rows));
}

// ------------------------------------------------------------ profils

const PROFILES = [
  { key: "essential", icon: "", color: "#0a7cc4", title: "L'essentiel", text: "Raccourcis, recherche, téléphone, presse-papier. Le reste se rajoute plus tard.",
    off: ["connections", "abbrevs", "sort", "states", "automations", "widgets"], uses: ["iphone", "work"] },
  { key: "gamer", icon: "", color: "#5c2d91", title: "Jeu et stream", text: "OBS, boutons à états, lecture en cours, performances du PC, télécommande façon Stream Deck.",
    off: ["abbrevs", "sort"], uses: ["iphone", "play"] },
  { key: "office", icon: "", color: "#ca5010", title: "Bureau et études", text: "Abréviations, rangement, PDF et documents, presse-papier, automatisations.",
    off: ["connections", "states", "widgets"], uses: ["files", "work", "auto"] },
  { key: "all", icon: "", color: "#107c10", title: "Tout", text: "Toutes les fonctions. Chacune se masque ensuite dans Réglages › Fonctionnalités.",
    off: [], uses: ["iphone", "files", "work"] },
];

function profileCards(selected, onPick) {
  return h("div", { class: "ob-uses ob-profiles" }, PROFILES.map((p) => {
    const card = h("button", { class: "ob-use", "aria-pressed": String(selected === p.key), onclick: () => onPick(p) },
      h("span", { class: "ob-use-icon", style: "--c:" + p.color, "aria-hidden": "true" }, p.icon),
      h("strong", {}, p.title), h("span", {}, p.text),
      h("span", { class: "ob-check", "aria-hidden": "true" }, ""));
    return card;
  }));
}

// ------------------------------------------------------------ « Plus d'étapes »

// Les étapes les plus utiles, montrées d'abord ; les autres derrière
// « Plus d'étapes » (une recherche les trouve toutes).
const COMMON_STEPS = new Set(["open", "kill", "run_shortcut", "keys", "media", "volume", "wait", "window", "screenshot", "ocr",
  "clipboard_get", "clipboard_set", "text", "paste_text", "replace", "notify", "ask", "choose", "alert", "if", "menu", "repeat_each",
  "send_iphone", "ntfy", "file_copy", "pdf_from_images", "image_convert", "open_settings", "theme", "wifi", "mic", "keyboard_layout",
  "state_set", "state_switch", "http", "set_var"]);

function allStepsShown() { try { return localStorage.getItem("declic.allSteps") === "1"; } catch (_) { return false; } }
function setAllStepsShown(v) { try { localStorage.setItem("declic.allSteps", v ? "1" : "0"); } catch (_) {} }

// Étapes à proposer d'abord, selon le raccourci.
function suggestedSteps(sc) {
  const out = [];
  const last = [...sc.actions].reverse().find((a) => !["endif", "endrepeat", "endmenu", "endstate", "endtry", "else", "menu_case", "state_case", "catch", "comment"].includes(a.type));
  const textish = ["clipboard_get", "ocr", "file_read", "http", "ask", "pdf_text", "docx_text", "text", "replace", "clean", "extract", "weather", "system_info"];
  if (sc.states && !sc.actions.some((a) => a.type === "state_set")) out.push("state_set");
  if (sc.states && !sc.states.source && !sc.actions.some((a) => a.type === "state_switch")) out.push("state_switch");
  if (!sc.actions.length) out.push("open", "keys", "media");
  else if (last && textish.includes(last.type)) out.push("clipboard_set", "replace", "notify", "send_iphone", "paste_text");
  else if (last && ["screenshot", "clipboard_files", "choose_file"].includes(last.type)) out.push("ocr", "send_iphone", "image_convert", "pdf_from_images");
  if (sc.menu && !sc.actions.length) out.push("image_convert", "pdf_from_images", "file_copy");
  return [...new Set(out)].slice(0, 6);
}

// ------------------------------------------------------------ « Options avancées »

function advOpen() { try { return localStorage.getItem("declic.advOpen") === "1"; } catch (_) { return false; } }
function setAdvOpen(v) { try { localStorage.setItem("declic.advOpen", v ? "1" : "0"); } catch (_) {} }

// Bouton à états, clic droit et automatisations : affichés s'ils servent,
// sinon rangés dans « Options avancées » (ou masqués avec leur fonction).
function editorExtraSections(sc) {
  const used = [], idle = [];
  const add = (inUse, mod, make, label) => {
    if (inUse) used.push(make(sc));
    else if (!mod || moduleOn(mod)) idle.push([label, make]);
  };
  add(!!sc.states, "states", stateButtonSection, t("bouton à états"));
  if (!S.data.store) add(!!sc.menu, null, fileMenuSection, t("clic droit"));
  add((sc.triggers || []).length > 0, "automations", triggersSection, t("automatisations"));
  if (!idle.length) return used;
  const det = h("details", { class: "adv-opts", open: advOpen() || null, ontoggle: (e) => setAdvOpen(e.target.open) },
    h("summary", {}, h("span", {}, "Options avancées"), h("small", {}, idle.map(([l]) => l).join(" · "))),
    ...idle.map(([, make]) => make(sc)));
  return [...used, det];
}
