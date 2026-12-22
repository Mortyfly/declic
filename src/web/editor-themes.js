"use strict";
// Apparence : thèmes de l'appli et du mini-lanceur (choisir, créer,
// importer, exporter), effet transparent flouté.

const TH = { list: [], effectOK: false };

async function loadThemes() {
  try {
    const r = await api("GET", "/api/themes");
    TH.list = r.themes || [];
    TH.effectOK = !!r.effectSupported;
  } catch (_) { TH.list = []; }
  return TH.list;
}

function themeById(id) { return TH.list.find((t) => t.id === id); }

// Applique une feuille de thème à la page ouverte (sans recharger).
function applyThemeCSS(r) {
  let st = document.getElementById("declic-theme");
  if (!st) { st = document.createElement("style"); st.id = "declic-theme"; document.head.append(st); }
  st.textContent = r.css || "";
  const root = document.documentElement;
  if (r.scheme) root.dataset.scheme = r.scheme; else delete root.dataset.scheme;
  root.classList.toggle("fx", !!r.effect);
}

async function refreshTheme(theme) {
  try { applyThemeCSS(await api("POST", "/api/themes/css", { target: "app", theme: theme || null })); } catch (_) {}
  checkWindowEffect();
}

// L'effet de fenêtre (flou) se règle à l'ouverture de la fenêtre : la
// rouvrir s'il a changé.
async function checkWindowEffect() {
  const bar = $("#fxbar");
  if (typeof window.declicWindowEffect !== "function") { if (bar) bar.remove(); return; }
  let cur = "";
  try { cur = await window.declicWindowEffect(); } catch (_) { return; }
  const t = themeById(S.data.config.theme || "");
  const want = TH.effectOK && t ? (t.effect || "") : "";
  if (cur === want) { if (bar) bar.remove(); return; }
  if (bar) return;
  document.body.append(h("div", { class: "fxbar", id: "fxbar", role: "status" },
    h("span", {}, want ? "La transparence s'applique en rouvrant la fenêtre." : "Rouvrir la fenêtre pour retirer la transparence."),
    h("button", { class: "btn primary small", onclick: () => window.declicRelaunch() }, "Rouvrir"),
    h("button", { class: "btn small", onclick: () => $("#fxbar")?.remove() }, "Plus tard")));
}

// Petit aperçu d'un thème : fond, carte, texte, accent.
function themeSwatch(t, scheme) {
  const dark = scheme ? scheme === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
  const base = t && t.base !== "auto" ? t.base === "dark" : dark;
  const c = Object.assign({}, base ? { background: "#202020", surface: "#2d2d2d", text: "#ffffff", muted: "#c5c5c5", line: "#3a3a3a" } : { background: "#f3f3f3", surface: "#ffffff", text: "#1a1a1a", muted: "#5f5f5f", line: "#e5e5e5" },
    { accent: getComputedStyle(document.documentElement).getPropertyValue("--sys-accent").trim() || "#005fb8" },
    t ? (base && t.base === "auto" && t.darkColors ? t.darkColors : t.colors) || {} : {});
  const glass = t && t.effect;
  return h("span", { class: "th-swatch" + (glass ? " glass" : ""), "aria-hidden": "true", style: { "--tb": c.background, "--ts": c.surface, "--tt": c.text, "--tm": c.muted, "--tl": c.line, "--ta": c.accent, "--tr": t && t.radius != null ? t.radius + "px" : "6px" } },
    h("span", { class: "th-card" }, h("i", { class: "l1" }), h("i", { class: "l2" }), h("i", { class: "dot" })));
}

function themeTile(t, selected, onPick) {
  const name = t ? t.name : "Windows";
  return h("button", { class: "th-tile", role: "radio", "aria-checked": String(selected), onclick: onPick, title: t && t.description ? t.description : "" },
    themeSwatch(t),
    h("span", { class: "th-name" }, h("strong", { translate: t && !t.builtin ? "no" : null }, name),
      h("small", {}, t ? (t.builtin ? (t.effect ? "Transparent" : t.base === "dark" ? "Sombre" : t.base === "light" ? "Clair" : "Suit Windows") : (t.author ? t.author : "Mon thème")) : "Clair ou sombre comme Windows")));
}

