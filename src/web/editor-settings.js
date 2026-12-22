"use strict";
// Réglages en catégories (façon Paramètres de Windows 11) et page Recherche.

// ------------------------------------------------------------ cartes simples

function startupCard(cfg) {
  if (S.data.store) return h("div", { class: "card panel", id: "set-startup" },
    h("h2", {}, "Démarrage"),
    h("p", { class: "help" }, "Declic se lance discrètement à l'ouverture de session (près de l'horloge). Windows gère ce réglage : Paramètres › Applications › Démarrage."),
    h("div", {}, h("button", { class: "btn", onclick: () => api("POST", "/api/open-url", { url: "ms-settings:startupapps" }) }, "Ouvrir les applis de démarrage")),
    h("p", { class: "help" }, "Indispensable pour les raccourcis clavier, le pont téléphone et les icônes Windows. Fermer cette fenêtre ne quitte pas Declic : il reste près de l'horloge. Pour le quitter, clic droit sur son icône, puis « Quitter Declic »."));
  return h("div", { class: "card panel", id: "set-startup" },
    h("h2", {}, "Démarrage"),
    toggle("Lancer Declic à l'ouverture de session (discrètement, dans la zone de notification)", cfg.autostart, (v) => saveConfig({ autostart: v })),
    h("p", { class: "help" }, "Indispensable pour les raccourcis clavier, le pont téléphone et les icônes Windows. Fermer cette fenêtre ne quitte pas Declic : il reste près de l'horloge. Pour le quitter, clic droit sur son icône, puis « Quitter Declic »."));
}

function networkCard(cfg) {
  const port = h("input", { type: "number", value: cfg.bridgePort, min: "1024", max: "65535", style: { maxWidth: "140px" } });
  port.addEventListener("change", async () => { if (await saveConfig({ bridgePort: parseInt(port.value, 10) })) toast("Port du pont modifié."); });
  return h("div", { class: "card panel", id: "set-network" },
    h("h2", {}, "Réseau"),
    h("label", { class: "field" }, h("span", {}, "Port du pont téléphone"), port),
    h("p", { class: "help" }, `L'éditeur utilise le port ${cfg.editorPort}, accessible uniquement depuis ce PC.`));
}

function dataCard() {
  return h("div", { class: "card panel", id: "set-data" },
    h("h2", {}, "Données"),
    h("p", { class: "help" }, "Raccourcis, réglages, icônes et journal sont dans ", h("code", { translate: "no" }, S.data.dataDir), ". Copier ce dossier pour sauvegarder ou transférer les raccourcis."),
    h("div", {}, h("button", { class: "btn", onclick: () => api("POST", "/api/open-folder", { which: "data" }) }, "Ouvrir le dossier")));
}

// Passer de la version téléchargée à la version Microsoft Store, et retour.
function versionsCard() {
  const card = h("div", { class: "card panel", id: "set-versions", hidden: true });
  if (S.data.store) {
    card.hidden = false;
    card.append(h("h2", {}, "Version Microsoft Store"),
      h("p", { class: "help" }, "Windows range les données de cette version à part. Au premier lancement, elle reprend les raccourcis de la version téléchargée. Ensuite, pour échanger raccourcis et réglages entre les deux versions : ouvrir la version téléchargée (cette version-ci fermée) › Réglages › Sauvegarde et partage. Une sauvegarde est faite à chaque fois."));
    return card;
  }
  const when = (ms) => ms ? new Date(ms).toLocaleString(undefined, { dateStyle: "short", timeStyle: "short" }) : "—";
  api("GET", "/api/store-sync").then((r) => {
    if (!r.installed) return;
    card.hidden = false;
    const newer = r.storeTime && (!r.ownTime || r.storeTime > r.ownTime + 60000);
    card.append(...[h("h2", {}, "Version Microsoft Store"),
      h("p", { class: "help" }, "La version Microsoft Store de Declic est aussi installée sur ce PC. N'en lancer qu'une à la fois ; pour passer de l'une à l'autre sans rien perdre :"),
      h("dl", { class: "kv" }, h("dt", {}, "Cette version"), h("dd", {}, when(r.ownTime)), h("dt", {}, "Version Store"), h("dd", {}, when(r.storeTime))),
      newer ? h("p", { class: "warn" }, "Les raccourcis de la version Store sont plus récents.") : null,
      h("div", { class: "toolbar" },
        r.storeTime ? h("button", { class: "btn" + (newer ? " primary" : ""), onclick: async () => {
          if (!confirm("Remplacer les raccourcis et réglages de cette version par ceux de la version Store ? Une sauvegarde est faite avant ; Declic redémarre.")) return;
          try { await api("POST", "/api/store-sync/take"); toast("Reprise en cours : Declic redémarre…"); } catch (e) { toast(e.message, true); }
        } }, "Reprendre les données de la version Store") : null,
        h("button", { class: "btn", onclick: async () => {
          if (!confirm("Copier les raccourcis et réglages de cette version vers la version Store ? Ce que la version Store avait est sauvegardé avant. Fermer la version Store si elle est ouverte.")) return;
          try { const b = await api("POST", "/api/store-sync/give"); toast("Copié vers la version Store." + (b.backup ? " Sauvegarde : " + b.backup : "")); } catch (e) { toast(e.message, true); }
        } }, "Copier vers la version Store")),
      h("p", { class: "help" }, "Pour que cette version-ci ne se lance plus avec Windows : Réglages › Général › Démarrage."),
    ].filter(Boolean));
  }).catch(() => {});
  return card;
}

