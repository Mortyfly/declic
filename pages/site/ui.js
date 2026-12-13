// Declic — vie des écrans recréés (ui.css) : télécommande qui répond, éditeur
// qui s'exécute, recherche qui se tape, fichiers qui volent, etc.
(() => {
  "use strict";
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const sleep = (ms) => new Promise((r) => setTimeout(r, reduce ? Math.min(ms, 30) : ms));
  const S = window.SITE || {}, U = S.ui || {};
  const g = (n) => '<svg class="g" aria-hidden="true"><use href="#g-' + n + '"/></svg>';
  const emit = (name, detail) => dispatchEvent(new CustomEvent("declic:" + name, { detail }));

  // Visible ou pas : les boucles ne tournent que quand on les voit.
  const vis = new WeakMap();
  const vio = new IntersectionObserver((es) => es.forEach((en) => vis.set(en.target, en.isIntersecting)), { rootMargin: "60px" });
  const seen = (el) => !!vis.get(el) && !document.hidden;
  async function loop(el, fn) {
    if (!el) return;
    vio.observe(el);
    for (;;) {
      while (!seen(el)) await sleep(400);
      try { await fn(); } catch (_) { await sleep(1000); }
    }
  }

  // ------------------------------------------------- horloge, perfs, musique
  function tick() {
    const d = new Date();
    const hm = String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0");
    $$("[data-clock]").forEach((c) => { c.textContent = hm; });
    const ds = d.toLocaleDateString(document.documentElement.lang, { weekday: "long", day: "numeric", month: "long" });
    $$("[data-date]").forEach((c) => { c.textContent = ds; });
  }
  tick(); setInterval(tick, 5000);
  setInterval(() => $$("[data-perf]").forEach((b) => {
    const v = Math.max(4, Math.min(97, Number(b.textContent) + Math.round((Math.random() - 0.45) * 14)));
    b.textContent = v;
    b.nextElementSibling.style.setProperty("--v", v + "%");
  }), 1600);
  let prog = 32, playing = true;
  setInterval(() => {
    if (!playing) return;
    prog = prog >= 100 ? 0 : prog + 0.6;
    $$("[data-prog]").forEach((p) => p.style.setProperty("--p", prog + "%"));
  }, 500);

  // ------------------------------------------- télécommande : chaque touche agit
  const osdTimers = new WeakMap();
  function osd(root, icon, text) {
    const o = root && $("[data-osd]", root);
    if (!o) return;
    $(".ic", o).innerHTML = g(icon);
    $(".tx", o).textContent = text;
    o.classList.add("show");
    clearTimeout(osdTimers.get(o));
    osdTimers.set(o, setTimeout(() => o.classList.remove("show"), 1800));
  }
  let vol = 64;
  function act(tileEl, fromUser) {
    const a = tileEl.dataset.act, O = U.osd || {};
    const hero = tileEl.closest(".hero"), target = hero ? $(".hero-pc", hero) : tileEl.closest(".ui-win");
    tileEl.classList.add("tap"); setTimeout(() => tileEl.classList.remove("tap"), 160);
    const r = tileEl.getBoundingClientRect(), rip = document.createElement("span");
    rip.className = "rip"; rip.style.left = r.width * 0.5 + "px"; rip.style.top = r.height * 0.5 + "px";
    tileEl.append(rip); setTimeout(() => rip.remove(), 650);
    // Toutes les touches de même action (téléphone et PC) changent ensemble.
    const twins = $$('[data-act="' + a + '"]', hero || document);
    if (a === "mic") {
      const off = !tileEl.classList.contains("off");
      twins.forEach((t) => { t.classList.toggle("off", off); $(".ic", t).innerHTML = g(off ? "micoff" : "mic"); });
      osd(target, off ? "micoff" : "mic", off ? O.mic0 : O.mic1);
    } else if (a === "vol") { vol = vol >= 96 ? 20 : vol + 8; osd(target, "volume", (O.vol || "").replace("{v}", vol)); }
    else if (a === "cap") osd(target, "camera", O.cap);
    else if (a === "lock") osd(target, "lock", O.lock);
    else if (a === "moon") {
      const on = !tileEl.classList.contains("lit");
      twins.forEach((t) => t.classList.toggle("lit", on));
      osd(target, "moon", on ? O.moon : O.moon0);
    } else if (a === "music") osd(target, "music", O.music);
    else osd(target, "bolt", $("b", tileEl).textContent);
    emit("tap", { user: fromUser, act: a });
  }
  let lastTouch = 0;
  $$(".ui-tile").forEach((t) => {
    t.addEventListener("click", () => { lastTouch = performance.now(); act(t, true); });
    t.addEventListener("keydown", (ev) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); lastTouch = performance.now(); act(t, true); } });
  });
  $$("[data-pp]").forEach((p) => p.addEventListener("click", () => {
    playing = !playing;
    $$("[data-pp]").forEach((q) => { q.innerHTML = g(playing ? "pause" : "play"); });
    osd($(".hero-pc"), playing ? "play" : "pause", playing ? U.osd.play : U.osd.pause);
    emit("tap", { user: true, act: "pp" });
  }));
  // Démo : sans geste de la personne, la télécommande s'utilise toute seule.
  const heroPhone = $(".hero [data-phone]");
  loop(heroPhone, async () => {
    await sleep(3600);
    if (performance.now() - lastTouch < 9000) return;
    const ts = $$(".ui-tile", heroPhone).filter((t) => t.dataset.act !== "lock");
    const t = ts[Math.floor(Math.random() * ts.length)];
    if (t && seen(heroPhone)) act(t, false);
  });

  // ---------------------------------------------------------- page Stream
  $$("[data-scenes]").forEach((sc) => loop(sc, async () => {
    await sleep(2300);
    const s = $$("span", sc), i = s.findIndex((x) => x.classList.contains("on"));
    s.forEach((x, k) => x.classList.toggle("on", k === (i + 1) % s.length));
  }));
  $$("[data-vol]").forEach((v) => loop(v, async () => {
    await sleep(1900);
    const n = 30 + Math.round(Math.random() * 60);
    v.style.setProperty("--v", n + "%");
    const b = v.closest(".ui-vol").querySelector("[data-volv]"); if (b) b.textContent = n;
  }));
  let rec = 42 * 60 + 18;
  setInterval(() => { rec++; $$("[data-rec-time]").forEach((x) => { x.textContent = "00:" + String(Math.floor(rec / 60)).padStart(2, "0") + ":" + String(rec % 60).padStart(2, "0"); }); }, 1000);

  // -------------------------------------------- éditeur : on empile, on exécute
  $$(".ui-editor").forEach((ed) => {
    const steps = $$(".ui-st", ed), run = $("[data-run]", ed);
    loop(ed, async () => {
      steps.forEach((s) => s.classList.remove("in", "run", "done"));
      await sleep(500);
      for (const s of steps) { s.classList.add("in"); await sleep(420); }
      await sleep(900);
      run.classList.remove("press"); void run.offsetWidth; run.classList.add("press");
      emit("run");
      for (const s of steps) { s.classList.add("run"); await sleep(850); s.classList.remove("run"); s.classList.add("done"); }
      emit("done");
      await sleep(3200);
    });
  });

  // ------------------------------------------- recherche : touches, frappe, calcul
  $$(".ui-search").forEach((root) => {
    const keys = $$(".ui-key", root), pal = $("[data-pal]", root), q = $("[data-q]", root), ph = $("[data-ph]", root), rs = $$(".ui-r", root);
    async function type(txt) { ph.style.display = "none"; for (const ch of txt) { q.textContent += ch; await sleep(150); } }
    loop(root, async () => {
      q.textContent = ""; ph.style.display = ""; pal.classList.remove("calc"); rs.forEach((r) => r.classList.remove("in", "sel"));
      await sleep(700);
      for (const k of keys) { k.classList.add("dn"); await sleep(170); }
      await sleep(260); keys.forEach((k) => k.classList.remove("dn"));
      emit("search");
      await sleep(400);
      await type(U.q1 || "capt");
      for (const r of rs) { r.classList.add("in"); await sleep(90); }
      rs[0].classList.add("sel");
      await sleep(1100);
      for (let i = 1; i < 3; i++) { rs[i - 1].classList.remove("sel"); rs[i].classList.add("sel"); await sleep(650); }
      await sleep(900);
      q.textContent = ""; rs.forEach((r) => r.classList.remove("in", "sel"));
      await sleep(300);
      await type(U.q2 || "1250*12");
      pal.classList.add("calc");
      emit("calc");
      await sleep(2800);
    });
  });

  // --------------------------------------------- PC ⇄ téléphone : ça vole
  $$("[data-share]").forEach((root) => {
    const clips = $("[data-clips]", root), drop = $(".ui-drop", root);
    function fly(from, to, html) {
      const R = root.getBoundingClientRect(), a = from.getBoundingClientRect(), b = to.getBoundingClientRect();
      const k = R.width / root.offsetWidth || 1;           // échelle éventuelle (transform)
      const el = document.createElement("div");
      el.className = "ui ui-fly"; el.innerHTML = html;
      root.append(el);
      const x0 = (a.left - R.left) / k, y0 = (a.top - R.top) / k, x1 = (b.left - R.left) / k, y1 = (b.top - R.top) / k;
      const anim = el.animate([
        { transform: `translate(${x0}px,${y0}px) scale(.9)`, opacity: 0 },
        { transform: `translate(${x0}px,${y0 - 10}px) scale(1)`, opacity: 1, offset: 0.12 },
        { transform: `translate(${(x0 + x1) / 2}px,${Math.min(y0, y1) - 70}px) scale(1.05) rotate(-4deg)`, opacity: 1, offset: 0.55 },
        { transform: `translate(${x1}px,${y1}px) scale(.85)`, opacity: 0.2 },
      ], { duration: reduce ? 10 : 1300, easing: "cubic-bezier(.45,.05,.3,1)" });
      return anim.finished.then(() => el.remove());
    }
    const F = U.fly || [];
    loop(root, async () => {
      await sleep(1200);
      const file = $(".ui-file", root);
      if (!file || !clips) return;
      $$(".ui-clip.new", clips).forEach((x) => x.remove());   // une seule copie de la démo
      const add = (txt) => {
        const c = document.createElement("div");
        c.className = "ui-clip new"; c.innerHTML = txt + "<small>" + U.now + "</small>";
        clips.prepend(c);
        return c;
      };
      await fly(file, clips, g(F[0][0]) + F[0][1]);
      add(F[0][1]);
      emit("sent");
      await sleep(1800);
      const w = add(F[1][1]);                                   // copié sur le téléphone…
      await sleep(900);
      await fly(w, drop, g(F[1][0]) + F[1][1]);                 // …collable sur le PC
      drop.animate([{ background: "rgba(255,106,19,.25)" }, { background: "transparent" }], { duration: 900 });
      await sleep(2000);
    });
  });

  // ------------------------------------------------------------- connexions
  $$("[data-con]").forEach((root) => {
    const cs = $$(".ui-cc", root), st = U.conSt || ["", ""];
    loop(root, async () => {
      cs.forEach((c) => { c.classList.remove("on"); $(".st", c).textContent = st[0]; });
      await sleep(600);
      for (const c of cs) { c.classList.add("on"); $(".st", c).textContent = st[1]; await sleep(380); }
      await sleep(3500);
    });
  });

  // -------------------------------------------------------- automatisations
  $$("[data-auto]").forEach((root) => {
    const w = $("[data-when]", root), t = $("[data-then]", root), A = U.autos || [];
    let i = 0;
    loop(root, async () => {
      await sleep(3200);
      i = (i + 1) % A.length;
      w.classList.add("swap"); t.classList.add("swap");
      await sleep(350);
      w.innerHTML = '<span class="ai">' + g(A[i].w[0]) + "</span><span>" + A[i].w[1] + "</span>";
      t.innerHTML = '<span class="ai">' + g(A[i].t[0]) + "</span><span>" + A[i].t[1] + "</span>";
      w.classList.remove("swap");
      await sleep(500);
      t.classList.remove("swap");
    });
  });

  // ---------------------------------------------------------------- profils
  $$("[data-prof]").forEach((root) => {
    const ps = $$(".ui-pr", root), ms = $$(".ui-mods span", root), P = U.profMods || [];
    let i = 0;
    const show = (k) => { ps.forEach((p, j) => p.classList.toggle("on", j === k)); ms.forEach((m, j) => m.classList.toggle("on", (P[k] || []).includes(j))); };
    ps.forEach((p, k) => p.addEventListener("click", () => { i = k; show(k); }));
    loop(root, async () => { await sleep(2600); i = (i + 1) % ps.length; show(i); });
  });

  // ---------------------------------------------------------------- 3D au pointeur
  $$("[data-tilt]").forEach((zone) => {
    const items = $$(".u3d", zone);
    const base = { rx: Number(zone.dataset.rx || 0), ry: Number(zone.dataset.ry || 0) };
    const set = (rx, ry) => items.forEach((it) => { it.style.setProperty("--rx", rx.toFixed(2) + "deg"); it.style.setProperty("--ry", ry.toFixed(2) + "deg"); });
    set(base.rx, base.ry);
    if (reduce) return;
    zone.addEventListener("pointermove", (ev) => {
      const r = zone.getBoundingClientRect();
      const px = (ev.clientX - r.left) / r.width - 0.5, py = (ev.clientY - r.top) / r.height - 0.5;
      set(base.rx - py * 10, base.ry + px * 14);
    });
    zone.addEventListener("pointerleave", () => set(base.rx, base.ry));
  });

  // ------------------------------------- écrans de l'histoire : cadre ou chapitre
  const stageMocks = $$(".stage .mock"), slots = $$(".chapter .mock-slot");
  let placed = null;
  function place() {
    const small = innerWidth <= 1020;
    if (placed === small) return;
    placed = small;
    stageMocks.forEach((m, i) => {
      m.classList.toggle("flow", small);
      m.dataset.fit = small ? "w" : "box";
      m.style.height = "";
      if (small && slots[i]) slots[i].append(m);
      else $(".stage .frame").append(m);
    });
    fit();
  }
  addEventListener("resize", place);

  // Mise à l'échelle des écrans trop grands pour leur place (téléphone, petits écrans).
  function fit() {
    $$("[data-fit]").forEach((box) => {
      const inner = box.firstElementChild; if (!inner) return;
      inner.style.scale = "1";
      const mode = box.dataset.fit;
      const maxH = mode === "box" ? box.clientHeight : mode === "vh" ? (innerWidth <= 1020 ? 99999 : innerHeight - 150) : (Number(mode) || 99999);
      // Dans un cadre, on peut grossir un peu un petit écran (téléphone) pour la lisibilité.
      const k = Math.min(mode === "box" ? 1.15 : 1, box.clientWidth / inner.offsetWidth, maxH / inner.offsetHeight);
      inner.style.scale = String(k);
      if (mode !== "box") box.style.height = inner.offsetHeight * k + "px";
    });
  }
  place(); fit(); addEventListener("resize", fit); addEventListener("load", fit);
  if (document.fonts) document.fonts.ready.then(fit);
  window.DeclicFit = fit;
})();
