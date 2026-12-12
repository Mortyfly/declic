"use strict";
// Page Rangement : plusieurs dossiers, chacun ses règles et son rythme.
// Rien n'est jamais supprimé ; chaque rangement s'annule.

const SORT_TYPES = [
  ["", "Tous les types"],
  ["Images", "Images", ["jpg", "jpeg", "png", "gif", "webp", "heic", "bmp", "svg", "avif"]],
  ["Documents", "Documents", ["pdf", "doc", "docx", "odt", "rtf", "txt", "md", "xls", "xlsx", "ods", "csv", "ppt", "pptx", "odp"]],
  ["Vidéos", "Vidéos", ["mp4", "mov", "mkv", "avi", "webm", "m4v"]],
  ["Audio", "Audio", ["mp3", "wav", "flac", "m4a", "ogg", "aac", "aif", "aiff"]],
  ["Archives", "Archives", ["zip", "rar", "7z", "tar", "gz", "xz"]],
  ["Installeurs", "Installeurs", ["exe", "msi", "msix", "appx", "msixbundle"]],
  ["custom", "Extensions au choix…"],
];
const SORT_WHEN = [["manual", "À la demande"], ["arrival", "Dès qu'un fichier arrive"], ["daily", "Chaque jour à"]];

function sortTypeOf(exts) {
  if (!exts || !exts.length) return "";
  const key = [...exts].sort().join(",");
  const hit = SORT_TYPES.find((x) => x[2] && [...x[2]].sort().join(",") === key);
  return hit ? hit[0] : "custom";
}

let sortSaveTimer = 0;
function saveSortFolders(list) {
  clearTimeout(sortSaveTimer);
  sortSaveTimer = setTimeout(() => saveConfig({ sortFolders: list }), 500);
}

async function renderSort() {
  const view = $("#view-sort");
  const folders = JSON.parse(JSON.stringify(S.data.config.sortFolders || []));
  let templates = [];
  try { templates = (await api("GET", "/api/sort")).templates || []; } catch (_) {}
  const save = () => saveSortFolders(folders);
  const list = h("div", { class: "sort-folders" });
  const draw = () => {
    list.replaceChildren(...(folders.length ? folders.map((f, i) => sortFolderCard(f, folders, save, () => { folders.splice(i, 1); save(); draw(); })) :
      [h("div", { class: "card panel" }, h("p", { class: "help" }, "Aucun dossier à ranger. « Ajouter un dossier » en propose quelques-uns tout prêts."))]));
  };
  draw();
  const add = () => {
    const pick = (tpl) => {
      closeDialog();
      const f = tpl ? JSON.parse(JSON.stringify(tpl)) : { name: "", dir: "", when: "manual", rules: [{ folder: "Images", exts: SORT_TYPES[1][2].slice() }] };
      f.id = "f" + Date.now().toString(36);
      f.open = true;
      folders.push(f); save(); draw();
      if (!tpl) openPicker("folder", (p) => { f.dir = p; f.name = f.name || p.split(/[\\/]/).pop(); save(); draw(); });
    };
    openDialog(h("div", { class: "dlg" }, h("h2", {}, "Ajouter un dossier à ranger"),
      h("p", { class: "help" }, "Partir d'un modèle (tout se modifie ensuite), ou d'un dossier au choix."),
      h("div", { class: "pick-list" },
        templates.map((tpl) => h("button", { class: "pick-row", onclick: () => pick(tpl) },
          h("span", { class: "pick-ico", "aria-hidden": "true" }, "\uE8B7"),
          h("span", { class: "tx" }, h("strong", {}, tpl.name), h("small", { translate: "no" }, tpl.dir)))),
        h("button", { class: "pick-row", onclick: () => pick(null) },
          h("span", { class: "pick-ico", "aria-hidden": "true" }, "\uE710"),
          h("span", { class: "tx" }, h("strong", {}, "Un autre dossier…"), h("small", {}, "Le choisir, puis écrire ses règles.")))),
      h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: closeDialog }, "Annuler"))));
  };
  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" },
    h("div", {},
      h("h1", {}, "Rangement"),
      h("p", { class: "lead" }, "Chaque dossier a ses règles : par type, par nom, par âge ou par taille, vers un sous-dossier (même par année et par mois). Rien n'est jamais supprimé, et chaque rangement s'annule.")),
    h("div", { class: "toolbar" },
      h("button", { class: "btn primary", onclick: add }, h("span", { class: "ico" }, "\uE710"), "Ajouter un dossier"),
      folders.length > 1 ? h("button", { class: "btn", onclick: async () => {
        await flushSortSave(folders);
        try { const r = await api("POST", "/api/sort/run", {}); toast(r.moved ? t("{} fichier(s) rangé(s).").replace("{}", r.moved) : t("Rien à ranger.")); renderSort(); } catch (e) { toast(e.message, true); }
      } }, "Tout ranger maintenant") : null),
    list)));
}

