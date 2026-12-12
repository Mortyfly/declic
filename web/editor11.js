"use strict";
// Mise en page : barre de gauche et liste des raccourcis redimensionnables
// (glisser la bordure, double-clic pour revenir à la taille d'origine).

(function () {
  const load = (k, d) => { try { const v = parseInt(localStorage.getItem(k), 10); return Number.isFinite(v) ? v : d; } catch (_) { return d; } };
  const store = (k, v) => { try { localStorage.setItem(k, String(v)); } catch (_) {} };

  function splitter(el, opts) {
    const bar = h("div", { class: "splitter", role: "separator", tabindex: "0", "aria-orientation": "vertical", "aria-label": opts.label, title: t("Glisser pour redimensionner (double-clic : taille d'origine)") });
    let w = load(opts.key, opts.def);
    const apply = (v, keep) => {
      w = Math.round(Math.max(opts.min, Math.min(opts.max, v)));
      if (opts.snap) w = opts.snap(w);
      opts.apply(w);
      bar.setAttribute("aria-valuenow", String(w));
      if (keep) store(opts.key, w);
    };
    apply(w, false);
    bar.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      const x0 = e.clientX, w0 = el.getBoundingClientRect().width;
      bar.setPointerCapture(e.pointerId);
      bar.classList.add("drag");
      document.body.classList.add("resizing");
      const move = (ev) => apply(w0 + ev.clientX - x0, false);
      const up = () => {
        bar.removeEventListener("pointermove", move);
        bar.removeEventListener("pointerup", up);
        bar.removeEventListener("pointercancel", up);
        bar.classList.remove("drag");
        document.body.classList.remove("resizing");
        store(opts.key, w);
      };
      bar.addEventListener("pointermove", move);
      bar.addEventListener("pointerup", up);
      bar.addEventListener("pointercancel", up);
    });
    bar.addEventListener("dblclick", () => apply(opts.def, true));
    bar.addEventListener("keydown", (e) => {
      if (e.key === "ArrowLeft" || e.key === "ArrowRight") { e.preventDefault(); apply(w + (e.key === "ArrowRight" ? 16 : -16), true); }
      if (e.key === "Home") { e.preventDefault(); apply(opts.def, true); }
    });
    el.after(bar);
  }

  const nav = document.querySelector(".nav");
  if (nav) splitter(nav, {
    key: "declic.navW", def: 248, min: 56, max: 360, label: t("Largeur de la barre de gauche"),
    // En dessous de 150 px : icônes seules.
    snap: (w) => (w < 150 ? 56 : w),
    apply: (w) => { nav.style.setProperty("--nav-w", w + "px"); nav.classList.toggle("compact", w < 150); },
  });
  const lib = document.querySelector(".library");
  if (lib) splitter(lib, {
    key: "declic.libW", def: 300, min: 200, max: 720, label: t("Largeur de la liste des raccourcis"),
    apply: (w) => lib.style.setProperty("--lib-w", w + "px"),
  });
})();
