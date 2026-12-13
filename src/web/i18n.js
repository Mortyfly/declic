/* Declic — traduction de l'interface à l'affichage.
   Le code écrit ses textes en français ; si la langue choisie est une autre,
   chaque texte affiché (et les infobulles, champs, boîtes de dialogue) est
   remplacé par sa traduction du dictionnaire. « {} » dans une clé représente
   une partie variable (nom, nombre…). Les zones translate="no" et les champs
   de saisie (contenu de l'utilisateur) ne sont jamais touchés. */
(function () {
  "use strict";
  var lang = window.DECLIC_LANG || "fr";
  var dict = window.DECLIC_DICT || {};
  var locale = { fr: "fr-FR", en: "en-GB" }[lang] || lang;
  document.documentElement.lang = lang;

  var exact = new Map(), patterns = [];
  Object.keys(dict).forEach(function (k) {
    if (k.indexOf("{}") < 0) { exact.set(k, dict[k]); return; }
    var re = "^" + k.split("{}").map(function (p) { return p.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); }).join("([\\s\\S]*?)") + "$";
    patterns.push({ re: new RegExp(re), out: dict[k], len: k.length });
  });
  patterns.sort(function (a, b) { return b.len - a.len; });

  // Noms des variables intégrées affichés dans la langue ({{résultat}} → {{result}}).
  var VARS = { "résultat": "result", "entrée": "input", "presse-papier": "clipboard", "heure": "time", "élément": "item", "indice": "index", "état": "state", "jour": "day", "appli-active": "active-app", "titre-fenêtre": "window-title", "batterie": "battery", "musique": "music", "utilisateur": "user", "erreur": "error" };
  function vars(s) {
    return s.indexOf("{{") < 0 ? s : s.replace(/\{\{([^{}]+)\}\}/g, function (m, n) { return VARS[n] ? "{{" + VARS[n] + "}}" : m; });
  }
  function lookup(core) {
    var v = exact.get(core);
    if (v !== undefined) return v;
    for (var i = 0; i < patterns.length; i++) {
      var g = patterns[i].re.exec(core);
      if (g) {
        var out = patterns[i].out;
        for (var j = 1; j < g.length; j++) {
          // Partie variable elle-même traduisible (« il y a 3 min » dans « {} · toucher pour copier »).
          var sub = g[j].length < core.length ? lookup(g[j]) : exact.get(g[j]);
          if (sub === null || sub === undefined) sub = g[j];
          out = out.replace("{}", function () { return sub; });
        }
        return out;
      }
    }
    return null;
  }
  function tr(s) {
    if (lang === "fr" || !s) return null;
    var m = /^(\s*)([\s\S]*?)(\s*)$/.exec(s);
    var core = m[2];
    if (!core || !/[A-Za-zÀ-ÿ]/.test(core)) return null;
    var out = lookup(core);
    if (out === null) out = core;
    out = vars(out);
    return out === core ? null : m[1] + out + m[3];
  }
  function t(s) { var r = tr(String(s)); return r === null ? s : r; }

  window.I18N = { lang: lang, locale: locale, t: t };
  window.t = t;

  // Dates et heures au format de la langue (le code demande « fr-FR »).
  ["toLocaleDateString", "toLocaleTimeString", "toLocaleString"].forEach(function (fn) {
    var orig = Date.prototype[fn];
    Date.prototype[fn] = function (loc, opt) { return orig.call(this, loc === "fr-FR" ? locale : loc, opt); };
  });
  if (lang === "fr") return;

  // Boîtes de dialogue natives.
  ["alert", "confirm", "prompt"].forEach(function (fn) {
    var orig = window[fn];
    window[fn] = function (msg, def) { return orig.call(window, t(msg), def); };
  });

  var ATTRS = ["placeholder", "title", "aria-label", "alt"];
  var SKIP = { SCRIPT: 1, STYLE: 1, TEXTAREA: 1, CODE: 1, PRE: 1, svg: 1, SVG: 1 };
  var done = new WeakMap(); // nœud texte → dernier texte traduit écrit

  function skipped(el) {
    for (var e = el; e && e.nodeType === 1; e = e.parentNode) {
      if (SKIP[e.nodeName] || e.getAttribute("translate") === "no") return true;
    }
    return false;
  }
  function doText(n) {
    if (done.get(n) === n.nodeValue) return;
    if (n.parentNode && skipped(n.parentNode)) return;
    var r = tr(n.nodeValue);
    if (r !== null && r !== n.nodeValue) { n.nodeValue = r; done.set(n, r); }
  }
  function doAttrs(el) {
    for (var i = 0; i < ATTRS.length; i++) {
      var a = ATTRS[i], v = el.getAttribute(a);
      if (!v) continue;
      var key = "i18n:" + a;
      if (el[key] === v) continue;
      var r = tr(v);
      if (r !== null && r !== v) { el[key] = r; el.setAttribute(a, r); }
    }
    if (el.nodeName === "INPUT" && (el.type === "button" || el.type === "submit") && el.value) {
      var r2 = tr(el.value); if (r2 !== null) el.value = r2;
    }
  }
  // Un champ de saisie garde son contenu, mais son texte d'aide se traduit.
  function attrsOK(el) { return el.nodeName === "TEXTAREA" ? !(el.parentNode && skipped(el.parentNode)) : !skipped(el); }
  function walk(root) {
    if (root.nodeType === 3) { doText(root); return; }
    if (root.nodeType !== 1 && root.nodeType !== 9 && root.nodeType !== 11) return;
    if (root.nodeType === 1) { if (attrsOK(root)) doAttrs(root); if (skipped(root)) return; }
    var w = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, {
      acceptNode: function (n) {
        if (n.nodeType === 1 && n.nodeName === "TEXTAREA" && n.getAttribute("translate") !== "no") doAttrs(n);
        if (n.nodeType === 1 && (SKIP[n.nodeName] || n.getAttribute("translate") === "no")) return NodeFilter.FILTER_REJECT;
        return NodeFilter.FILTER_ACCEPT;
      }
    });
    var n;
    while ((n = w.nextNode())) { if (n.nodeType === 3) doText(n); else doAttrs(n); }
  }

  var obs = new MutationObserver(function (recs) {
    for (var i = 0; i < recs.length; i++) {
      var r = recs[i];
      if (r.type === "characterData") doText(r.target);
      else if (r.type === "attributes") { if (attrsOK(r.target)) doAttrs(r.target); }
      else for (var j = 0; j < r.addedNodes.length; j++) walk(r.addedNodes[j]);
    }
    if (document.title && tr(document.title)) document.title = tr(document.title);
  });
  obs.observe(document.documentElement, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ATTRS });
  document.addEventListener("DOMContentLoaded", function () { walk(document.body); var tt = tr(document.title); if (tt) document.title = tt; });
})();