async function flushSortSave(folders) {
  clearTimeout(sortSaveTimer);
  await saveConfig({ sortFolders: folders });
  const saved = S.data.config.sortFolders || [];
  folders.forEach((f, i) => { if (saved[i]) f.id = saved[i].id; });
}

function sortFolderCard(f, folders, save, remove) {
  const card = h("details", { class: "card sort-folder", open: f.open || null, ontoggle: (e) => { f.open = e.target.open; } });
  delete f.open;
  const whenLabel = () => (SORT_WHEN.find(([v]) => v === (f.when || "manual")) || SORT_WHEN[0])[1] + (f.when === "daily" ? " " + (f.time || "18:00") : "");
  const sub = h("small", {}, "");
  const paintSub = () => { sub.textContent = `${t(whenLabel())} · ${f.rules.length} ${t(f.rules.length > 1 ? "règles" : "règle")}${f.off ? " · " + t("en pause") : ""}`; };
  paintSub();
  const title = h("strong", { translate: "no" }, f.name || f.dir || t("Dossier"));
  card.append(h("summary", {}, h("span", { class: "ico", "aria-hidden": "true" }, "\uE8B7"), h("span", { class: "tx" }, title, sub)));

  const name = h("input", { type: "text", value: f.name || "", maxlength: "60", "aria-label": "Nom", oninput: (e) => { f.name = e.target.value; title.textContent = f.name || f.dir; save(); } });
  const dirIn = h("input", { type: "text", value: f.dir || "", "aria-label": "Dossier", translate: "no", onchange: (e) => { f.dir = e.target.value.trim(); save(); } });
  const pickDir = h("button", { class: "btn small", onclick: () => openPicker("folder", (p) => { f.dir = p; dirIn.value = p; if (!f.name) { f.name = p.split(/[\\/]/).pop(); name.value = f.name; title.textContent = f.name; } save(); }) }, "Choisir…");
  const time = h("input", { type: "time", value: f.time || "18:00", hidden: f.when !== "daily", "aria-label": "Heure", onchange: (e) => { f.time = e.target.value; save(); paintSub(); } });
  const when = h("select", { "aria-label": "Quand ranger", onchange: (e) => { f.when = e.target.value; time.hidden = f.when !== "daily"; if (f.when === "daily" && !f.time) f.time = "18:00"; save(); paintSub(); } },
    SORT_WHEN.map(([v, l]) => h("option", { value: v, selected: (f.when || "manual") === v }, l)));

  const rulesBox = h("div", { class: "sort-rules" });
  const drawRules = () => {
    rulesBox.replaceChildren(...f.rules.map((r, i) => sortRuleRow(f, r, () => { save(); paintSub(); }, () => { f.rules.splice(i, 1); save(); paintSub(); drawRules(); })));
    if (!f.rules.length) rulesBox.append(h("p", { class: "help" }, "Aucune règle : rien ne sera rangé."));
  };
  drawRules();

  const history = h("ul", { class: "moves" });
  const loadHistory = async () => {
    try {
      const r = await api("GET", "/api/sort?folder=" + encodeURIComponent(f.id));
      history.replaceChildren(...(r.journal.length ? r.journal.slice(0, 40).map((m) => h("li", {},
        h("time", {}, ago(m.at)),
        h("span", { translate: "no" }, m.from.split(/[\\/]/).pop() + " → " + shortDest(f.dir, m.to)))) : [h("li", { class: "help" }, "Aucun fichier rangé pour l'instant.")]));
    } catch (_) {}
  };
  const histBox = h("details", { class: "sort-history", ontoggle: (e) => { if (e.target.open) loadHistory(); } }, h("summary", {}, "Historique"), history);

  const run = async () => {
    await flushSortSave(folders);
    try {
      const r = await api("POST", "/api/sort/run", { folder: f.id });
      toast(r.moved ? t("{} fichier(s) rangé(s).").replace("{}", r.moved) : t("Rien à ranger."));
      if (histBox.open) loadHistory();
    } catch (e) { toast(e.message, true); }
  };
  card.append(h("div", { class: "sort-body" },
    h("div", { class: "sort-grid" },
      h("label", { class: "field" }, h("span", {}, "Nom"), name),
      h("div", { class: "field" }, h("span", {}, "Dossier à ranger"), h("div", { class: "pick-wrap" }, dirIn, pickDir)),
      h("div", { class: "field" }, h("span", {}, "Quand"), h("div", { class: "row" }, when, time))),
    toggle("En pause (ne range rien tout seul)", !!f.off, (v) => { f.off = v; save(); paintSub(); }),
    h("h3", {}, "Règles"),
    h("p", { class: "help" }, "Seuls les fichiers posés directement dans le dossier sont rangés (les sous-dossiers ne sont jamais touchés). Chaque fichier suit la première règle qui lui correspond. Dans « Vers » : un sous-dossier, un chemin complet, et {{année}}, {{mois}}, {{jour}}, {{ext}} (date du fichier)."),
    rulesBox,
    h("div", {}, h("button", { class: "btn small", onclick: () => { f.rules.push({ folder: "", exts: [] }); save(); paintSub(); drawRules(); } }, h("span", { class: "ico" }, "\uE710"), "Ajouter une règle")),
    h("div", { class: "toolbar sort-actions" },
      h("button", { class: "btn", onclick: () => sortPreview(f, run) }, h("span", { class: "ico" }, "\uE7B3"), "Aperçu"),
      h("button", { class: "btn primary", onclick: run }, "Ranger maintenant"),
      h("button", { class: "btn", onclick: async () => {
        try { const r = await api("POST", "/api/sort/undo", { folder: f.id }); toast(t("{} fichier(s) remis en place.").replace("{}", r.restored)); if (histBox.open) loadHistory(); }
        catch (e) { toast(e.message, true); }
      } }, "Annuler le dernier rangement"),
      h("span", { class: "spacer" }),
      h("button", { class: "btn danger ghost", onclick: () => { if (confirm(t("Retirer ce dossier du rangement ? Ses fichiers ne sont pas touchés."))) remove(); } }, "Retirer")),
    histBox));
  return card;
}

