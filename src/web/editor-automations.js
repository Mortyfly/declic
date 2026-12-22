"use strict";
// ------------------------------------------------------------ page Automatisations
// Tout ce qui se lance tout seul, au même endroit : chaque automatisation avec
// son interrupteur, son dernier lancement, et de quoi comprendre pourquoi elle
// ne part pas (pour un appareil : ce que Windows voit en ce moment).

S.autos = S.autos || { data: null, timer: 0 };

const AUTO_DAYS = ["lun.", "mar.", "mer.", "jeu.", "ven.", "sam.", "dim."];

// Le réglage qui distingue l'automatisation (heure, appli, appareil…).
function autoDetail(tr) {
  const pretty = (v) => String(v).replace(/\{\{([^}]+)\}\}/g, (_, k) => k.charAt(0).toUpperCase() + k.slice(1));
  if (tr.type === "time") {
    const days = tr.days && tr.days.length && tr.days.length < 7 ? tr.days.map((d) => t(AUTO_DAYS[d - 1] || "")).join(" ") : "";
    return [tr.time || "", days].filter(Boolean).join(" · ");
  }
  if (tr.type === "interval") return (tr.level || 0) + " min";
  if (tr.type === "idle") return (tr.level || 0) + " min";
  if (tr.type === "battery_low" || tr.type === "battery_full") return (tr.level || 0) + " %";
  if (tr.type === "gamepad") return padLabel(tr.match);
  if (tr.type === "sun") return [t(tr.op === "rise" ? "lever du soleil" : "coucher du soleil"), tr.match, tr.level ? (tr.level > 0 ? "+" : "−") + Math.abs(tr.level) + " min" : ""].filter(Boolean).join(" · ");
  if (tr.type === "corner") return t({ top_right: "en haut à droite", bottom_left: "en bas à gauche", bottom_right: "en bas à droite" }[tr.op] || "en haut à gauche");
  if (tr.type === "notification" || tr.type === "web_page") return [tr.match, tr.text].filter(Boolean).join(" · ");
  if (tr.type === "webhook") return "";
  if (tr.folder) return pretty(tr.folder) + (tr.match ? " · " + tr.match : "");
  return tr.process || tr.match || "";
}

function autoLast(last) {
  if (!last) return h("span", { class: "auto-last" }, "Pas encore lancée depuis le démarrage de Declic");
  const when = h("span", {}, ago(last.startedAt));
  if (last.ok) return h("span", { class: "auto-last ok" }, h("span", { class: "ico", "aria-hidden": "true" }, ""), h("span", {}, "Lancée"), " ", when);
  return h("span", { class: "auto-last err", title: last.error || "" }, h("span", { class: "ico", "aria-hidden": "true" }, ""), h("span", {}, "Échec"), " ", when,
    last.error ? h("span", { class: "auto-err", translate: "no" }, " — " + last.error) : null);
}

// Heure prévue passée sans le PC.
function autoMissed(it) {
  const when = new Date(it.missed).toLocaleString(undefined, { weekday: "long", hour: "2-digit", minute: "2-digit" });
  return h("span", { class: "auto-last err" }, h("span", { class: "ico", "aria-hidden": "true" }, "\uE7BA"),
    h("span", {}, "Manquée, PC éteint ou en veille :"), " ", h("span", { translate: "no" }, when), " ",
    h("button", { class: "btn small", onclick: async () => { await runShortcut(it.shortcutId); loadAutomations(); } }, "Lancer maintenant"));
}

// Appareil : ce que Windows voit, pour vérifier le nom choisi sans deviner.
function autoSeen(it) {
  if (!it.seen) return null;
  if (it.trigger.disabled) return null;
  if (!it.seen.length) return h("p", { class: "auto-seen none" },
    h("span", { class: "ico", "aria-hidden": "true" }, ""),
    h("span", {}, "Aucun appareil de ce nom n'est vu par Windows en ce moment. L'automatisation partira à sa prochaine connexion."));
  return h("p", { class: "auto-seen" },
    h("span", { class: "ico", "aria-hidden": "true" }, ""),
    h("span", {}, "Vu en ce moment :"), " ",
    h("span", { translate: "no" }, it.seen.slice(0, 4).join(", ") + (it.seen.length > 4 ? "…" : "")));
}