function trashCard() {
  const count = h("span", {}, "");
  api("GET", "/api/trash").then((list) => { count.textContent = (list || []).length ? ` (${(list || []).length})` : ""; }).catch(() => {});
  return h("div", { class: "card panel", id: "set-trash" },
    h("h2", {}, "Corbeille des raccourcis"),
    h("p", { class: "help" }, "Un raccourci supprimé y reste 30 jours, prêt à être remis en place."),
    h("div", {}, h("button", { class: "btn", onclick: () => openTrash() }, "Ouvrir la corbeille", count)));
}

// Copies de sécurité : une par jour, faites avant la première modification.
function copiesCard() {
  const list = h("div", {}, h("p", { class: "help" }, "Chargement…"));
  const row = (c) => {
    const when = new Date(c.at).toLocaleString("fr-FR", { weekday: "long", day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" });
    const back = h("button", { class: "btn small", onclick: async () => {
      if (!confirm(t("Revenir aux raccourcis, pages et abréviations de cette copie ? L'état actuel est copié juste avant, et les raccourcis ajoutés depuis vont à la corbeille."))) return;
      back.disabled = true;
      try {
        await flushSave();
        const r = await api("POST", `/api/copies/${c.id}/restore`);
        S.data = await api("GET", "/api/state");
        if (!S.data.shortcuts.some((s) => s.id === S.selected)) S.selected = S.data.shortcuts[0]?.id || null;
        render();
        toast(t("Copie remise en place.") + (r.trashed ? " " + t("Raccourcis mis à la corbeille : ") + r.trashed : ""));
      } catch (e) { toast(e.message, true); back.disabled = false; }
    } }, "Revenir à cette copie");
    return h("tr", {}, h("td", { style: { fontWeight: 600 }, translate: "no" }, when),
      h("td", {}, `Raccourcis : ${c.shortcuts} · Pages : ${c.pages}`),
      h("td", { style: { textAlign: "right" } }, back));
  };
  api("GET", "/api/copies").then((copies) => list.replaceChildren(copies.length
    ? h("table", { class: "runs" }, copies.map(row))
    : h("p", { class: "help" }, "Aucune copie pour l'instant : la première se fait à la prochaine modification.")))
    .catch((e) => list.replaceChildren(h("p", { class: "help" }, e.message)));
  return h("div", { class: "card panel", id: "set-copies" },
    h("h2", {}, "Copies de sécurité"),
    h("p", { class: "help" }, "Avant la première modification de chaque jour, Declic garde une copie des raccourcis et des réglages (les 14 dernières, sur ce PC). Un fichier abîmé est repris tout seul depuis la plus récente."),
    list);
}

function aboutCard() {
  const open = (url) => api("POST", "/api/open-url", { url }).catch((err) => toast(err.message, true));
  const repo = S.data.updateRepo;
  return h("div", { class: "card panel", id: "set-about" },
    h("h2", {}, "À propos"),
    h("p", { class: "help" }, `Declic ${S.data.version}`),
    h("p", { class: "help", translate: "no" }, S.data.exePath || ""),
    repo ? h("p", { class: "help" }, "Declic est un projet personnel, gratuit et en bêta, fourni sans garantie. Un bug, une idée : les signaler sur GitHub.") : "",
    h("div", { class: "toolbar" },
      repo ? h("button", { class: "btn", onclick: () => open(`https://github.com/${repo}/issues`) }, "Signaler un bug ou proposer une idée") : "",
      S.data.supportUrl ? h("button", { class: "btn", onclick: () => open(S.data.supportUrl) }, "Offrir un café") : ""));
}

function storeUpdateCard() {
  return h("div", { class: "card panel", id: "set-update" },
    h("h2", {}, "Mises à jour"),
    h("p", { class: "help" }, `Version installée : ${S.data.version}. Les mises à jour arrivent automatiquement par le Microsoft Store.`));
}

function noUpdateCard() {
  return h("div", { class: "card panel", id: "set-update" },
    h("h2", {}, "Mises à jour"),
    h("p", { class: "help" }, `Version installée : ${S.data.version}. Cette version n'a pas été téléchargée depuis le site officiel : les mises à jour automatiques sont désactivées.`));
}

// ------------------------------------------------------------ catégories

const SETTINGS_CATS = [
  { id: "features", icon: "\uE71D", title: "Fonctionnalités", desc: "Choisir ce qui s'affiche : téléphone, recherche, abréviations, widgets…",
    cards: () => [featuresCard()] },
  { id: "appearance", icon: "\uE790", title: "Apparence", desc: "Thèmes de l'appli et du mini-lanceur, transparence",
    cards: (cfg) => appearanceCards(cfg) },
  { id: "general", icon: "", title: "Général", desc: "Langue, démarrage avec Windows, notifications",
    cards: (cfg) => [langCard(cfg), startupCard(cfg), notifCard(cfg)] },
  { id: "keyboard", icon: "", title: "Clavier et clic droit", desc: "Menu du texte sélectionné, entrées Declic du clic droit",
    cards: (cfg) => [selectionCard(cfg), S.data.store ? null : explorerCard(), linkCard("Recherche et abréviations", "Le raccourci de la recherche et la touche Windows sont dans la page Recherche ; les abréviations ont leur propre page.", [["Recherche", "search"], ["Abréviations", "abbrevs"]])] },
  { id: "backup", icon: "", title: "Sauvegarde et partage", desc: "Exporter, importer, copies de sécurité, corbeille",
    cards: () => [shareCard(), trashCard(), copiesCard(), dataCard(), versionsCard()] },
  { id: "updates", icon: "", title: "Mises à jour", desc: "Version installée, versions bêta",
    cards: () => [S.data.store ? storeUpdateCard() : S.data.updateRepo ? updateCard() : noUpdateCard()] },
  { id: "diagnostic", icon: "", title: "Diagnostic", desc: "Dernières exécutions, automatismes actifs, signaler un problème",
    cards: () => [runsCard(), activeAutomations(), reportCard()], after: () => loadRuns() },
  { id: "advanced", icon: "", title: "Avancé", desc: "Port réseau, repartir de zéro, réinitialiser, retirer Declic",
    cards: (cfg) => [networkCard(cfg), devCard(cfg), resetCard(), uninstallCard(), aboutCard()] },
];

// Raccourcis vers les autres pages qui ont leurs propres réglages.
const SETTINGS_LINKS = [
  { tab: "search", icon: "", title: "Recherche", desc: "Raccourci, touche Windows, disques et dossiers indexés" },
  { tab: "bridge", icon: "", title: "Téléphone", desc: "Relier un téléphone, notifications, allumer le PC à distance" },
];

// Index de la recherche dans les réglages : mots-clés → carte.
const SETTINGS_INDEX = [
  ["features", "set-features", "Fonctionnalités", "fonctionnalites fonctions masquer afficher modules profil simple features modules hide show profile"],
  ["appearance", "set-theme", "Thème de l'appli", "theme apparence couleurs sombre clair transparent flou verre mica acrylique theme appearance colors dark light blur glass"],
  ["appearance", "set-theme-launcher", "Thème du mini-lanceur", "theme mini-lanceur recherche transparent flou launcher search blur"],
  ["appearance", "set-theme-share", "Créer et partager un thème", "creer importer exporter partager theme declictheme create import export share"],
  ["general", "set-lang", "Langue", "langue language anglais english francais"],
  ["general", "set-startup", "Démarrage", "demarrage windows ouverture session autostart lancer startup sign in"],
  ["general", "set-notif", "Notifications", "notifications echec lancement prevenir failure"],
  ["keyboard", "set-selection", "Menu du texte sélectionné", "selection texte menu ctrl alt x majuscules traduire selected text uppercase translate"],
  ["keyboard", "set-explorer", "Clic droit dans l'Explorateur", "clic droit explorateur menu complet windows 10 afficher plus d'options right-click explorer full menu"],
  ["backup", "set-share", "Partager et sauvegarder", "exporter importer .declic partager sauvegarde export import share backup"],
  ["backup", "set-trash", "Corbeille des raccourcis", "corbeille supprime restaurer bin trash restore deleted"],
  ["backup", "set-copies", "Copies de sécurité", "copies securite automatique revenir en arriere restaurer ancien etat backup restore previous history undo"],
  ["backup", "set-data", "Données", "donnees dossier sauvegarde journal data folder log"],
  ["updates", "set-update", "Mises à jour", "mise a jour version beta installer update"],
  ["diagnostic", "set-runs", "Dernières exécutions", "historique executions erreurs history runs errors"],
  ["diagnostic", "set-autos", "Automatismes actifs", "automatisations automatismes couper declencheurs automations triggers"],
  ["diagnostic", "set-report", "Signaler un problème", "probleme bug rapport signaler report problem"],
  ["advanced", "set-network", "Port réseau", "port reseau pont network bridge"],
  ["advanced", "set-dev", "Mode développeur", "developpeur developer plugin connexion manifeste json declicplugin"],
  ["advanced", "set-reset", "Repartir de zéro", "reinitialiser assistant zero reset onboarding wizard"],
  ["advanced", "set-about", "À propos", "version a propos chemin about path"],
  ["@search", "set-search-open", "Raccourci de la recherche", "recherche lanceur raccourci touche windows spotlight search launcher key"],
  ["@search", "set-search-files", "Recherche de fichiers", "fichiers disques dossiers indexer exclure files drives folders index exclude"],
  ["@bridge", "", "Téléphone", "telephone iphone android pont qr ntfy notifications wake phone remote"],
  ["@abbrevs", "", "Abréviations", "abreviations texte remplacement abbreviations text expansion"],
  ["@sort", "", "Rangement des téléchargements", "rangement telechargements trier tidy downloads sort"],
  ["@clipboard", "", "Historique du presse-papier", "presse-papier historique garder clipboard history"],
];

function linkCard(title, text, links) {
  return h("div", { class: "card panel" },
    h("h2", {}, title),
    h("p", { class: "help" }, text),
    h("div", { class: "toolbar" }, links.map(([label, tab]) => h("button", { class: "btn", onclick: () => switchTab(tab) }, label))));
}

function catRow(icon, title, desc, onclick) {
  return h("button", { class: "setrow", onclick },
    h("span", { class: "ico", "aria-hidden": "true" }, icon),
    h("span", { class: "tx" }, h("strong", {}, title), h("span", {}, desc)),
    h("span", { class: "ico chev", "aria-hidden": "true" }, ""));
}

function foldText(s) { return s.toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, ""); }

function openSetting(cat, cardId) {
  if (cat.startsWith("@")) { switchTab(cat.slice(1)); }
  else switchTab("settings", cat);
  if (!cardId) return;
  setTimeout(() => {
    const el = document.getElementById(cardId);
    if (!el) return;
    el.scrollIntoView({ block: "start", behavior: "smooth" });
    el.classList.add("flash");
    setTimeout(() => el.classList.remove("flash"), 1600);
  }, 80);
}

// Réglages en deux colonnes : les catégories restent visibles à gauche (un
// sélecteur, comme la navigation), leur contenu s'affiche à droite. La
// recherche remplace le contenu par les réglages trouvés.
function renderSettings() {
  const view = $("#view-settings");
  const cfg = S.data.config;
  const cat = SETTINGS_CATS.find((c) => c.id === S.setCat) || SETTINGS_CATS[0];
  const q = h("input", { type: "search", class: "setsearch", placeholder: "Rechercher un réglage", "aria-label": "Rechercher un réglage" });
  const results = h("div", { class: "set-main setresults", hidden: true });
  const body = h("div", { class: "set-main" }, h("h2", { class: "set-title" }, cat.title), ...cat.cards(cfg));
  // Pas de titre en double quand la première carte porte déjà le nom de la catégorie.
  const firstTitle = body.querySelector(":scope > .card:first-of-type > h2");
  if (firstTitle && firstTitle.textContent.trim() === cat.title) body.querySelector(".set-title").remove();
  const catBtn = (icon, title, desc, current, onclick) => h("button", { class: "set-cat", "aria-current": current ? "page" : null, title: desc, onclick },
    h("span", { class: "ico", "aria-hidden": "true" }, icon), h("span", {}, title));
  const side = h("aside", { class: "set-side" },
    h("h1", {}, "Réglages"), q,
    h("nav", { class: "set-nav", "aria-label": "Catégories de réglages" },
      SETTINGS_CATS.map((c) => catBtn(c.icon, c.title, c.desc, c === cat, () => switchTab("settings", c.id))),
      h("div", { class: "set-sep" }, "Ailleurs dans Declic"),
      SETTINGS_LINKS.map((l) => catBtn(l.icon, l.title, l.desc, false, () => switchTab(l.tab)))),
    h("p", { class: "help set-version" }, `Declic ${S.data.version}`));
  q.addEventListener("input", () => {
    const words = foldText(q.value).split(/\s+/).filter(Boolean);
    results.hidden = !words.length; body.hidden = !!words.length;
    if (!words.length) return;
    const hits = SETTINGS_INDEX.filter(([, , title, kw]) => {
      const hay = foldText(window.t ? t(title) : title) + " " + foldText(title) + " " + kw;
      return words.every((w) => hay.includes(w));
    });
    // Un mot trouvé dans le titre passe devant un mot-clé.
    const inTitle = ([, , title]) => words.every((w) => (foldText(window.t ? t(title) : title) + " " + foldText(title)).split(/[^a-z0-9]+/).some((x) => x.startsWith(w)));
    hits.sort((a, b) => inTitle(b) - inTitle(a));
    results.replaceChildren(h("h2", { class: "set-title" }, "Réglages trouvés"), ...(hits.length ? hits.map(([c, id, title]) => {
      const where = c.startsWith("@") ? (SETTINGS_LINKS.find((l) => l.tab === c.slice(1)) || { title: "Declic" }).title : SETTINGS_CATS.find((x) => x.id === c).title;
      return catRow("", title, where, () => openSetting(c, id));
    }) : [h("p", { class: "help" }, "Aucun réglage ne correspond.")]));
  });
  q.addEventListener("keydown", (e) => { if (e.key === "Enter") results.querySelector(".setrow")?.click(); });
  view.replaceChildren(h("div", { class: "page settings" }, h("div", { class: "set-layout" }, side, h("div", { class: "set-content" }, results, body))));
  if (cat.after) cat.after();
}

// ------------------------------------------------------------ page Recherche

function renderSearchTab() {
  const view = $("#view-search");
  const cfg = S.data.config;
  const pk = cfg.paletteKey === "none" ? "" : (cfg.paletteKey || S.data.paletteKey);
  const q = h("input", { type: "search", class: "setsearch", placeholder: "Essayer : une appli, un fichier, 12*4,5, wifi…", "aria-label": "Essayer la recherche", autocomplete: "off" });
  const out = h("div", { class: "trylist" });
  let seq = 0, items = [], timer = 0;
  const draw = () => {
    out.replaceChildren(...items.slice(0, 8).map((it, i) => h("button", { class: "tryrow" + (i === 0 ? " first" : ""), onclick: () => run(it) },
      h("span", { class: "ico", "aria-hidden": "true" }, GLYPH_CHARS[it.glyph] || ""),
      h("span", { class: "tx" }, h("strong", { translate: "no" }, it.title), h("span", { translate: ["file", "folder"].includes(it.kind) ? "no" : null }, it.sub || "")),
      i === 0 ? h("kbd", {}, "Entrée") : null)));
  };
  const run = async (it) => {
    try {
      const r = await api("POST", "/api/launcher/run", { id: it.id, action: (it.actions[0] || {}).id || "open" });
      toast(r.message || `« ${it.title} »`);
    } catch (e) { toast(e.message, true); }
  };
  q.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      const my = ++seq;
      if (!q.value.trim()) { items = []; draw(); return; }
      try { const r = await api("GET", "/api/launcher/search?q=" + encodeURIComponent(q.value)); if (my === seq) { items = r.items || []; draw(); } } catch (e) { toast(e.message, true); }
    }, 90);
  });
  q.addEventListener("keydown", (e) => { if (e.key === "Enter" && items[0]) run(items[0]); });
  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" },
    h("div", {}, h("h1", {}, "Recherche"),
      h("p", { class: "lead" }, "Une fenêtre qui s'ouvre par-dessus tout, de n'importe où.",
        pk ? [" ", h("kbd", {}, prettyKey(pk)), cfg.launcherWinKey ? [" ou ", h("kbd", {}, "Win")] : null, " l'ouvre."] : null,
        " Sans rien taper : les pages de raccourcis. En tapant : applis, fichiers, raccourcis Declic, réglages de Windows, calculs, conversions, presse-papier, web.")),
    h("div", { class: "card panel" },
      h("h2", {}, "Essayer"),
      q, out,
      h("div", { class: "toolbar" }, h("button", { class: "btn", onclick: () => api("POST", "/api/palette").catch((e) => toast(e.message, true)) }, "Ouvrir la fenêtre de recherche"))),
    launcherCard(cfg))));
  setTimeout(() => q.focus(), 50);
}