function shortDest(base, to) {
  const b = (base || "").replace(/[\\/]+$/, "");
  if (b && to.toLowerCase().startsWith(b.toLowerCase())) return to.slice(b.length + 1).split(/[\\/]/).slice(0, -1).join(" › ") || "…";
  return to.split(/[\\/]/).slice(0, -1).join("\\");
}

function sortRuleRow(f, r, save, remove) {
  r.exts = r.exts || [];
  const type = sortTypeOf(r.exts);
  const exts = h("input", { type: "text", value: type === "custom" ? r.exts.join(", ") : "", placeholder: "pdf, docx", "aria-label": "Extensions", hidden: type !== "custom",
    oninput: (e) => { r.exts = e.target.value.split(/[\s,;]+/).map((x) => x.replace(/^\./, "")).filter(Boolean); save(); } });
  const typeSel = h("select", { "aria-label": "Type de fichier", onchange: (e) => {
    const v = e.target.value;
    const preset = SORT_TYPES.find((x) => x[0] === v);
    exts.hidden = v !== "custom";
    r.exts = v === "custom" ? exts.value.split(/[\s,;]+/).filter(Boolean) : preset && preset[2] ? preset[2].slice() : [];
    if (preset && preset[2] && !r.folder) { r.folder = t(preset[0]); dest.value = r.folder; }
    save();
  } }, SORT_TYPES.map(([v, l]) => h("option", { value: v, selected: v === type }, l)));
  const dest = h("input", { type: "text", value: r.folder || "", placeholder: "Images, Captures/{{année}}, D:\\Archives", "aria-label": "Vers", oninput: (e) => { r.folder = e.target.value; save(); } });
  const num = (key, label, unit, attrs = {}) => h("label", { class: "sort-cond" }, h("span", {}, label),
    h("input", { type: "number", min: "0", value: r[key] || "", placeholder: "—", style: { width: "72px" }, ...attrs, oninput: (e) => { r[key] = parseFloat(e.target.value) || 0; save(); } }), h("span", {}, unit));
  const warn = h("p", { class: "warn-line small", hidden: true }, "Choisir au moins une condition : un type, un nom, un âge ou une taille.");
  const check = () => { warn.hidden = !!(r.exts.length || (r.name || "").trim() || r.olderDays > 0 || r.minMB > 0); };
  const save0 = save;
  save = () => { check(); save0(); };
  setTimeout(check, 0);
  return h("div", { class: "sort-rule" },
    h("div", { class: "sort-rule-main" },
      h("label", { class: "sort-cond" }, h("span", {}, "Fichiers"), typeSel, exts),
      h("label", { class: "sort-cond grow" }, h("span", {}, "vers"), dest),
      h("button", { class: "icon-btn danger", title: "Supprimer la règle", "aria-label": "Supprimer la règle", onclick: remove }, "\uE74D")),
    h("div", { class: "sort-rule-more" },
      h("label", { class: "sort-cond" }, h("span", {}, "dont le nom contient"),
        h("input", { type: "text", value: r.name || "", placeholder: "—", style: { width: "130px" }, "aria-label": "Le nom contient", oninput: (e) => { r.name = e.target.value; save(); } })),
      num("olderDays", "plus vieux que", "jours", { step: "1" }),
      num("minMB", "plus gros que", "Mo", { step: "any" })),
    warn);
}

