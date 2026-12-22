// Declic — site vitrine : animations au défilement et chorégraphie de Clic.
// Sans dépendance (mascot.js vient de l'appli, tel quel).
(() => {
  "use strict";
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const small = () => innerWidth <= 1020;
  const clamp = (v, a = 0, b = 1) => Math.min(b, Math.max(a, v));
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const T = window.SITE || {};
  const M = window.Mascot;

  // ------------------------------------------------------------ Clic, partout
  const clics = [];
  let lastAct = performance.now(), napping = false, pokes = 0, pokeT = 0;
  function clic(parent, size, o) {
    if (!M || !parent) return null;
    const b = M.create(Object.assign({ size, label: "Clic", playful: false }, o || {}));
    parent.append(b);
    b._base = null;
    clics.push(b);
    new IntersectionObserver(([e]) => { b._vis = e.isIntersecting; }).observe(parent);
    b.addEventListener("click", (ev) => { ev.stopPropagation(); poke(b); });
    return b;
  }
  const setPose = (b, p) => { if (!b) return; b._base = p || null; M.pose(b, p || null); };
  const flip = (b) => gesture(b, "flip");
  // Une réaction différente à chaque clic ; trop de clics d'affilée : la tête tourne.
  function poke(b) {
    const now = performance.now();
    pokes = now - pokeT < 900 ? pokes + 1 : 1; pokeT = now;
    if (pokes >= 5) { pokes = 0; return gesture(b, "dizzy"); }
    const list = ["hop", "wink", "wave", "happy", "flip", "spin", "dance", "stomp", "stretch", "tada", "love", "laugh", "cheer", "salute"];
    const m = list[Math.floor(Math.random() * list.length)];
    return gesture(b, m);
  }
  // Un geste par-dessus une pose : la pose revient ensuite.
  async function gesture(b, m) {
    if (!b || b._busy) return;
    const p = b.dataset.pose;
    if (p) M.pose(b, null);
    await M.play(b, m);
    if (p) M.pose(b, p);
  }
  // Les yeux suivent le pointeur.
  let lookRaf = 0;
  addEventListener("pointermove", (e) => {
    activity();
    if (lookRaf) return;
    lookRaf = requestAnimationFrame(() => { lookRaf = 0; clics.forEach((b) => b._vis && M.look(b, e.clientX, e.clientY)); });
  }, { passive: true });
  // Sans rien faire pendant un moment : bâillement, puis sieste. Un geste réveille.
  function activity() {
    lastAct = performance.now();
    if (!napping) return;
    napping = false;
    clics.forEach((b) => { if (b._napped) { b._napped = false; M.pose(b, b._base); M.mood(b, "idle"); gesture(b, "startle"); } });
  }
  setInterval(() => {
    if (napping || reduce || performance.now() - lastAct < 16000) return;
    napping = true;
    clics.forEach(async (b) => {
      if (!b._vis || b._busy || b._runner) return;
      b._napped = true;
      M.pose(b, null);
      await M.play(b, "yawn");
      if (napping && b._napped) M.pose(b, "nap");
    });
  }, 1000);
  ["scroll", "keydown", "touchstart"].forEach((t) => addEventListener(t, activity, { passive: true }));

  // ---------------------------------------------------------------- héros
  const hero = $(".hero");
  const heroClic = clic($(".cta-clic"), innerWidth < 640 ? 50 : 62);
  if (heroClic && !reduce) {
    heroClic.style.opacity = "0";
    setTimeout(() => M.run(heroClic, async () => {
      await M.act.drop(heroClic, 0, 0, -innerHeight * 0.7);
      await sleep(250);
      await M.act.moves.wave(heroClic);
    }).then((ok) => { if (!ok) heroClic.style.opacity = "1"; }), 1100);
  }
  $$(".hero .btn.main").forEach((a) => a.addEventListener("pointerenter", () => heroClic && gesture(heroClic, "left")));
  hero && hero.addEventListener("pointermove", (e) => {
    const r = hero.getBoundingClientRect();
    hero.style.setProperty("--mx", (e.clientX - r.left) + "px");
    hero.style.setProperty("--my", (e.clientY - r.top) + "px");
  });

  // Boutons aimantés, cartes éclairées sous le pointeur.
  $$(".mag").forEach((el) => {
    el.addEventListener("pointermove", (e) => {
      const r = el.getBoundingClientRect();
      el.style.setProperty("--bx", ((e.clientX - r.left - r.width / 2) * 0.22).toFixed(1) + "px");
      el.style.setProperty("--by", ((e.clientY - r.top - r.height / 2) * 0.3).toFixed(1) + "px");
    });
    el.addEventListener("pointerleave", () => { el.style.setProperty("--bx", "0px"); el.style.setProperty("--by", "0px"); });
  });
  $$(".card").forEach((c) => c.addEventListener("pointermove", (e) => {
    const r = c.getBoundingClientRect();
    c.style.setProperty("--x", (e.clientX - r.left) + "px");
    c.style.setProperty("--y", (e.clientY - r.top) + "px");
    // Légère inclinaison 3D vers le pointeur (une fois la carte apparue).
    if (!reduce && c.classList.contains("in")) {
      const px = (e.clientX - r.left) / r.width - 0.5, py = (e.clientY - r.top) / r.height - 0.5;
      c.style.transform = `perspective(900px) rotateX(${(-py * 6).toFixed(2)}deg) rotateY(${(px * 8).toFixed(2)}deg) translateZ(0)`;
    }
  }));
  $$(".card").forEach((c) => c.addEventListener("pointerleave", () => { c.style.transform = ""; }));

  // ------------------------------------------------------ apparitions, chiffres
  const io = new IntersectionObserver((es) => es.forEach((e) => {
    if (!e.isIntersecting) return;
    e.target.classList.add("in");
    io.unobserve(e.target);
    if (e.target.dataset.count !== undefined) count(e.target);
  }), { rootMargin: "0px 0px -12% 0px" });
  $$("[data-reveal], [data-count], .demo-io").forEach((el) => io.observe(el));
  function count(el) {
    const to = Number(el.dataset.count), from = Number(el.dataset.from || 0);
    if (reduce) { el.textContent = to; return; }
    const t0 = performance.now(), d = 1500;
    const f = (now) => { const t = clamp((now - t0) / d), e = 1 - Math.pow(1 - t, 3); el.textContent = Math.round(from + (to - from) * e); if (t < 1) requestAnimationFrame(f); };
    requestAnimationFrame(f);
  }

  // ------------------------------------------------------- histoire (sticky)
  const chapters = $$(".chapter"), shots = $$(".frame .shot"), dots = $$(".frame .dots i");
  const frame = $(".frame");
  const storyClic = clic($(".stage-clic"), 40);
  const SX = [0.1, 0.46, 0.72, 0.2];                     // place de Clic sur le cadre
  const SPOSE = ["phone", "type", null, "phone"];        // ce qu'il fait à chaque étape
  const SACT = [null, null, "puzzled", null];
  let want = 0, at = -1, going = false;
  async function storyGo() {
    if (going || !storyClic) return;
    going = true;
    while (at !== want) {
      const i = want;
      if (reduce || M.still()) { setPose(storyClic, SPOSE[i]); at = i; break; }
      const ok = await M.run(storyClic, async () => {
        M.pose(storyClic, null);
        M.carry(storyClic, i === 3 ? "sheet" : null);
        const x = (frame ? frame.clientWidth : 600) * SX[i], dx = x - storyClic._x;
        await M.act.walkBy(storyClic, dx, Math.abs(dx) > 150);
        await M.act.rest(storyClic);
        if (SACT[i]) await M.act.step(storyClic, SACT[i]);
        if (i === 3) { await sleep(200); M.carry(storyClic, null); await M.act.moves.hop(storyClic); }
      });
      if (!ok) { await sleep(300); continue; }
      at = i;
      setPose(storyClic, SPOSE[i]);
    }
    going = false;
  }
  if (chapters.length) {
    const sio = new IntersectionObserver((es) => es.forEach((e) => {
      if (!e.isIntersecting) return;
      const i = chapters.indexOf(e.target);
      chapters.forEach((c, k) => c.classList.toggle("on", k === i));
      shots.forEach((s, k) => s.classList.toggle("on", k === i));
      dots.forEach((d, k) => d.classList.toggle("on", k === i));
      want = i; storyGo();
    }), { rootMargin: "-48% 0px -48% 0px" });
    chapters.forEach((c) => sio.observe(c));
  }

  // ---------------------------------------- galerie horizontale + Clic qui court
  const hz = $(".hz"), track = $(".track"), rail = $(".rail"), countEl = $(".hz-head .count b");
  const runner = clic(rail, 34);
  if (runner) runner._runner = true;
  let runStop = 0, lastX = 0, waved = false;
  function runTo(x) {
    if (!runner || runner._busy) return;
    const dx = x - lastX;
    runner.style.transition = "none";
    runner._x = x;
    runner.style.transform = "translate(" + x.toFixed(1) + "px,0px)";
    if (Math.abs(dx) > 0.6 && !reduce) {
      if (runner.dataset.pose) M.pose(runner, null);
      runner.dataset.v = dx > 0 ? "R" : "L";
      runner.classList.add("m-on");
      runner.classList.toggle("m-run", Math.abs(dx) > 6);
      runner.classList.toggle("m-walk", Math.abs(dx) <= 6);
      clearTimeout(runStop);
      runStop = setTimeout(() => {
        runner.classList.remove("m-run", "m-walk", "m-on");
        runner.dataset.v = "f";
        if (x > (rail.clientWidth - 60) && !waved) { waved = true; gesture(runner, "wave"); }
      }, 160);
    }
    lastX = x;
  }

  // ---------------------------------------------------- vidéo qui s'agrandit
  const vid = $(".vid"), video = $(".vid video"), cover = $(".vid-cover");
  const vidClic = clic($(".vid-clic"), 40);
  setPose(vidClic, "sit");
  function playVideo() {
    if (!video) return;
    vid.classList.add("playing");
    video.setAttribute("controls", "");
    video.play().catch(() => {});
    if (vidClic) { M.pose(vidClic, null); M.play(vidClic, "happy").then(() => setPose(vidClic, "mug")); }
  }
  cover && cover.addEventListener("click", playVideo);
  video && video.addEventListener("pause", () => vidClic && setPose(vidClic, "sit"));
  video && video.addEventListener("play", () => vidClic && setPose(vidClic, "mug"));
  $$("[data-play]").forEach((a) => a.addEventListener("click", (e) => {
    e.preventDefault();
    vid.scrollIntoView({ behavior: reduce ? "auto" : "smooth", block: "center" });
    setTimeout(playVideo, reduce ? 0 : 900);
  }));

  // ------------------------------------------- musique : Clic danse au tempo choisi
  const mus = $(".mus");
  if (mus) {
    const mc = clic($(".mus-clic"), innerWidth < 640 ? 44 : 56);
    const out = $(".mus-tempo output"), bars = $$(".mus-wave i"), cover = $(".mus-cover");
    const H = bars.map((_, i) => 0.25 + 0.75 * Math.abs(Math.sin(i * 1.7) * Math.cos(i * 0.61)));
    let bpm = 124, at = performance.now(), dance = 0, seen = false, taps = [], shown = -1, sync = 0;
    const show = () => { out.textContent = bpm; };
    const dances = (M && M.dances) || ["groove"];
    const pose = () => mc && setPose(mc, reduce ? null : "d-" + dances[dance % dances.length]);
    $("[data-dance]").addEventListener("click", () => { dance++; pose(); });
    $("[data-tap]").addEventListener("click", () => {
      const now = performance.now();
      if (taps.length && now - taps[taps.length - 1] > 1500) taps = [];
      taps.push(now);
      if (taps.length > 8) taps.shift();
      at = now;
      if (taps.length > 2) { bpm = Math.max(70, Math.min(175, Math.round(60000 * (taps.length - 1) / (now - taps[0])))); show(); }
    });
    const tick = (now) => {
      if (!seen) return;
      const pos = Math.max(0, (now - at) * bpm / 60000), ph = pos % 1, kick = Math.pow(1 - ph, 3);
      if (mc && M.beat && now - sync > 150) { sync = now; M.tempo({ bpm, at }); M.beat(mc); }
      cover.style.scale = 1 + kick * 0.025;
      const head = Math.floor(pos * 1.5) % bars.length;
      if (head !== shown) { shown = head; bars.forEach((b, i) => b.classList.toggle("on", i <= head)); }
      bars.forEach((b, i) => { const near = Math.max(0, 1 - Math.abs(i - head) / 7); b.style.scale = "1 " + (H[i] * (0.55 + near * kick * 0.6)).toFixed(3); });
      requestAnimationFrame(tick);
    };
    new IntersectionObserver(([e]) => {
      if (e.isIntersecting === seen) return;
      seen = e.isIntersecting;
      if (mc) { if (seen) pose(); else setPose(mc, null); }
      if (seen && !reduce) requestAnimationFrame(tick);
    }, { threshold: 0.2 }).observe(mus);
    if (reduce) bars.forEach((b, i) => { b.style.scale = "1 " + H[i]; });
  }

  // ------------------------------------------- installer : Clic grimpe la ligne
  const steps = $(".steps"), climbWrap = $(".steps .climber");
  const climber = clic(climbWrap, 30);
  if (climber) climber._runner = true;
  let climbStop = 0, lastY = 0;
  function climbTo(y) {
    if (!climber || climber._busy) return;
    const dy = y - lastY;
    climber.style.transition = "none";
    climber._y = y;
    climber.style.transform = "translate(0px," + y.toFixed(1) + "px)";
    if (Math.abs(dy) > 0.6 && !reduce) {
      climber.dataset.v = "R";
      climber.classList.add("m-on", dy < 0 ? "m-slide" : "m-climb");
      climber.classList.remove(dy < 0 ? "m-climb" : "m-slide");
      clearTimeout(climbStop);
      climbStop = setTimeout(() => { climber.classList.remove("m-climb", "m-slide", "m-on"); climber.dataset.v = "f"; }, 180);
    }
    lastY = y;
  }

  // ---------------------------------------------------------- FAQ : il se hisse
  const faqClic = clic($(".faq-clic"), 36);
  if (faqClic) {
    faqClic.style.opacity = reduce ? "1" : "0";
    new IntersectionObserver(([e], o) => {
      if (!e.isIntersecting) return;
      o.disconnect();
      if (!reduce) M.run(faqClic, () => M.act.hoist(faqClic, 0, 0, true)).then((ok) => { if (!ok) faqClic.style.opacity = "1"; });
    }, { rootMargin: "0px 0px -30% 0px" }).observe($(".faq"));
    $$(".faq details").forEach((d) => d.addEventListener("toggle", () => d.open && gesture(faqClic, Math.random() < 0.5 ? "nod" : "puzzled")));
  }

  // ------------------------------------------------------- fin : drapeau, salto
  const finalClic = clic($(".final-clic"), innerWidth < 640 ? 64 : 84);
  if (finalClic) {
    if (!reduce) finalClic.style.opacity = "0"; else setPose(finalClic, "flag");
    new IntersectionObserver(([e], o) => {
      if (!e.isIntersecting) return;
      o.disconnect();
      if (reduce) return;
      M.run(finalClic, async () => { await M.act.drop(finalClic, 0, 0, -innerHeight * 0.6); await sleep(200); await M.act.moves.happy(finalClic); })
        .then(() => { finalClic.style.opacity = "1"; setPose(finalClic, "flag"); });
    }, { rootMargin: "0px 0px -25% 0px" }).observe($(".final"));
    $$(".final .btn.main").forEach((a) => a.addEventListener("pointerenter", () => flip(finalClic)));
  }

  // Les écrans recréés (ui.js) font réagir Clic.
  addEventListener("declic:tap", (ev) => { if (heroClic && ev.detail.user) gesture(heroClic, ["nod", "hop", "wink"][Math.floor(Math.random() * 3)]); });
  addEventListener("declic:done", () => storyClic && storyClic._vis && gesture(storyClic, "happy"));
  addEventListener("declic:calc", () => storyClic && storyClic._vis && gesture(storyClic, "up"));
  addEventListener("declic:sent", () => storyClic && storyClic._vis && gesture(storyClic, "hop"));

  // Téléchargement : confettis en triangles et tout le monde est content.
  $$("a[data-dl]").forEach((a) => a.addEventListener("click", (e) => {
    confetti(e.clientX, e.clientY);
    clics.forEach((b) => b._vis && !b._runner && gesture(b, "happy"));
  }));
  function confetti(x, y) {
    if (reduce) return;
    const cols = ["#ff6a13", "#ff9b52", "#ffcfa8", "#f6f0ea", "#57d98c"];
    for (let i = 0; i < 36; i++) {
      const el = document.createElement("i");
      el.className = "confetti";
      el.style.left = x + "px"; el.style.top = y + "px";
      el.style.background = cols[i % cols.length];
      document.body.append(el);
      const a = Math.random() * Math.PI * 2, v = 120 + Math.random() * 260;
      const dx = Math.cos(a) * v, dy = Math.sin(a) * v - 180, r = (Math.random() - 0.5) * 900;
      el.animate([
        { transform: "translate(-50%,-50%) rotate(0deg) scale(1)", opacity: 1 },
        { transform: `translate(calc(-50% + ${dx}px), calc(-50% + ${dy}px)) rotate(${r / 2}deg) scale(1)`, opacity: 1, offset: 0.45 },
        { transform: `translate(calc(-50% + ${dx * 1.3}px), calc(-50% + ${dy + 420}px)) rotate(${r}deg) scale(.6)`, opacity: 0 },
      ], { duration: 1300 + Math.random() * 700, easing: "cubic-bezier(.2,.7,.4,1)" }).onfinish = () => el.remove();
    }
  }

  // ------------------------------------------------------------ démos du bento
  const clock = $(".clock"), clockDate = $(".clock-wrap small");
  function tick() {
    if (!clock) return;
    const d = new Date();
    const h = String(d.getHours()).padStart(2, "0"), m = String(d.getMinutes()).padStart(2, "0");
    clock.innerHTML = h + '<span style="opacity:' + (d.getSeconds() % 2 ? ".25" : "1") + '">:</span>' + m;
    if (clockDate) clockDate.textContent = d.toLocaleDateString(document.documentElement.lang, { weekday: "long", day: "numeric", month: "long" });
  }
  tick(); setInterval(tick, 1000);
  const typer = $(".typer .txt");
  if (typer && T.abbr) (async () => {
    for (let k = 0; ; k = (k + 1) % T.abbr.length) {
      const [ab, full] = T.abbr[k];
      typer.innerHTML = "";
      for (const ch of ab) { typer.innerHTML += '<span class="ab">' + ch + "</span>"; await sleep(reduce ? 0 : 140); }
      await sleep(700);
      typer.textContent = "";
      for (const ch of full) { typer.textContent += ch; await sleep(reduce ? 0 : 18); }
      await sleep(2600);
    }
  })();
  // Interrupteurs de démo ; « Clic, la mascotte » le fait vraiment partir (et revenir).
  $$(".mod").forEach((m) => m.addEventListener("click", async () => {
    const on = m.classList.toggle("on");
    m.setAttribute("aria-checked", on ? "true" : "false");
    if (m.dataset.k !== "clic") return;
    if (!on) {
      await Promise.all(clics.filter((b) => b._vis).map((b) => gesture(b, "wave")));
      document.documentElement.classList.add("no-clic");
    } else {
      document.documentElement.classList.remove("no-clic");
      clics.forEach((b) => b._vis && gesture(b, "happy"));
    }
  }));

  // Dernière version publiée (affichée si GitHub répond).
  const vchip = $(".vchip");
  if (vchip) fetch("https://api.github.com/repos/Mortyfly/declic-versions/releases/latest")
    .then((r) => (r.ok ? r.json() : null)).then((j) => { if (j && j.tag_name) { vchip.textContent = j.tag_name; vchip.hidden = false; } }).catch(() => {});

  // ---------------------------------------------------- tout ce qui suit le défilement
  const nav = $(".nav"), tilt = $(".hero-vis"), man = $(".manifesto"), words = $$(".manifesto .w");
  let raf = 0;
  function frameUpdate() {
    raf = 0;
    const vh = innerHeight, sy = scrollY;
    const docH = document.documentElement.scrollHeight - vh;
    nav.classList.toggle("solid", sy > 20);
    nav.style.setProperty("--sp", (docH > 0 ? sy / docH : 0).toFixed(4));
    if (tilt) tilt.style.setProperty("--hp", clamp(sy / (vh * 0.7)).toFixed(3));
    if (man && words.length) {
      const r = man.getBoundingClientRect();
      const p = clamp((vh * 0.85 - r.top) / (r.height * 0.9));
      const n = Math.floor(p * words.length * 1.05);
      words.forEach((w, i) => w.classList.toggle("lit", i < n));
    }
    if (hz && track && !small()) {
      const r = hz.getBoundingClientRect();
      const p = clamp(-r.top / (r.height - vh));
      // scrollWidth ignore la marge de droite d'une rangée flex : on l'ajoute.
      const max = track.scrollWidth + parseFloat(getComputedStyle(track).paddingLeft) - innerWidth;
      track.style.setProperty("--tx", (-max * p).toFixed(1) + "px");
      hz.style.setProperty("--hp2", p.toFixed(4));
      if (countEl) countEl.textContent = String(Math.min(track.children.length, Math.floor(p * track.children.length * 0.999) + 1)).padStart(2, "0");
      if (rail && runner) runTo(p * (rail.clientWidth - 40));
    }
    if (vid) {
      const r = vid.getBoundingClientRect();
      vid.parentNode.style.setProperty("--vp", clamp((vh - r.top) / (vh * 0.85)).toFixed(3));
    }
    if (steps && !small()) {
      const r = steps.getBoundingClientRect();
      const p = clamp((vh * 0.62 - r.top) / r.height);
      steps.style.setProperty("--ip", p.toFixed(3));
      if (climber) climbTo(p * Math.max(0, r.height - 60));
    }
  }
  const onScroll = () => { if (!raf) raf = requestAnimationFrame(frameUpdate); };
  addEventListener("scroll", onScroll, { passive: true });
  addEventListener("resize", onScroll);
  frameUpdate();
})();