async function autoToggle(it, on) {
  const sc = S.data.shortcuts.find((s) => s.id === it.shortcutId);
  if (!sc || !sc.triggers || !sc.triggers[it.index]) return;
  sc.triggers[it.index].disabled = !on;
  try {
    await api("PUT", "/api/shortcuts/" + sc.id, sc);
    toast(on ? t("Automatisation activée.") : t("Automatisation en pause."));
  } catch (e) { sc.triggers[it.index].disabled = on; toast(e.message, true); }
  loadAutomations();
}

function autoRow(it) {
  const off = !!it.trigger.disabled;
  const detail = autoDetail(it.trigger);
  const open = () => { S.selected = it.shortcutId; switchTab("shortcuts"); render(); };
  return h("div", { class: "auto-row" + (off ? " off" : "") },
    h("button", { class: "auto-tile", style: { background: it.color || "var(--accent)" }, title: "Ouvrir le raccourci", "aria-label": "Ouvrir le raccourci", onclick: open },
      glyphEl({ glyph: it.glyph, name: it.name })),
    h("div", { class: "auto-main" },
      h("div", { class: "auto-name" }, h("strong", { translate: "no" }, it.name)),
      h("div", { class: "auto-when" }, triggerLabel(it.trigger), detail ? h("span", { class: "auto-detail", translate: "no" }, detail) : null),
      off ? h("span", { class: "auto-last" }, "En pause") : it.missed ? autoMissed(it) : autoLast(it.last),
      autoSeen(it)),
    h("div", { class: "auto-acts" },
      h("button", { class: "btn small ghost", title: "Lancer le raccourci maintenant, pour vérifier ce qu'il fait", onclick: async () => { await runShortcut(it.shortcutId); loadAutomations(); } }, "Tester"),
      h("button", { class: "btn small ghost", onclick: open }, "Ouvrir"),
      h("label", { class: "switch", title: off ? "En pause" : "Active" },
        h("input", { type: "checkbox", checked: !off, "aria-label": "Active", onchange: (e) => autoToggle(it, e.target.checked) }))));
}

function remainText(at) {
  const s = Math.max(0, Math.round((at - Date.now()) / 1000));
  if (s < 60) return s + " s";
  if (s < 3600) return Math.round(s / 60) + " min";
  if (s < 86400) return Math.floor(s / 3600) + " h " + String(Math.round((s % 3600) / 60)).padStart(2, "0");
  return new Date(at).toLocaleDateString(undefined, { day: "numeric", month: "short" }) + " " + new Date(at).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
}

function remindersCard(list) {
  if (!list.length) return null;
  return h("div", { class: "card panel" },
    h("h2", {}, "Minuteurs et rappels en attente"),
    h("div", { class: "auto-list" }, list.map((r) => h("div", { class: "auto-row" },
      h("span", { class: "auto-tile plain", "aria-hidden": "true" }, h("span", { class: "ico" }, "")),
      h("div", { class: "auto-main" },
        h("div", { class: "auto-name" }, h("strong", { translate: "no" }, r.title || t("Rappel"))),
        h("div", { class: "auto-when" }, h("span", {}, "Dans"), " ", h("span", { translate: "no" }, remainText(r.at)),
          r.from ? h("span", { class: "auto-detail", translate: "no" }, r.from) : null)),
      h("div", { class: "auto-acts" },
        h("button", { class: "btn small", onclick: async () => {
          try { await api("DELETE", "/api/reminders/" + encodeURIComponent(r.id)); toast(t("Rappel annulé.")); } catch (e) { toast(e.message, true); }
          loadAutomations();
        } }, "Annuler"))))));
}

function autoRunsCard(runs) {
  return h("div", { class: "card panel" },
    h("h2", {}, "Derniers lancements automatiques"),
    runs.length ? h("table", { class: "runs" }, runs.map((r) => h("tr", {},
      h("td", { style: { whiteSpace: "nowrap", color: "var(--muted)" } }, ago(r.startedAt)),
      h("td", { style: { fontWeight: 600 }, translate: "no" }, r.name),
      h("td", { class: r.ok ? "" : "err" }, r.ok ? (runOutcome(r) || `OK (${r.durationMs} ms)`) : h("span", { translate: "no" }, r.error || t("Échec"))))))
      : h("p", { class: "help" }, "Aucun lancement automatique depuis le démarrage de Declic."));
}