const GLYPH_CHARS = {};
(function () {
  const fill = () => { (S.data && S.data.glyphs || []).forEach((g) => { GLYPH_CHARS[g.key] = String.fromCharCode(parseInt(g.code, 16)); }); };
  const timer = setInterval(() => { if (S.data) { fill(); clearInterval(timer); } }, 200);
})();

// ------------------------------------------------------------ quoi de neuf

// Les nouveautés montrées une fois après une mise à jour (les plus récentes
// d'abord ; seules celles plus récentes que la dernière version vue).
const WHATS_NEW = [
  { v: "0.28.0", icon: "\uE721", title: "Une recherche qui apprend", text: "Les suggestions et les résultats suivent l'appli où l'on travaille, l'heure et les habitudes. Tout reste sur le PC.", go: () => switchTab("search") },
  { v: "0.28.0", icon: "\uE8EA", title: "La page du téléphone suit l'appli", text: "OBS au premier plan : la page Stream s'affiche sur le téléphone. Lier une page : Accueil › Modifier la page.", go: () => switchTab("launcher") },
  { v: "0.27.1", icon: "\uE896", title: "Alléger un PDF", text: "Galerie › PDF et documents : clic droit sur un PDF pour une copie bien plus légère. Et « Séparer les pages » laisse choisir lesquelles.", go: () => switchTab("gallery") },
  { v: "0.27.1", icon: "\uE8EA", title: "Ranger sur le téléphone, en mieux", text: "Appui long n'importe où, poignée de taille aimantée à la grille, touches en 2 cases ou 2 × 2, et « Télécharger » pour les PDF reçus.", go: () => switchTab("bridge") },
  { v: "0.27.0", icon: "\uE916", title: "Une page Automatisations", text: "Tout ce qui se lance tout seul au même endroit : interrupteur, dernier lancement, minuteurs en attente, et pour un casque ce que Windows voit en ce moment.", go: () => switchTab("automations") },
  { v: "0.27.0", icon: "\uE945", title: "19 nouvelles étapes", text: "Sortie audio, volume d'une appli, luminosité, fréquence de l'écran, placer une fenêtre, souris, minuteur, « attendre que… », « répéter tant que », expressions régulières…", go: () => switchTab("shortcuts") },
  { v: "0.27.0", icon: "\uE734", title: "30 modèles de plus", text: "Galerie › Fenêtres et écrans, Casque ↔ enceintes, Pomodoro, sortie de veille, jeu au premier plan…", go: () => switchTab("gallery") },
  { v: "0.27.0", icon: "\uE9D9", title: "Plus léger", text: "La recherche cachée s'endort et rend sa mémoire ; le widget Lecture en cours pilote directement le lecteur et montre la pochette.", go: () => switchTab("launcher") },
  { v: "0.18.0", icon: "\uE790", title: "Thèmes, même transparents", text: "Réglages › Apparence : Verre, Mica, Minuit, Néon… pour l'appli et le mini-lanceur, ou un thème à soi, à partager en fichier.", go: () => switchTab("settings", "appearance") },
  { v: "0.18.0", icon: "\uE721", title: "Demander à une IA depuis la recherche", text: "Connexion « Assistant IA » : « ia » puis la question dans la recherche, la réponse s'affiche, prête à coller.", go: () => switchTab("connections") },
  { v: "0.19.0", icon: "\uE70A", title: "Téléphone et tablette", text: "Chaque appareil a ses pages, ses colonnes (portrait et paysage) et ses tailles de widgets. Une tablette en paysage affiche bien plus de touches.", go: () => switchTab("bridge") },
  { v: "0.19.0", icon: "\uE9D9", title: "Widgets façon iPhone", text: "Cinq tailles à glisser depuis le coin du widget, et deux nouveaux : Horloge et Date.", go: () => switchTab("launcher") },
  { v: "0.18.0", icon: "\uE8EA", title: "Le téléphone, page par page", text: "Ranger en glissant est fluide, « + Ajouter » montre la liste des widgets, et chaque page se règle à part sur le téléphone.", go: () => switchTab("bridge") },
  { v: "0.17.0", icon: "\uE71B", title: "Dix nouvelles connexions", text: "Home Assistant, Hue, Elgato, Nanoleaf, WLED, Shelly, Govee, VLC, Steam et Voicemeeter, plus les webhooks.", go: () => switchTab("connections") },
  { v: "0.17.0", icon: "\uE9D9", title: "Huit nouveaux widgets", text: "Volume, mélangeur par appli, OBS, minuteur, météo, variable, presse-papier et réseau : « Modifier la page » › « Ajouter un widget ».", go: () => switchTab("launcher") },
  { v: "0.17.0", icon: "\uE8A9", title: "Des pages à sa façon", text: "Colonnes au choix, widgets parmi les touches, et sur le téléphone un appui long pour tout ranger.", go: () => switchTab("launcher") },
  { v: "0.17.0", icon: "\uE896", title: "Ranger plusieurs dossiers", text: "Chaque dossier ses règles : par type, nom, âge ou taille, par année et par mois. Avec un aperçu, et rien n'est jamais supprimé.", go: () => switchTab("sort") },
  { v: "0.17.0", icon: "\uE71D", title: "Seulement ce qui sert", text: "Réglages › Fonctionnalités masque les pages inutiles, et l'éditeur range les options avancées.", go: () => switchTab("settings", "features") },
  { v: "0.17.0", icon: "\uE8B7", title: "Une touche qui suit une appli", text: "Bouton à états « Appli ouverte ou fermée » : un appui l'ouvre ou la ferme, et la touche suit l'appli.", go: () => switchTab("shortcuts") },
  { v: "0.16.0", icon: "\uE721", title: "Choisir au lieu d'écrire", text: "Dans une étape, « Choisir… » à côté d'un champ appli, fichier ou dossier : quelques lettres suffisent, comme dans la recherche.", go: () => switchTab("shortcuts") },
  { v: "0.16.0", icon: "\uE8EA", title: "Pages et widgets sur le téléphone", text: "Les pages de l'Accueil arrivent sur la télécommande (balayer pour changer), avec la lecture en cours et les performances du PC.", go: () => switchTab("bridge") },
  { v: "0.16.0", icon: "\uE71C", title: "Filtres et Galerie", text: "Des filtres dans Raccourcis (Téléphone, À états, ou les siens), et une Galerie avec recherche et 23 nouveaux modèles.", go: () => switchTab("gallery") },
  { v: "0.15.0", icon: "\uE8AB", title: "Boutons à états", text: "Une touche qui montre où on en est et change d'apparence avec : Wi-Fi, langue du clavier, micro, son, lecture en cours, OBS, ou des états à soi. Galerie › Boutons à états pour commencer.", go: () => { switchTab("gallery"); } },
  { v: "0.15.0", icon: "\uEB9F", title: "Images et emoji sur les touches", text: "Clic sur l'icône d'un raccourci : une image à soi (même un GIF animé), quelques lettres ou un emoji. Sur le PC comme sur le téléphone.", go: () => switchTab("shortcuts") },
  { v: "0.14.0", icon: "\uE71B", title: "Connexions : OBS Studio", text: "Scènes, enregistrement, stream, replay et micro d'OBS dans les raccourcis, sur le téléphone et en automatisation (« quand le stream démarre… »). Premier pas vers des connexions créées par la communauté.", go: () => switchTab("connections") },
  { v: "0.13.0", icon: "", title: "Réglages rangés par catégorie", text: "Général, Clavier, Sauvegarde, Mises à jour… avec une recherche : « port » ou « bêta » mène au bon réglage.", go: () => switchTab("settings") },
  { v: "0.13.0", icon: "", title: "Accueil et Recherche", text: "Le Lanceur s'appelle désormais Accueil, et le mini-lanceur, Recherche. Les deux ont leur place dans le menu de gauche.", go: () => switchTab("search") },
  { v: "0.12.1", icon: "", title: "Recherche sur tous les disques", text: "Cocher D:, un disque externe ou une clé USB : la recherche trouve aussi leurs fichiers.", go: () => openSetting("@search", "set-search-files") },
  { v: "0.12.0", icon: "", title: "Une recherche façon Spotlight", text: "Ctrl+Alt+Espace : applis, fichiers, réglages de Windows, calculs, web. Clic droit sur un résultat : le vrai menu de Windows. En option, la touche Windows seule l'ouvre.", go: () => api("POST", "/api/palette").catch(() => {}) },
  { v: "0.11.0", icon: "", title: "Declic en anglais", text: "Declic suit la langue de Windows. Réglages › Général › Langue pour choisir.", go: () => openSetting("general", "set-lang") },
];

