"use strict";
// Connexions installées depuis un fichier (.declicplugin), mode développeur,
// export d'une page, widgets déclarés par les connexions.

// ------------------------------------------------------------ importer une connexion

function pickPluginFile() {
  const input = h("input", { type: "file", accept: ".declicplugin,.json", hidden: true, onchange: async (e) => {
    const f = e.target.files[0];
    input.remove();
    if (f) importPluginText(await f.text());
  } });
  document.body.append(input);
  input.click();
}

async function importPluginText(text) {
  let pv;
  try { pv = await api("POST", "/api/plugins/preview", { data: text }); } catch (e) { toast(e.message, true); return; }
  const m = pv.manifest;
  const hostOf = (m.http && m.http.base) || "";
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, pv.replaces ? "Mettre à jour la connexion" : "Ajouter une connexion"),
    h("div", { class: "plug-head" },
      h("span", { class: "ico-badge", style: { background: m.color || "#8E8E93" }, "aria-hidden": "true" }, glyphChar(m.glyph) || ""),
      h("div", { class: "plug-title" }, h("h2", { translate: "no" }, m.name, " ", h("small", { class: "help" }, m.version || "")), h("p", { class: "help" }, m.description || ""))),
    h("ul", { class: "import-list" },
      h("li", {}, `${(m.actions || []).length} étape(s), ${(m.states || []).length} état(s), ${(m.widgets || []).length} widget(s)`),
      m.author ? h("li", {}, "Auteur : ", h("span", { translate: "no" }, m.author)) : null,
      h("li", { class: "risk" }, "Contacte uniquement : ", h("code", { translate: "no" }, hostOf), " (adresse à régler ensuite)")),
    h("p", { class: "help" }, "Une connexion « web » ne contient pas de programme : Declic envoie seulement les requêtes qu'elle décrit, à l'adresse indiquée dans ses réglages."),
    h("div", { class: "dlg-foot" },
      h("button", { class: "btn", onclick: closeDialog }, "Annuler"),
      h("button", { class: "btn primary", onclick: async () => {
        try {
          const r = await api("POST", "/api/plugins/install", { data: text });
          closeDialog();
          S.data = await api("GET", "/api/state");
          toast(t("Connexion ajoutée : ") + r.manifest.name);
          switchTab("connections");
        } catch (e) { toast(e.message, true); }
      } }, pv.replaces ? "Mettre à jour" : "Ajouter"))));
}

async function uninstallPluginUI(p) {
  if (!confirm(t("Retirer la connexion « {} » ? Ses étapes ne marcheront plus dans les raccourcis.").replace("{}", p.name))) return;
  try {
    await api("DELETE", "/api/plugins/" + encodeURIComponent(p.id));
    S.data = await api("GET", "/api/state");
    renderConnections();
  } catch (e) { toast(e.message, true); }
}

// Fichiers .declicplugin déposés n'importe où dans la fenêtre.
window.addEventListener("drop", async (e) => {
  const files = [...(e.dataTransfer?.files || [])];
  if (!files.length || !files.every((f) => f.name.toLowerCase().endsWith(".declicplugin"))) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  dragDepth = 0; $("#dropveil").hidden = true; document.body.classList.remove("dragging");
  for (const f of files) await importPluginText(await f.text());
}, true);

// ------------------------------------------------------------ mode développeur

function devCard(cfg) {
  return h("div", { class: "card panel", id: "set-dev" },
    h("h2", {}, "Mode développeur"),
    toggle("Outils pour créer des connexions : essayer une action, journal, manifeste à coller", !!cfg.devMode, async (v) => { await saveConfig({ devMode: v }); renderSettings(); }),
    h("p", { class: "help" }, "Une connexion « web » est un fichier JSON (.declicplugin) : ses étapes, ses états, ses widgets. Le bouton « Exemple et documentation » de la page Connexions donne un modèle commenté."));
}

function devManifestCard() {
  const ta = h("textarea", { rows: "8", class: "mono", placeholder: '{ "id": "ma-connexion", "name": "…", "http": { "base": "http://{{host}}" }, … }', "aria-label": "Manifeste" });
  const out = h("p", { class: "help" });
  return h("div", { class: "card panel dev-card" },
    h("h2", {}, "Essayer un manifeste"),
    h("p", { class: "help" }, "Coller le contenu d'un .declicplugin : « Vérifier » signale les erreurs, « Installer » l'ajoute (ou le met à jour) tout de suite."),
    ta, out,
    h("div", { class: "toolbar" },
      h("button", { class: "btn", onclick: async () => {
        try { const r = await api("POST", "/api/plugins/preview", { data: ta.value }); out.textContent = t("Manifeste valide : ") + r.manifest.name; out.className = "help ok"; }
        catch (e) { out.textContent = e.message; out.className = "help warn"; }
      } }, "Vérifier"),
      h("button", { class: "btn primary", onclick: () => importPluginText(ta.value) }, "Installer")));
}