function appearanceCards(cfg) {
  const app = h("div", { class: "card panel", id: "set-theme" }, h("h2", {}, "Thème de l'appli"), h("p", { class: "help" }, "Chargement…"));
  const launcher = h("div", { class: "card panel", id: "set-theme-launcher" }, h("h2", {}, "Thème du mini-lanceur"));
  const share = h("div", { class: "card panel", id: "set-theme-share" },
    h("h2", {}, "Créer et partager"),
    h("p", { class: "help" }, "Un thème est un petit fichier .declictheme : des couleurs, un arrondi, une police et un effet, rien d'autre (ni programme ni adresse). Il s'échange comme une image et s'importe par glisser-déposer dans cette fenêtre."),
    h("div", { class: "toolbar" },
      h("button", { class: "btn primary", onclick: () => openThemeEditor(null) }, "Créer un thème"),
      h("button", { class: "btn", onclick: pickThemeFile }, "Importer un thème…")),
    h("div", { class: "toolbar" }, h("button", { class: "btn", onclick: async () => {
      try { await api("POST", "/api/themes/doc"); toast("Documentation et exemple dans Téléchargements."); } catch (e) { toast(e.message, true); }
    } }, "Format et exemple (pour créer et partager)")));
  loadThemes().then(() => {
    const cur = cfg.theme || "";
    const grid = h("div", { class: "th-grid", role: "radiogroup", "aria-label": "Thème de l'appli" },
      themeTile(null, !cur, () => chooseTheme("")),
      ...TH.list.map((t) => themeTile(t, cur === t.id, () => chooseTheme(t.id))));
    const sel = themeById(cur);
    const tools = sel ? h("div", { class: "toolbar" },
      h("button", { class: "btn", onclick: () => openThemeEditor(sel) }, sel.builtin ? "Personnaliser" : "Modifier"),
      h("button", { class: "btn", onclick: () => exportTheme(sel) }, "Exporter"),
      sel.builtin ? null : h("button", { class: "btn danger", onclick: () => deleteTheme(sel) }, "Supprimer")) : null;
    app.replaceChildren(...[h("h2", {}, "Thème de l'appli"), grid, tools,
      TH.effectOK ? null : h("p", { class: "help" }, "La transparence (Verre, Mica) demande Windows 11 (version 22H2 ou plus récente) : ici, ces thèmes restent opaques.")].filter(Boolean));
    const lt = cfg.launcherTheme || "";
    const lsel = h("select", { "aria-label": "Thème du mini-lanceur", onchange: async (e) => {
      if (await saveConfig({ launcherTheme: e.target.value })) toast("Thème du mini-lanceur appliqué à sa prochaine ouverture.");
    } },
      h("option", { value: "", selected: !lt }, "Comme l'appli"),
      h("option", { value: "default", selected: lt === "default" }, "Windows"),
      TH.list.map((t) => h("option", { value: t.id, selected: lt === t.id }, t.name)));
    // Effet console : le mini-lanceur en écran, comme les widgets.
    const look = h("div", { class: "toolbar" });
    const drawLook = () => {
      const c = S.data.config, lcd = c.launcherLook === "lcd", scr = c.launcherScreen || "";
      lsel.disabled = lcd; // l'écran remplace le thème
      const set = async (o, msg) => { if (await saveConfig(o)) { drawLook(); toast(msg || "Apparence du mini-lanceur appliquée à sa prochaine ouverture."); } };
      look.replaceChildren(h("span", { class: "help" }, "Apparence"),
        h("div", { class: "seg", role: "group", "aria-label": t("Apparence du mini-lanceur") },
          h("button", { "aria-pressed": String(!lcd), onclick: () => lcd && set({ launcherLook: "" }) }, "Touches"),
          h("button", { "aria-pressed": String(lcd), onclick: () => !lcd && set({ launcherLook: "lcd" }) }, "Effet console")),
        lcd ? h("div", { class: "ctx-swatches inline", role: "radiogroup", "aria-label": t("Couleur de l'écran") },
          SCREEN_COLORS.map(([v, l, col]) => h("button", { class: "ctx-swatch", role: "radio", "aria-checked": String(scr === v), title: t(l), "aria-label": t(l),
            style: { "--sw": col }, onclick: () => scr !== v && set({ launcherScreen: v }) }))) : "");
    };
    drawLook();
    launcher.replaceChildren(h("h2", {}, "Thème du mini-lanceur"),
      h("div", { class: "toolbar" }, h("span", { class: "help" }, "Thème"), lsel),
      look,
      h("p", { class: "help" }, "Le mini-lanceur peut avoir son propre thème : par exemple Verre pour la recherche, et un thème opaque pour l'appli. « Effet console » en fait un écran, comme les widgets, dans la couleur choisie."));
  });
  // La mascotte : animée ou immobile, et un petit terrain (deux murs, une
  // barre) pour la voir se balader.
  const pm = mascot({ size: 44, label: "Clic" });
  const stage = h("div", { class: "mascot-stage" }, h("span", { class: "ms-bar", "aria-hidden": "true" }), pm);
  if (pm) stage.style.setProperty("--bar", Math.round(pm._cell * 22.4) + "px");
  const roam = () => {
    if (!pm) return;
    const w = Math.max(30, Math.round(stage.clientWidth / 2 - 8 - pm._cell * 4.3));
    Mascot.scene(pm, ["walk:" + w, "right", "climb:R:34", "run:" + -w, "hang", "wave", "walk:" + -w, "climb:L:34", "run:" + w, "up", "wink"]);
  };
  // Tout son répertoire, à la demande.
  const TURNS = [["flip", "Salto"], ["spin", "Vrille"], ["tada", "Tada"], ["cheer", "Fête"], ["love", "Cœurs"], ["laugh", "Fou rire"], ["bow", "Révérence"], ["salute", "Salut"], ["idea", "Idée"], ["sneeze", "Éternuement"], ["shiver", "Frisson"],
    ["skate:90", "Planche"], ["roll:90", "Roulade"], ["moon:90", "Marche lunaire"], ["tiptoe:60", "Pointe des pieds"], ["pose:juggle:4500", "Jonglage"], ["pose:rope:4500", "Corde à sauter"], ["pose:read:6000", "Lecture"], ["pose:zen:6000", "Méditation"], ["pose:tunes:5000", "Musique"], ["pose:bed:6000", "Dodo"]];
  const DANCES = [["groove", "Balancé"], ["disco", "Disco"], ["robot", "Robot"], ["twist", "Twist"], ["rock", "Rock"], ["wave", "Bras en l'air"], ["shuffle", "Pas glissés"], ["floss", "Floss"], ["top", "Toupie"], ["kick", "Danse cosaque"], ["pogo", "Pogo"]];
  const turns = h("details", {}, h("summary", { class: "help", style: { cursor: "pointer" } }, "Tous ses numéros"),
    h("div", { class: "toolbar", style: { flexWrap: "wrap", marginTop: "8px" } }, TURNS.map(([k, l]) => h("button", { class: "btn small", onclick: () => { if (pm) Mascot.scene(pm, /:\d+$/.test(k) && !k.startsWith("pose") ? [k, k.replace(":", ":-")] : [k]); } }, l))),
    h("div", { class: "help", style: { marginTop: "8px" } }, "Ses danses"),
    h("div", { class: "toolbar", style: { flexWrap: "wrap", marginTop: "4px" } }, DANCES.map(([k, l]) => h("button", { class: "btn small", onclick: () => { if (pm) Mascot.scene(pm, ["pose:d-" + k + ":5000"]); } }, l))));
  // Balades dans l'appli : Jamais, Parfois (par défaut), Souvent, Toujours.
  const lvl = cfg.mascotRoam || "";
  const roamSeg = h("div", { class: "seg", role: "group", "aria-label": t("Se balader dans l'appli") },
    [["off", "Jamais"], ["", "Parfois"], ["often", "Souvent"], ["always", "Toujours"]].map(([v, l]) => {
      const b = h("button", { "aria-pressed": String(lvl === v), onclick: async () => {
        if (await saveConfig({ mascotRoam: v })) roamSeg.querySelectorAll("button").forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
      } }, l);
      return b;
    }));
  // Dans le mini-lanceur, à part : Jamais, Discret (par défaut), Vivant.
  const pl = cfg.mascotLauncher || "";
  const launchSeg = h("div", { class: "seg", role: "group", "aria-label": t("Dans le mini-lanceur") },
    [["off", "Jamais"], ["", "Discret"], ["lively", "Vivant"]].map(([v, l]) => {
      const b = h("button", { "aria-pressed": String(pl === v), onclick: async () => {
        if (await saveConfig({ mascotLauncher: v })) launchSeg.querySelectorAll("button").forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
      } }, l);
      return b;
    }));
  const mas = h("div", { class: "card panel", id: "set-mascot" }, h("h2", {}, "Clic, la mascotte"),
    stage,
    h("div", { class: "toolbar" }, h("button", { class: "btn", onclick: roam }, "Le voir se balader"),
      window.MascotRoam ? h("button", { class: "btn", title: t("Une balade tout de suite, sur cette page"), onclick: () => MascotRoam.now() }, "Faire venir Clic") : null),
    turns,
    toggle("Animer la mascotte", !cfg.mascotStill, async (v) => { if (await saveConfig({ mascotStill: !v })) applyMascotStill(); }),
    h("p", { class: "help" }, "Clic salue au lancement, saute au clic et fait des clins d'œil. Sinon, il reste immobile, comme quand Windows réduit les animations."),
    h("div", { class: "toolbar" }, h("span", { class: "help" }, "Se balader dans l'appli"), roamSeg),
    h("p", { class: "help" }, "De temps en temps, il marche sur les touches et les cartes, grimpe, fait la sieste quand rien ne bouge et réagit aux raccourcis lancés. Il ne passe jamais sur ce qui se clique sans s'écarter, et part dès qu'on tape au clavier. Il s'attrape et se lance à la souris."),
    h("p", { class: "help" }, "Un raccourci qui dure : il court dessus jusqu'à la fin. Après 23 h, il se couche. Il fête le 100ᵉ lancement (puis le 500ᵉ, le 1000ᵉ…), change de tenue selon la saison et adore les caresses : passer plusieurs fois la souris sur lui."),
    h("p", { class: "help" }, "Avec « Toujours », il reste en permanence sur la page et passe d'un bloc à l'autre. Pendant ses balades, sa place près du nom de l'appli reste vide."),
    h("div", { class: "toolbar" }, h("span", { class: "help" }, "Dans le mini-lanceur"), launchSeg),
    h("p", { class: "help" }, "Discret : il est posé au bout de la barre de recherche, suit des yeux ce qui est tapé et choisi, se gratte la tête quand rien ne correspond et montre les calculs. Vivant : en plus, il arrive en se hissant, saute sur la touche lancée et bâille quand rien ne se passe."));
  return [app, helpCard(), launcher, mas, share];
}