function cmpVer(a, b) {
  const pa = String(a || "0").split(/[.-]/).map((x) => parseInt(x, 10) || 0), pb = String(b || "0").split(/[.-]/).map((x) => parseInt(x, 10) || 0);
  for (let i = 0; i < 3; i++) { if ((pa[i] || 0) !== (pb[i] || 0)) return (pa[i] || 0) - (pb[i] || 0); }
  return 0;
}

function openWhatsNew() {
  const cur = S.data.version;
  const seen = S.data.config.seenVersion || "0.11.0";
  const markSeen = () => saveConfig({ seenVersion: cur });
  const items = WHATS_NEW.filter((x) => cmpVer(x.v, seen) > 0 && cmpVer(x.v, cur) <= 0).slice(0, 4);
  if (!items.length) { markSeen(); return; }
  openDialog(h("div", { class: "dlg whatsnew" },
    h("div", { class: "wn-head" }, mascot({ size: 44, greet: ["hop", "wink"] }), h("h2", {}, `Quoi de neuf dans Declic ${cur}`)),
    h("ul", { class: "wn-list" }, items.map((it) => h("li", {},
      h("span", { class: "ico", "aria-hidden": "true" }, it.icon),
      h("div", { class: "meta" }, h("strong", {}, it.title), h("span", {}, it.text)),
      h("button", { class: "btn small", onclick: () => { closeDialog(); it.go(); } }, "Essayer")))),
    h("div", { class: "dlg-foot" }, h("button", { class: "btn primary", onclick: closeDialog }, "C'est noté"))));
  // Vu une fois, quelle que soit la façon de fermer.
  $("#dialog").addEventListener("close", markSeen, { once: true });
}