// Une automatisation toute prête à régler : un raccourci neuf, déjà muni d'un
// déclencheur en pause (rien ne part tant qu'il n'est pas réglé).
async function createAutomation() {
  await flushSave();
  try {
    const color = COLORS[Math.floor(Math.random() * 10)];
    const sc = await api("POST", "/api/shortcuts", { name: t("Nouvelle automatisation"), glyph: "bolt", color, actions: [], triggers: [{ type: "time", time: "08:00", disabled: true }] });
    S.data.shortcuts.push(sc);
    S.selected = sc.id;
    switchTab("shortcuts");
    render();
    const ti = $(".title-input");
    ti?.focus();
    ti?.select();
    setTimeout(() => $(".card.triggers")?.scrollIntoView({ block: "center" }), 80);
  } catch (e) { toast(e.message, true); }
}

const AUTO_IDEAS = [
  ["", "Brancher le casque", "lance la musique et règle le volume"],
  ["", "À une heure précise", "ouvre les applis du matin"],
  ["", "Ouvrir un jeu", "coupe les notifications, passe en 144 Hz"],
  ["", "Débrancher le chargeur", "baisse la luminosité"],
  ["", "Un fichier arrive", "le range ou le convertit"],
  ["", "Sortie de veille", "relance ce qui doit l'être"],
];

function drawAutomations() {
  const view = $("#view-automations");
  if (!view) return;
  const d = S.autos.data;
  const scroll = view.querySelector(".page")?.scrollTop || 0;
  const items = d ? d.items : [];
  const active = items.filter((i) => !i.trigger.disabled).length;
  const head = h("div", { class: "auto-head" },
    h("div", {},
      h("h1", {}, "Automatisations"),
      h("p", { class: "lead" }, "Des raccourcis qui se lancent tout seuls : à une heure, en branchant un casque, à l'ouverture d'une appli, quand un fichier arrive…")),
    h("div", { class: "toolbar" },
      h("button", { class: "btn primary", onclick: createAutomation }, h("span", { class: "ico", "aria-hidden": "true" }, ""), "Nouvelle automatisation"),
      moduleOn("gallery") ? h("button", { class: "btn", onclick: () => switchTab("gallery") }, "Idées dans la galerie") : null));

  let body;
  if (!d) body = h("div", { class: "card panel" }, h("p", { class: "help" }, "Chargement…"));
  else if (!items.length) body = h("div", { class: "card panel auto-empty" },
    h("h2", {}, "Rien ne se lance tout seul pour l'instant"),
    h("p", { class: "help" }, "Une automatisation, c'est un raccourci avec un déclencheur. Quelques idées :"),
    h("div", { class: "auto-ideas" }, AUTO_IDEAS.map(([ico, a, b]) => h("div", { class: "auto-idea" },
      h("span", { class: "ico", "aria-hidden": "true" }, ico), h("span", {}, h("strong", {}, a), h("span", {}, b))))));
  else body = h("div", { class: "card panel" },
    h("h2", {}, h("span", {}, "Mes automatisations"), " ", h("span", { class: "auto-count", translate: "no" }, active + " / " + items.length)),
    h("div", { class: "auto-list" }, items.map(autoRow)));

  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" },
    head, body, d ? remindersCard(d.reminders || []) : null, d ? autoRunsCard(d.runs || []) : null)));
  const page = view.querySelector(".page");
  if (page) page.scrollTop = scroll;
}

async function loadAutomations() {
  clearTimeout(S.autos.timer);
  if (S.tab !== "automations") return;
  try { S.autos.data = await api("GET", "/api/automations"); } catch (_) { /* on garde l'affichage précédent */ }
  if (S.tab !== "automations") return;
  // Pas de redessin sous les doigts : un bouton ou un interrupteur a le focus.
  const view = $("#view-automations");
  if (!view.contains(document.activeElement) || !view.firstChild || document.activeElement === document.body) drawAutomations();
  else if (!view.matches(":hover")) drawAutomations();
  S.autos.timer = setTimeout(loadAutomations, 5000);
}

function showAutomationsTab() {
  drawAutomations();
  loadAutomations();
}