async function chooseTheme(id) {
  if (!(await saveConfig({ theme: id }))) return;
  await refreshTheme();
  renderSettings();
}

async function exportTheme(t) {
  try { await api("POST", `/api/themes/${encodeURIComponent(t.id)}/export`); toast("Thème enregistré dans Téléchargements."); } catch (e) { toast(e.message, true); }
}

async function deleteTheme(t) {
  if (!confirm(t(`Supprimer le thème « ${t.name} » ?`))) return;
  try {
    await api("DELETE", `/api/themes/${encodeURIComponent(t.id)}`);
    S.data = await api("GET", "/api/state");
    await loadThemes(); await refreshTheme(); renderSettings();
    toast("Thème supprimé.");
  } catch (e) { toast(e.message, true); }
}

// ------------------------------------------------------------ import

function pickThemeFile() {
  const input = h("input", { type: "file", accept: ".declictheme,.json", hidden: true, onchange: async (e) => {
    const f = e.target.files[0];
    input.remove();
    if (f) await importThemeText(await f.text());
  } });
  document.body.append(input);
  input.click();
}

async function importThemeText(text) {
  let r;
  try { r = await api("POST", "/api/themes/check", JSON.parse(text)); }
  catch (e) { toast(e instanceof SyntaxError ? t("Fichier de thème illisible (JSON attendu).") : e.message, true); return; }
  const th = r.theme;
  if (themeById(th.id)?.builtin) { toast(t("Ce thème porte le nom d'un thème fourni : le personnaliser à la place."), true); return; }
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, r.exists ? "Mettre à jour le thème" : "Ajouter un thème"),
    h("div", { class: "th-import" }, themeSwatch(th), h("div", {},
      h("h3", { translate: "no" }, th.name), h("p", { class: "help" }, th.description || ""),
      th.author ? h("p", { class: "help" }, "Auteur : ", h("span", { translate: "no" }, th.author)) : null)),
    h("p", { class: "help" }, "Un thème ne contient que des couleurs et des réglages d'affichage."),
    h("div", { class: "dlg-foot" },
      h("button", { class: "btn", onclick: closeDialog }, "Annuler"),
      h("button", { class: "btn", onclick: async () => { if (await saveTheme(th, false)) closeDialog(); } }, "Ajouter"),
      h("button", { class: "btn primary", onclick: async () => { if (await saveTheme(th, true)) closeDialog(); } }, "Ajouter et utiliser"))));
}

