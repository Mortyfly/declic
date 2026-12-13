"use strict";
/* Declic 0.10 — abréviations, menu sur le texte sélectionné. */

// ------------------------------------------------------------ abréviations

const ABBREV_IDEAS = [
  { key: ";adr", text: "12 rue de l'Exemple, 56100 Lorient", label: "Adresse postale" },
  { key: ";mail", text: "prenom.nom@exemple.fr", label: "E-mail" },
  { key: ";tel", text: "06 12 34 56 78", label: "Téléphone" },
  { key: ";date", text: "{{date}}", label: "Date du jour" },
  { key: ";sig", text: "Bonne journée,\nPrénom Nom", label: "Signature" },
  { key: ";merci", text: "Merci beaucoup pour ce retour. Je regarde ça et je reviens rapidement vers vous.", label: "Réponse type" },
];

let abbrevTimer;
function saveAbbrevs(list, quiet) {
  S.data.config.abbrevs = list;
  clearTimeout(abbrevTimer);
  setSaveState("Modifications…");
  abbrevTimer = setTimeout(async () => {
    if (await saveConfig({ abbrevs: list })) { setSaveState("Enregistré"); if (!quiet) renderAbbrevs(); }
  }, 500);
}

function renderAbbrevs() {
  const view = $("#view-abbrevs");
  const cfg = S.data.config;
  const list = (cfg.abbrevs || []).map((a) => ({ ...a }));
  const keys = new Set(list.map((a) => a.key));
  const rows = h("div", { class: "abbrevs" });

  const draw = () => {
    rows.replaceChildren(...(list.length ? list.map((a, i) => {
      const key = h("input", { type: "text", value: a.key, class: "abbrev-key", "aria-label": "Abréviation", spellcheck: "false", maxlength: "30",
        oninput: (e) => { a.key = e.target.value.trim(); saveAbbrevs(list, true); } });
      const text = h("textarea", { class: "prose abbrev-text", "aria-label": "Texte qui la remplace", rows: String(Math.min(6, Math.max(1, a.text.split("\n").length))),
        oninput: (e) => { a.text = e.target.value; saveAbbrevs(list, true); } }, a.text);
      text.value = a.text;
      return h("div", { class: "abbrev" + (a.disabled ? " off" : "") },
        key, h("span", { class: "abbrev-arrow", "aria-hidden": "true" }, "→"), text,
        h("label", { class: "switch", title: a.disabled ? "Désactivée" : "Active" }, h("input", { type: "checkbox", checked: !a.disabled, "aria-label": "Active",
          onchange: (e) => { a.disabled = !e.target.checked; saveAbbrevs(list); } })),
        h("button", { class: "icon-btn danger", title: "Supprimer", "aria-label": "Supprimer l'abréviation", onclick: () => { list.splice(i, 1); saveAbbrevs(list); } }, ""));
    }) : [h("p", { class: "help" }, "Aucune abréviation pour l'instant. En créer une, ou partir d'une idée ci-dessous.")]));
  };
  draw();

  const add = (a) => {
    let k = a.key, n = 2;
    while (list.some((x) => x.key === k)) k = a.key + n++;
    list.push({ key: k, text: a.text });
    saveAbbrevs(list);
    setTimeout(() => { const ins = $$(".abbrev-text"); ins[ins.length - 1]?.focus(); }, 650);
  };

  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" },
    h("div", {},
      h("h1", {}, "Abréviations"),
      h("p", { class: "lead" }, "Une abréviation tapée n'importe où (mail, Word, navigateur…) est aussitôt remplacée par le texte complet. Par exemple « ;adr » devient l'adresse postale.")),
    h("div", { class: "card panel" },
      h("div", { class: "panel-row", style: { justifyContent: "space-between", alignItems: "center" } },
        h("h2", {}, "Mes abréviations"),
        toggle("Activées", !cfg.abbrevOff, async (v) => { await saveConfig({ abbrevOff: !v }); toast(v ? "Abréviations activées." : "Abréviations coupées."); })),
      rows,
      h("div", { class: "toolbar" }, h("button", { class: "btn primary", onclick: () => add({ key: ";", text: "" }) }, h("span", { class: "ico", "aria-hidden": "true" }, ""), "Ajouter une abréviation")),
      h("p", { class: "help" }, "Mieux vaut les commencer par un signe peu courant, comme « ; », pour qu'elles ne se déclenchent pas en écrivant normalement. Variables possibles dans le texte : {{date}}, {{heure}}, {{presse-papier}}.")),
    h("div", { class: "card panel" },
      h("h2", {}, "Idées"),
      h("div", { class: "chips" }, ABBREV_IDEAS.filter((a) => !keys.has(a.key)).map((a) =>
        h("button", { onclick: () => add(a), title: a.text }, `${a.label} (${a.key})`)))),
    h("div", { class: "card panel" },
      h("h2", {}, "Essayer"),
      h("textarea", { class: "prose", placeholder: "Taper une abréviation ici pour l'essayer, par exemple ;date", rows: "3" }),
      h("p", { class: "help" }, "Confidentialité : pour reconnaître une abréviation, Declic ne garde en mémoire que les derniers caractères tapés. Rien n'est enregistré ni envoyé. Tout se coupe ici à tout moment.")))));
}

function $$(sel) { return [...document.querySelectorAll(sel)]; }