async function sortPreview(f, run) {
  let r;
  try { r = await api("POST", "/api/sort/preview", f); } catch (e) { toast(e.message, true); return; }
  const moves = r.moves || [];
  const groups = new Map();
  for (const m of moves) {
    const k = shortDest(f.dir, m.to);
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(m.from.split(/[\\/]/).pop());
  }
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, "Aperçu : ", h("span", { translate: "no" }, f.name || f.dir)),
    h("p", { class: "help" }, moves.length ? t("{} fichier(s) seraient rangés. Rien n'a encore bougé.").replace("{}", moves.length) : t("Rien à ranger avec ces règles pour l'instant.")),
    h("div", { class: "sort-preview" }, [...groups].map(([k, names]) => h("div", {},
      h("strong", { translate: "no" }, "→ " + k, h("small", {}, ` (${names.length})`)),
      h("ul", { translate: "no" }, names.slice(0, 50).map((n) => h("li", {}, n)), names.length > 50 ? h("li", { class: "help" }, `+ ${names.length - 50}`) : null)))),
    h("div", { class: "dlg-foot" },
      h("button", { class: "btn", onclick: closeDialog }, "Fermer"),
      moves.length ? h("button", { class: "btn primary", onclick: () => { closeDialog(); run(); } }, t("Ranger ces {} fichiers").replace("{}", moves.length)) : null)));
}