function devPluginTools(p) {
  const acts = p.actions || [];
  if (!acts.length) return null;
  const sel = h("select", { "aria-label": "Action" }, acts.map((a) => h("option", { value: a.id }, a.name)));
  const params = h("textarea", { rows: "3", class: "mono", "aria-label": "Paramètres (JSON)", placeholder: '{ "entity": "light.salon" }' });
  const fillParams = () => {
    const a = acts.find((x) => x.id === sel.value);
    const o = {};
    for (const f of (a && a.fields) || []) o[f.key] = f.default || "";
    params.value = JSON.stringify(o, null, 1);
  };
  sel.addEventListener("change", fillParams);
  fillParams();
  const out = h("pre", { class: "dev-out", hidden: true });
  const log = h("pre", { class: "dev-out" });
  const loadLog = async () => { try { const l = await api("GET", `/api/plugins/${encodeURIComponent(p.id)}/log`); log.textContent = l.length ? l.slice(-30).join("\n") : t("Journal vide."); } catch (_) {} };
  return h("details", { class: "dev-tools", ontoggle: (e) => { if (e.target.open) loadLog(); } },
    h("summary", {}, "Outils développeur"),
    h("div", { class: "dev-grid" },
      h("label", { class: "field" }, h("span", {}, "Action"), sel),
      h("label", { class: "field" }, h("span", {}, "Paramètres (JSON)"), params)),
    h("div", { class: "toolbar" },
      h("button", { class: "btn primary", onclick: async () => {
        let body;
        try { body = { action: sel.value, params: JSON.parse(params.value || "{}") }; } catch (e) { toast(t("JSON invalide : ") + e.message, true); return; }
        for (const k of Object.keys(body.params)) body.params[k] = String(body.params[k]);
        try {
          const r = await api("POST", `/api/plugins/${encodeURIComponent(p.id)}/test`, body);
          out.hidden = false;
          out.textContent = (r.error ? "✗ " + r.error : "✓ " + (r.result || t("(réponse vide)"))) + `\n— ${r.ms} ms`;
          loadLog();
        } catch (e) { toast(e.message, true); }
      } }, "Essayer"),
      h("button", { class: "btn", onclick: loadLog }, "Rafraîchir le journal")),
    out, h("h3", {}, "Journal"), log);
}

// ------------------------------------------------------------ exporter une page

async function exportPageUI(page) {
  try {
    const r = await api("POST", `/api/pages/${encodeURIComponent(page.id)}/export`);
    toast(t("Page exportée dans Téléchargements : ") + r.path.split(/[\\/]/).pop());
  } catch (e) { toast(e.message, true); }
}

// ------------------------------------------------------------ widgets des connexions

function pluginWidgetList() {
  const out = [];
  for (const p of pluginList()) {
    if (!p.enabled) continue;
    for (const w of p.widgets || []) out.push({ id: "p." + p.id + "." + w.id, name: w.name, plugin: p.name, icon: glyphChar(w.glyph || p.glyph) || "" });
  }
  return out;
}

// Jauge fine sous une mesure (rien si la connexion n'en demande pas).
function statBar() { return h("span", { class: "w-stat-bar", hidden: true }, h("i", {})); }
function setStatBar(bar, pct, hot) {
  bar.hidden = !(pct >= 0);
  bar.classList.toggle("hot", !!hot);
  bar.firstChild.style.width = Math.max(0, pct || 0) + "%";
}
// Dès qu'une mesure se règle, les lignes viennent de widget-big.js.
function drawStats(box, values, opt) {
  if (WidgetBig.isLines(values)) { WidgetBig.lines(box, values, opt); return; }
  WidgetBig.plainStats(box);
  while (box.children.length > values.length) box.lastChild.remove();
  while (box.children.length < values.length) box.append(h("div", { class: "w-stat" }, h("span", { class: "lbl", translate: "no" }), h("b", { translate: "no" }), statBar()));
  values.forEach((v, i) => {
    const [lbl, b, bar] = box.children[i].children;
    lbl.textContent = lbl.title = v.label;
    b.replaceChildren(v.value || "—", v.unit && v.value && v.value !== "—" ? h("small", {}, v.unit) : "");
    box.children[i].classList.toggle("hot", !!v.hot);
    box.children[i].classList.toggle("long", (v.value || "").length > 7);
    setStatBar(bar, v.pct, v.hot);
  });
}