async function saveTheme(th, use) {
  try {
    const saved = await api("POST", "/api/themes", th);
    await loadThemes();
    if (use) await saveConfig({ theme: saved.id });
    await refreshTheme();
    if (S.tab === "settings") renderSettings();
    toast(use ? t(`Thème « ${saved.name} » appliqué.`) : t(`Thème « ${saved.name} » ajouté.`));
    return true;
  } catch (e) { toast(e.message, true); return false; }
}

// Fichiers .declictheme déposés n'importe où dans la fenêtre.
window.addEventListener("drop", async (e) => {
  const files = [...(e.dataTransfer?.files || [])];
  if (!files.length || !files.every((f) => f.name.toLowerCase().endsWith(".declictheme"))) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  dragDepth = 0; $("#dropveil").hidden = true; document.body.classList.remove("dragging");
  await loadThemes();
  for (const f of files) await importThemeText(await f.text());
}, true);

// ------------------------------------------------------------ éditeur de thème

const THEME_COLORS = [
  ["background", "Fond"], ["surface", "Cartes"], ["text", "Texte"], ["muted", "Texte secondaire"], ["line", "Bordures"], ["accent", "Accent"],
];

function slugTheme(s) {
  return s.toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 24) || "theme";
}

function openThemeEditor(src) {
  const own = src && !src.builtin;
  const th = JSON.parse(JSON.stringify(src || { name: t("Mon thème"), base: "auto", colors: {} }));
  delete th.builtin;
  if (!own) { th.name = src ? t(`${src.name} perso`) : th.name; th.author = ""; th.id = ""; }
  th.colors = th.colors || {};
  th.darkColors = th.darkColors || null;
  let editDark = false;
  let pvTimer = 0;
  const preview = () => { clearTimeout(pvTimer); pvTimer = setTimeout(() => refreshTheme(build()), 120); };
  const build = () => {
    const out = { ...th, id: th.id || slugTheme(th.name) + "-" + Math.random().toString(36).slice(2, 6) };
    if (out.base !== "auto") delete out.darkColors;
    if (!out.effect) { delete out.effect; delete out.opacity; }
    return out;
  };
  const name = h("input", { type: "text", value: th.name, maxlength: 40, "aria-label": "Nom du thème", oninput: (e) => { th.name = e.target.value; } });
  const author = h("input", { type: "text", value: th.author || "", maxlength: 40, placeholder: "Pseudo (facultatif)", "aria-label": "Auteur", oninput: (e) => { th.author = e.target.value; } });
  const colorsBox = h("div", { class: "th-colors" });
  const drawColors = () => {
    const set = editDark ? (th.darkColors = th.darkColors || {}) : th.colors;
    colorsBox.replaceChildren(...THEME_COLORS.map(([k, label]) => {
      const inp = h("input", { type: "color", value: set[k] || "#888888", "aria-label": label, oninput: (e) => { set[k] = e.target.value; row.classList.remove("unset"); preview(); } });
      const row = h("label", { class: "th-color" + (set[k] ? "" : " unset") }, inp, h("span", {}, label),
        h("button", { class: "btn small th-reset", title: "Revenir à la couleur de Windows", "aria-label": "Revenir à la couleur de Windows", onclick: (e) => { e.preventDefault(); delete set[k]; row.classList.add("unset"); preview(); } }, "↺"));
      return row;
    }));
  };
  const darkSeg = h("div", { class: "toolbar th-darkseg" });
  const drawDarkSeg = () => {
    darkSeg.hidden = th.base !== "auto";
    darkSeg.replaceChildren(h("span", { class: "help" }, "Couleurs pour"),
      h("div", { class: "seg", role: "group" }, [[false, "Windows en clair"], [true, "Windows en sombre"]].map(([d, l]) => h("button", { "aria-pressed": String(editDark === d), onclick: () => { editDark = d; drawDarkSeg(); drawColors(); } }, l))));
  };
  const base = h("select", { "aria-label": "Clair ou sombre", onchange: (e) => { th.base = e.target.value; if (th.base !== "auto") editDark = false; drawDarkSeg(); drawColors(); preview(); } },
    [["auto", "Suit Windows"], ["light", "Toujours clair"], ["dark", "Toujours sombre"]].map(([v, l]) => h("option", { value: v, selected: (th.base || "auto") === v }, l)));
  const opacity = h("input", { type: "range", min: 15, max: 100, value: Math.round((th.opacity || 0.6) * 100), "aria-label": "Opacité du fond",
    oninput: (e) => { th.opacity = e.target.value / 100; preview(); } });
  const opRow = h("div", { class: "toolbar" }, h("span", { class: "help" }, "Opacité du fond"), opacity);
  const effect = h("select", { "aria-label": "Effet de fenêtre", onchange: (e) => { th.effect = e.target.value; if (th.effect && !th.opacity) th.opacity = 0.6; opRow.hidden = !th.effect; preview(); } },
    [["", "Aucun (opaque)"], ["acrylic", "Verre : bureau flouté"], ["mica", "Mica : teinte du fond d'écran (Windows 11)"]].map(([v, l]) => h("option", { value: v, selected: (th.effect || "") === v }, l)));
  opRow.hidden = !th.effect;
  const radius = h("input", { type: "range", min: 0, max: 16, value: th.radius != null ? th.radius : 8, "aria-label": "Arrondi",
    oninput: (e) => { th.radius = parseInt(e.target.value, 10); preview(); } });
  const font = h("input", { type: "text", value: th.font || "", maxlength: 40, placeholder: "Segoe UI (par défaut)", "aria-label": "Police", onchange: (e) => { th.font = e.target.value.trim(); preview(); } });
  drawColors(); drawDarkSeg();
  const cancel = () => { closeDialog(); refreshTheme(); };
  const dlg = openDialog(h("div", { class: "dlg th-editor" },
    h("h2", {}, own ? "Modifier le thème" : "Créer un thème"),
    h("p", { class: "help" }, "L'appli prend le thème pendant les réglages, pour juger sur pièce."),
    h("div", { class: "th-form" },
      h("label", {}, h("span", {}, "Nom"), name),
      h("label", {}, h("span", {}, "Auteur"), author),
      h("label", {}, h("span", {}, "Clair ou sombre"), base)),
    darkSeg,
    colorsBox,
    h("div", { class: "th-form" },
      h("label", {}, h("span", {}, "Effet de fenêtre"), effect),
      h("label", {}, h("span", {}, "Arrondi"), radius),
      h("label", {}, h("span", {}, "Police"), font)),
    opRow,
    TH.effectOK ? null : h("p", { class: "help" }, "La transparence demande Windows 11 (version 22H2 ou plus récente) : ici, l'effet est ignoré."),
    h("div", { class: "dlg-foot" },
      h("button", { class: "btn", onclick: cancel }, "Annuler"),
      h("button", { class: "btn primary", onclick: async () => {
        if (!th.name.trim()) { toast("Donner un nom au thème.", true); return; }
        if (await saveTheme(build(), true)) closeDialog();
      } }, "Enregistrer et utiliser"))));
  dlg.addEventListener("cancel", () => refreshTheme(), { once: true });
  preview();
}