function makePluginWidget(full, icon) {
  // Comme une petite console de la connexion : son titre, une ligne d'écran
  // pour une valeur, et des touches à voyant (allumé = actif, rouge = alerte).
  const title = h("span", { translate: "no" }, "…");
  const val = h("b", { class: "w-screen-val", translate: "no" }, "");
  const bar = statBar();
  const screen = h("div", { class: "w-screen", hidden: true }, val);
  const stats = h("div", { class: "w-stats", hidden: true });
  const body = h("div", { class: "w-keys" });
  // Fondu en bas tant qu'il reste des sons plus bas dans la liste.
  const fade = () => body.classList.toggle("more", body.classList.contains("w-pads") && body.scrollTop + body.clientHeight < body.scrollHeight - 4);
  body.addEventListener("scroll", fade, { passive: true });
  const note = h("small", { class: "help" }, "");
  // Beaucoup de boutons (soundboard) : grille de pads qui défile, et un filtre.
  const filter = h("input", { type: "search", class: "w-filter", placeholder: t("Filtrer…"), hidden: true, "aria-label": t("Filtrer"),
    oninput: () => { const q = filter.value.trim().toLowerCase(); [...body.children].forEach((b) => { b.hidden = !!q && !(b.title || "").toLowerCase().includes(q); }); fade(); } });
  const pinned = h("div", { class: "w-keys w-pinned", hidden: true });
  const card = h("div", { class: "card hw hw-plugin" }, h("div", { class: "w-title" }, h("span", { class: "ico", "aria-hidden": "true" }, icon || ""), title), screen, bar, stats, filter, body, pinned, note);
  let sig = null, kind = "", next = 0, asked = 0, shown = 0;
  const lineOpt = { call: (b) => api("POST", "/api/pwidget", { id: full, ...b }), fail: (e) => toast(e.message, true),
    may: () => !launcherEdit, after: () => { setTimeout(tick, 350); setTimeout(tick, 1100); } };
  const run = async (b) => {
    try { await api("POST", "/api/pwidget", b); setTimeout(tick, 300); } catch (e) { toast(e.message, true); }
  };
  const tick = async () => {
    const mine = ++asked;
    try {
      const d = await api("GET", "/api/pwidget?id=" + encodeURIComponent(full));
      if (mine < shown) return; // réponse dépassée par une plus récente
      shown = mine;
      clearTimeout(next); // connexion relue très souvent : suivre son rythme
      if (d.every && d.every < 2.5) next = setTimeout(() => { if (card.isConnected && !document.hidden) tick(); }, d.every * 1000);
      title.textContent = d.name;
      note.textContent = d.off ? t("Connexion désactivée : page Connexions.") : d.trouble && (d.values || []).some((v) => v.slider) ? d.trouble : "";
      const s = d.kind + "|" + (d.buttons || []).join("|");
      if (s !== sig) {
        sig = s; kind = d.kind;
        screen.hidden = d.kind === "buttons" || d.kind === "stats";
        stats.hidden = d.kind !== "stats";
        card.classList.toggle("hw-stats", d.kind === "stats");
        if (d.kind === "buttons") {
          const list = d.buttons || [];
          const many = list.length > 6;
          body.className = "w-keys" + (many ? " w-pads" : "");
          filter.hidden = list.length <= 16;
          const mk = (l, i) => { const k = wKey(l, () => run({ id: full, button: i })); k.dataset.i = i; return k; };
          const pin = (i) => many && (d.pin || [])[i];
          body.replaceChildren(...list.map((l, i) => (pin(i) ? null : mk(l, i))).filter(Boolean));
          requestAnimationFrame(fade);
          pinned.replaceChildren(...list.map((l, i) => (pin(i) ? mk(l, i) : null)).filter(Boolean));
          pinned.hidden = !pinned.children.length;
          if (filter.value) filter.oninput();
        }
        else if (d.kind === "toggle") body.replaceChildren(wKey(t("Basculer"), () => run({ id: full, toggle: true }), "ptoggle"));
        else body.replaceChildren();
      }
      if (kind === "buttons") [...body.children, ...pinned.children].forEach((b) => { const i = +b.dataset.i; b.classList.toggle("on", !!(d.active || [])[i]); b.classList.toggle("alert", !!(d.alert || [])[i]); });
      if (kind === "toggle") { val.textContent = d.on ? t("Allumé") : t("Éteint"); card.classList.toggle("on", !!d.on); body.firstChild && body.firstChild.classList.toggle("on", !!d.on); }
      else if (kind === "value") { val.textContent = (d.value || "—") + (d.unit ? " " + d.unit : ""); val.classList.toggle("hot", !!d.hot); setStatBar(bar, d.pct, d.hot); }
      else if (kind === "stats") drawStats(stats, d.values || [], lineOpt);
    } catch (_) {}
  };
  return { card, tick };
}