// Fenêtre ouverte avec un autre effet que celui du thème : le proposer.
setTimeout(async () => {
  if (typeof window.declicWindowEffect !== "function" || !S.data) return;
  await loadThemes();
  checkWindowEffect();
}, 1500);

// Explications : « discrètes » (par défaut) range chaque texte d'aide long
// derrière un petit « ? » posé à côté de son titre ; « affichées » montre
// tout, comme avant. La page se lit d'abord par ses titres et ses commandes.
const HELP_KEY = "declic.help";
function helpMode() { try { return localStorage.getItem(HELP_KEY) === "full" ? "full" : "short"; } catch (_) { return "short"; } }
function applyHelpMode(m) { document.documentElement.dataset.help = m; }
applyHelpMode(helpMode());

(() => {
  const LONG = 64; // en dessous, la phrase reste visible (légende courte)
  const HEAD = "h1, h2, h3, legend, summary, .w-title, .panel > strong";
  const BOUND = ".card, .panel, .page-inner, .editor-inner, section, details, .library";
  // Où poser le « ? » d'un texte d'aide, par ordre de préférence :
  // 1. l'étiquette du champ qui le contient ou qu'il suit ;
  // 2. l'interrupteur ou la ligne de commandes juste au-dessus ;
  // 3. le titre de la section où il se trouve (en remontant les frères, puis
  //    les parents, sans sortir de la carte).
  // Sans rien de tout ça : null, le texte reste visible sur une ligne.
  const labelText = (el) => el.querySelector(":scope > span:first-child, :scope > strong:first-child") || null;
  const headingFor = (p) => {
    const lab = p.closest("label.field");
    if (lab) return labelText(lab);
    const prev = p.previousElementSibling;
    if (prev) {
      if (prev.matches("label.field")) return labelText(prev);
      if (prev.matches(".field") && prev.querySelector(":scope > label.switch")) return prev.querySelector(":scope > label.switch");
      if (prev.matches(HEAD)) return prev;
      if (prev.matches("label.switch, .switch, .toolbar, .inline-field, .row, .w-row, .panel-row")) return prev.matches(".panel-row") ? prev.querySelector(HEAD) || prev : prev;
    }
    for (let node = p; node && node.parentElement; node = node.parentElement) {
      for (let el = node.previousElementSibling; el; el = el.previousElementSibling) {
        if (el.matches(HEAD)) return el;
        const inner = el.querySelectorAll && el.querySelectorAll("h1, h2, h3, legend");
        if (inner && inner.length && !el.matches("details:not([open]), dialog")) return inner[inner.length - 1];
      }
      if (node.parentElement.matches(BOUND)) {
        const first = node.parentElement.querySelector(":scope > " + HEAD.split(", ").join(", :scope > "));
        return first && first !== p ? first : null;
      }
    }
    return null;
  };
  const button = (paras) => {
    const b = h("button", { type: "button", class: "qhelp", "aria-expanded": "false", title: t("Afficher l'explication"), "aria-label": t("Afficher l'explication") }, "?");
    b.addEventListener("click", (e) => {
      e.preventDefault(); e.stopPropagation();
      const open = b.getAttribute("aria-expanded") !== "true";
      b.setAttribute("aria-expanded", String(open));
      b.title = t(open ? "Masquer l'explication" : "Afficher l'explication");
      paras.forEach((x) => x.classList.toggle("open", open));
    });
    return b;
  };
  const mark = () => {
    for (const p of document.querySelectorAll("p.help:not([data-cl]), p.lead:not([data-cl])")) {
      p.dataset.cl = "";
      // Seulement dans les pages : ni l'accueil des nouveaux, ni les boîtes de
      // dialogue (où chaque mot compte), ni un texte qui contient un bouton.
      if (p.textContent.trim().length < LONG || p.querySelector("button, input, select, textarea, a")) continue;
      if (!p.closest(".page, .editor, .library") || p.closest("dialog, .onboarding, .ob-card, .toast, .banner, .wcell, .launch-empty")) continue;
      const head = headingFor(p);
      p.classList.add("hideable");
      if (head) {
        if (!head.qhelpParas) { head.qhelpParas = []; head.append(button(head.qhelpParas)); }
        head.qhelpParas.push(p);
      } else {
        // Rien où s'accrocher : le texte reste là, sur une ligne ; un clic le déplie.
        p.classList.remove("hideable");
        p.classList.add("clamp");
        p.title = t("Cliquer pour lire la suite");
        p.addEventListener("click", () => { p.classList.toggle("open"); p.title = p.classList.contains("open") ? "" : t("Cliquer pour lire la suite"); });
      }
    }
  };
  let queued = false;
  new MutationObserver(() => {
    if (queued) return;
    queued = true;
    requestAnimationFrame(() => { queued = false; mark(); });
  }).observe(document.documentElement, { childList: true, subtree: true });
  mark();
})();

function helpCard() {
  const cur = helpMode();
  const opt = (v, title, desc) => h("label", { class: "help-opt" },
    h("input", { type: "radio", name: "help-mode", value: v, checked: cur === v, onchange: () => {
      try { localStorage.setItem(HELP_KEY, v); } catch (_) {}
      applyHelpMode(v);
    } }),
    h("span", {}, h("strong", {}, title), h("small", {}, desc)));
  return h("div", { class: "card panel", id: "set-help" },
    h("h2", {}, "Explications"),
    h("div", { class: "help-opts", role: "radiogroup", "aria-label": "Explications" },
      opt("short", "Discrètes", "Les textes longs se rangent derrière un « ? » à côté de leur titre."),
      opt("full", "Affichées", "Tout le texte est affiché.")));
}
