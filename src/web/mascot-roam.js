// Declic se balade dans l'appli (PC et téléphone) : il marche sur le haut des
// touches et des cartes, saute de l'une à l'autre, grimpe le long d'un mur,
// fait des tractions sous une barre, s'assoit les jambes dans le vide, fait la
// sieste quand personne ne touche à rien, et réagit à ce qui se passe (touche
// lancée, erreur, fichier envoyé, musique, direct OBS).
//
// Il ne gêne jamais : il passe dans une couche que les clics traversent ;
// au-dessus de quelque chose de cliquable, il devient lui aussi « transparent »
// aux clics et s'écarte si le pointeur ou le doigt approche. Il part quand on
// tape au clavier, et ne vient pas pendant une modification, un glisser-déposer
// ou une boîte de dialogue.
//
// Règle d'or : il n'apparaît ni ne disparaît jamais au milieu de l'écran, et il
// est toujours posé sur quelque chose. Il arrive de derrière un bloc, du haut ou
// du bord de l'écran, repart de la même façon ; ce qu'il commence (un mur, un
// saut), il le finit ; si son bloc s'en va, il tombe sur ce qu'il y a dessous.
//
//   MascotRoam.start({
//     level: () => "off" | "some" | "often" | "always",  // Jamais / Parfois / Souvent / Toujours
//     size: () => 30,                          // hauteur du corps (px)
//     blocked: () => false,                    // l'appli est occupée (dialogue, modification…)
//     ledges: () => [éléments],                // il marche sur leur bord du haut
//     walls: () => [{ x, side: "L" | "R" }],   // murs à grimper (depuis le sol)
//     floor: () => px,                         // le sol (bas de la fenêtre, haut de la barre d'onglets)
//     bars: () => [éléments],                  // barres de traction (leur bord du bas)
//     courier: () => élément | null,           // où il porte les fichiers envoyés
//     toast: () => élément | null,             // la bulle d'erreur
//     music: () => élément | null,             // un widget qui joue de la musique (data-track : le morceau)
//     tempo: async () => {},                   // demande le tempo de la musique (Mascot.tempo)
//     live: () => élément | null,              // le bouton « Direct » allumé d'OBS
//     cell: (el) => élément,                   // la case qui contient un élément
//     status: async () => ({ running, celebrate }),  // raccourcis en cours, cap de lancements à fêter
//     celebrated: (n) => {},                   // fête faite
//     text: (n) => "100 lancements !",         // son écriteau
//   });
//   MascotRoam.event("busy", { el, running: () => bool });  // un raccourci tourne : il court dessus
//   MascotRoam.event("run", { el, ok });  // "error", "send", "clip"
//   MascotRoam.now();                       // une balade tout de suite (Réglages)
//   MascotRoam.watch(mascotte);             // ses yeux suivent aussi le pointeur
(function () {
  "use strict";
  if (!window.Mascot || window.MascotRoam) return;
  const A = Mascot.act;
  const sleep = A.sleep;
  const rnd = (a, b) => a + Math.random() * (b - a);
  const pick = (l) => l[Math.floor(Math.random() * l.length)];
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const ABORT = new Error("mascot-abort");

  let cfg = null, layer = null, m = null;
  // La couche (layer) couvre l'écran et ne bouge jamais : son bord coupe ce qui
  // dépasse. C'est son contenu (rail) qui suit le bloc de Clic.
  let rail = null, SAFE = 0;
  const st = { busy: false, abort: false, pending: null, shown: false, dragging: false, napping: false, napDone: false,
    lastInput: Date.now(), lastKey: 0, lastVisit: 0, lastEvent: 0, lastMusic: 0, live: false, clicks: [], timer: 0, px: -1, py: -1,
    curEl: null, anchor: null, ox: 0, oy: 0, party: 0, rubs: [], rubX: 0, rubDir: 0, lastPet: 0, asked: 0, brandBusy: false, fidget: Date.now() + 20000 };
  const watchers = new Set();

  // ------------------------------------------------------------ géométrie
  let S = 30, W = 19, H0 = 29, C = 1.9;
  function measure() {
    S = Math.round(cfg.size() || 30);
    C = S / 15.8; W = Math.round(S * 9.8 / 15.8); H0 = S * 15.4 / 15.8;
    if (m && Math.abs(m._cell - C) > 0.01) Mascot.size(m, S);
    if (rail) SAFE = rail.previousElementSibling.offsetHeight || 0;
  }
  // Les pieds en (x, y) : position de l'élément (translation).
  const tx = (x) => x - W / 2, ty = (y) => y - H0;
  const feet = () => [m._x + W / 2, m._y + H0];
  const inside = (r) => r.width > 0 && r.height > 0;
  const at = (x, y, op) => A.place(m, tx(x), ty(y), op);
  const go = (x, y, ms, ease, op) => A.moveTo(m, tx(x), ty(y), ms, ease, op);
  function check() { if (st.abort) throw ABORT; }
  const $ = async (p) => { await p; check(); };
  async function idle(ms) { const t = Date.now(); while (Date.now() - t < ms) { await sleep(110); check(); } }

  // Place à garder au-dessus d'un rebord : sa taille, un chapeau, et la barre
  // d'état du téléphone ou de la tablette.
  const headroom = () => SAFE + S * 1.4;

  function covered(el, x, y) {
    const top = document.elementFromPoint(x, y);
    return !top || !(top === el || el.contains(top) || (layer && layer.contains(top)));
  }
  // Rebords visibles : le bord du haut des éléments donnés.
  function ledges() {
    rebase();
    const out = [];
    for (const el of cfg.ledges() || []) {
      if (!el || !el.getBoundingClientRect) continue;
      const r = el.getBoundingClientRect();
      // Assez de place pour lui au-dessus : sa tête ne sort pas de la fenêtre.
      if (r.width < W * 1.8 || r.top < headroom() || r.top > innerHeight - 14 || r.left < -1 || r.right > innerWidth + 1) continue;
      if (covered(el, r.left + r.width / 2, r.top + 4)) continue;
      out.push({ x1: r.left + W / 2 + 3, x2: r.right - W / 2 - 3, y: r.top, el });
    }
    return out;
  }
  function ledgeOf(el) {
    if (!el) return null;
    rebase();
    const r = el.getBoundingClientRect();
    if (!inside(r) || r.top < -S || r.top > innerHeight + S) return null;
    return { x1: r.left + W / 2 + 3, x2: Math.max(r.left + W / 2 + 3, r.right - W / 2 - 3), y: r.top, el };
  }
  const floorY = () => Math.min(innerHeight - 2, cfg.floor ? cfg.floor() : innerHeight - 2);
  // Le sol, vu comme un rebord : d'un mur à l'autre.
  function ground0() {
    let x1 = W / 2 + 2, x2 = innerWidth - W / 2 - 2;
    for (const w of (cfg.walls && cfg.walls()) || []) if (w.side === "L") x1 = Math.max(x1, w.x + W / 2 + 1); else x2 = Math.min(x2, w.x - W / 2 - 1);
    return { x1, x2: Math.max(x1, x2), y: floorY(), el: null, floor: true };
  }
  const same = (a, b) => !!a && !!b && (a.floor ? !!b.floor : a.el === b.el);
  const fresh = (L) => (L.floor ? ground0() : ledgeOf(L.el));
  const fits = (L) => !!L && L.y >= headroom() && L.y <= innerHeight - 10 && !covered(L.el, (L.x1 + L.x2) / 2, L.y + 4);
  // Le rebord le plus proche sous un point (pour atterrir).
  function below(x, y, list) {
    let best = null;
    for (const L of list) if (x >= L.x1 - W / 2 && x <= L.x2 + W / 2 && L.y >= y - 2 && (!best || L.y < best.y)) best = L;
    return best;
  }
  // Un rebord au hasard, de préférence dégagé : sans bloc juste au-dessus, il
  // ne cache rien.
  function choose(list) {
    const free = list.filter((L) => !list.some((o) => { if (o === L) return false; const r = o.el.getBoundingClientRect(); return r.bottom > L.y - S && r.top < L.y - 2 && r.right > L.x1 && r.left < L.x2; }));
    return pick(free.length && Math.random() < 0.8 ? free : list);
  }
  const gapX = (a, b) => Math.max(b.x1 - a.x2, a.x1 - b.x2, 0);
  // Peut-il passer d'un rebord à l'autre d'un seul mouvement ? En hauteur, il
  // s'accroche au bord : il faut être dessous.
  function can(a, b) {
    const up = a.y - b.y, g = gapX(a, b);
    if (up > S * 1.6) return g === 0 && up < S * 7;
    if (up < -S * 1.2) return g < W * 5 && (b.floor || up > -S * 9);
    return g < W * 6;
  }
  // Le chemin, de rebord en rebord (quatre au plus).
  function route(from, to) {
    const all = ledges().filter((L) => !same(L, to) && !same(L, from));
    let front = [[from]];
    const seen = [];
    for (let d = 0; d < 4 && front.length; d++) {
      const next = [];
      for (const p of front) {
        const a = p[p.length - 1];
        if (can(a, to)) return p.slice(1).concat(to);
        for (const b of all) if (seen.indexOf(b) < 0 && can(a, b)) { seen.push(b); next.push(p.concat(b)); }
      }
      front = next;
    }
    return null;
  }
  // Au-dessus de quelque chose de cliquable ? Alors les clics le traversent.
  const CLICKY = "button,a,input,select,textarea,label,summary,[role=button],[role=tab],[role=slider],[contenteditable],.key";
  function overClickable() {
    const [x, y] = feet();
    for (const yy of [y - H0 * 0.3, y - H0 * 0.75]) {
      const list = document.elementsFromPoint(x, yy);
      for (const el of list) {
        if (layer.contains(el)) continue;
        if (el.closest(CLICKY)) return true;
        break;
      }
    }
    return false;
  }
  // Accroché au bloc où il se trouve : quand la page défile, la couche suit ce
  // bloc (décalage ox, oy) ; le décalage est remis dans sa position avant tout
  // nouveau calcul de rebords.
  function rebase() {
    if (!m || (!st.ox && !st.oy)) return;
    A.place(m, m._x + st.ox, m._y + st.oy);
    st.ox = st.oy = 0;
    rail.style.transform = "";
    if (st.curEl) st.anchor = st.curEl.getBoundingClientRect();
  }
  function anchorTo(el) { rebase(); st.curEl = el || null; st.anchor = st.last = el ? el.getBoundingClientRect() : null; }
  // La page a été redessinée : son bloc a été remplacé par un autre, au même
  // endroit. Il reste dessus.
  function regrip() {
    if (!st.curEl || st.curEl.isConnected || !st.last) return;
    let best = null, d = W * 2;
    for (const el of cfg.ledges() || []) {
      const r = el.getBoundingClientRect(), k = Math.abs(r.left - st.last.left) + Math.abs(r.top - st.last.top) + Math.abs(r.width - st.last.width) / 2;
      if (inside(r) && k < d) { d = k; best = el; }
    }
    if (best) st.curEl = best;
  }
  // Son bloc bouge (défilement, page qui se réorganise) : il bouge avec.
  let followRaf = 0;
  function follow() {
    followRaf = 0;
    if (!st.shown || !st.anchor || !st.curEl || st.dragging) return;
    regrip();
    if (!st.curEl.isConnected) return;
    const r = st.curEl.getBoundingClientRect();
    if (!inside(r)) return;
    st.last = r;
    const ox = r.left - st.anchor.left, oy = r.top - st.anchor.top;
    if (ox === st.ox && oy === st.oy) return;
    st.ox = ox; st.oy = oy;
    rail.style.transform = ox || oy ? "translate(" + ox + "px," + oy + "px)" : "";
  }
  // Surveillance pendant qu'il est là : bloc retiré ou caché (changement
  // d'onglet), passé sous autre chose, sorti de l'écran, page indisponible.
  let guard = 0, strikes = 0, beat = 0;
  function lost() {
    if (cfg.blocked && cfg.blocked()) return "blocked";
    const fx = m._x + W / 2 + st.ox, fy = m._y + H0 + st.oy;
    if (st.curEl) {
      const r = st.curEl.getBoundingClientRect();
      if (!st.curEl.isConnected || !inside(r)) return "gone";
      if (r.top < -S * 0.2 || r.top > innerHeight + S * 1.2) return "out";
      if (r.top > 0 && r.top < innerHeight - 6 && covered(st.curEl, r.left + r.width / 2, r.top + 4)) return "under";
    } else if (fy < -H0 || fy > innerHeight + H0 * 2 || fx < -W * 3 || fx > innerWidth + W * 3) return "out";
    return "";
  }
  function placement() {
    if (!st.shown || st.dragging || st.pending || st.leaving || !m) { strikes = 0; return; }
    const why = lost();
    if (!why) { strikes = 0; return; }
    if (++strikes < 2) return;
    strikes = 0;
    if (why === "blocked") interrupt(fallOut);
    else if (why === "gone") interrupt(async () => settle(await ground())); // plus rien sous ses pieds : il tombe
    else if (why === "out") interrupt(async () => { hide(); await settle(null); });
    else interrupt(async () => { rebase(); const [x, y] = feet(); if (m.style.opacity !== "0") await A.duck(m, tx(x), ty(y)); hide(); await settle(null); });
  }
  function refreshHit() { if (m && st.shown && !st.dragging) m.style.pointerEvents = overClickable() ? "none" : "auto"; }
  function near(x, y, d) { const r = m.getBoundingClientRect(); return x > r.left - d && x < r.right + d && y > r.top - d && y < r.bottom + d; }

  // ------------------------------------------------------------ apparition
  function ensure() {
    if (layer) return;
    const s = document.createElement("style");
    s.textContent = ".m-roam{position:fixed;top:0;left:0;right:0;bottom:0;pointer-events:none;z-index:70;overflow:hidden}" +
      ".m-roam[hidden]{display:none}.m-rail{position:absolute;top:0;left:0;right:0;bottom:0}.m-safe{position:fixed;top:0;visibility:hidden;pointer-events:none;height:env(safe-area-inset-top,0px)}.m-roam .mascot{position:absolute;left:0;top:0;touch-action:none;cursor:grab;will-change:transform;-webkit-touch-callout:none;-webkit-user-drag:none}" +
      ".m-roam .mascot.m-drag{cursor:grabbing}" +
      ".m-say{position:absolute;left:0;top:0;padding:5px 10px;border-radius:9px;background:#ffd23f;color:#15120e;font:700 13px/1.25 system-ui,sans-serif;white-space:nowrap;box-shadow:0 2px 0 rgba(0,0,0,.35);transform-origin:50% 100%;animation:m-say .35s cubic-bezier(.3,1.6,.5,1)}" +
      "@keyframes m-say{from{opacity:0;transform:scale(.4)}}" +
      ".mascot.m-away{opacity:.18;filter:grayscale(.7);transition:opacity .35s,filter .35s}";
    document.head.append(s);
    layer = document.createElement("div");
    layer.className = "m-roam";
    layer.hidden = true;
    layer.setAttribute("aria-hidden", "true");
    m = Mascot.create({ size: S, playful: false });
    m._cut = () => st.abort; // une marche s'arrête là où il est
    m.style.opacity = "0";
    rail = document.createElement("div");
    rail.className = "m-rail";
    rail.append(m);
    const safe = document.createElement("div");
    safe.className = "m-safe";
    layer.append(safe, rail);
    document.body.append(layer);
    m._minY = () => SAFE + S * 0.2 - st.oy;
    m._room = () => (m._y + H0 + st.oy - SAFE) / S;
    m.addEventListener("pointerdown", grab);
    m.addEventListener("touchstart", noScroll, { passive: false });
    m.addEventListener("touchmove", noScroll, { passive: false });
    m.addEventListener("contextmenu", (e) => e.preventDefault());
  }
  function reset() {
    Mascot.pose(m, null); Mascot.carry(m, null); Mascot.look(m, null);
    m.className = "mascot"; m.dataset.v = "f";
    Mascot.mood(m, "idle");
    Mascot.wear(m, Mascot.outfit());
    layer.querySelectorAll(".m-say").forEach((x) => x.remove());
    m.style.clipPath = "";
  }
  // Un petit écriteau au-dessus de sa tête.
  function say(text) {
    const s = document.createElement("div");
    s.className = "m-say"; s.textContent = text;
    rail.append(s);
    const [x, y] = feet(), w = s.offsetWidth;
    s.style.left = clamp(x - w / 2, 4, innerWidth - w - 4) + "px";
    s.style.top = Math.max(4, y - H0 - S * 0.75 - s.offsetHeight) + "px";
    return () => s.remove();
  }
  const night = () => { const h = new Date().getHours(); return h >= 23 || h < 6; };
  function hide() {
    if (st.shown) away(false);
    clearInterval(guard); guard = 0; strikes = 0;
    st.shown = false; st.napping = false; st.resident = false; st.leaving = false; st.dancing = false;
    st.ox = st.oy = 0; st.anchor = null; st.curEl = null;
    if (rail) rail.style.transform = "";
    if (m) { m.style.transition = "none"; m.style.opacity = "0"; m.style.pointerEvents = "none"; }
    if (layer) layer.hidden = true;
  }
  // Exécute une balade ; une interruption (clic, attrape, curseur trop près,
  // événement) remplace la suite par sa propre réaction.
  async function run(fn) {
    if (st.busy || Mascot.still()) return;
    ensure(); measure();
    st.busy = true; st.abort = false; st.pending = null;
    layer.hidden = false;
    m._busy = true;
    reset();
    try {
      while (fn) {
        try { await fn(); } catch (e) { if (e !== ABORT) console.warn("mascotte :", e); }
        fn = st.pending; st.pending = null; st.abort = false;
        // La réaction repart d'une pose neutre, là où il se trouve.
        layer.querySelectorAll(".m-say").forEach((x) => x.remove());
        m.style.clipPath = "";
        if (fn && !st.dragging) { Mascot.pose(m, null); Mascot.carry(m, null); Mascot.wear(m, Mascot.outfit()); m.className = "mascot"; m.dataset.v = "f"; }
        st.leaving = false;
      }
    } finally {
      m._busy = false; st.busy = false; hide(); st.lastVisit = Date.now();
    }
  }
  function interrupt(fn) {
    if (!st.busy) { run(fn); return; }
    st.pending = fn; st.abort = true;
  }
  function show() {
    if (!st.shown) away(true);
    st.shown = true; layer.hidden = false; refreshHit();
    if (!guard) guard = setInterval(() => { follow(); if (++beat % 5 === 0) placement(); }, 130);
  }
  // Pendant la balade, sa place à côté du nom de l'appli reste vide (silhouette
  // pâle), l'icône de l'onglet aussi ; au retour, il y saute.
  let favAway = "", awayOn = false;
  function away(on) {
    if (awayOn === on) return;
    awayOn = on;
    watchers.forEach((w) => {
      if (!w.isConnected) return;
      w.classList.toggle("m-away", on);
      if (!on && !Mascot.still()) Mascot.play(w, "hop");
    });
    try { favicon(on); } catch (_) {}
  }
  function favicon(on) {
    const links = [].slice.call(document.querySelectorAll('link[rel~="icon"]'));
    if (!links.length) return;
    links.forEach((l) => { if (!l.dataset.home) l.dataset.home = l.href; });
    const set = () => links.forEach((l) => (l.href = awayOn && favAway ? favAway : l.dataset.home));
    if (!on || favAway) { set(); return; }
    const img = new Image();
    img.onload = () => {
      try {
        const c = document.createElement("canvas"), g = c.getContext("2d");
        c.width = c.height = 64;
        g.imageSmoothingEnabled = false;
        g.drawImage(img, 0, 0, 64, 64);
        const p = g.getImageData(2, 2, 1, 1).data;
        g.fillStyle = "rgba(" + p[0] + "," + p[1] + "," + p[2] + ",.8)";
        g.fillRect(0, 0, 64, 64);
        favAway = c.toDataURL("image/png");
        set();
      } catch (_) {}
    };
    img.src = links[0].dataset.home;
  }

  // ------------------------------------------------------------ se poser
  // Le rebord où il se tient, ou null s'il est en l'air.
  function spot() {
    if (!st.shown) return null;
    regrip(); rebase();
    const [x, y] = feet();
    const on = (L) => L && Math.abs(L.y - y) < 5 && x > L.x1 - W * 0.6 && x < L.x2 + W * 0.6;
    let L = ledgeOf(st.curEl);
    if (!on(L)) { L = ledges().find(on) || null; if (L) anchorTo(L.el); }
    if (!L) { const F = ground0(); if (on(F)) { L = F; anchorTo(null); } }
    if (L && L.y !== y) at(x, L.y);
    return L;
  }
  // Rien sous ses pieds : il tombe jusqu'au premier rebord, ou jusqu'au sol.
  async function ground() {
    if (!st.shown) return null;
    if (m.style.opacity === "0") { // caché derrière son bloc : il remonte
      const L = ledgeOf(st.curEl);
      if (!fits(L)) { hide(); return null; }
      await enter(L, clamp(feet()[0], L.x1, L.x2), "hoist");
      return spot();
    }
    let L = spot();
    if (L) return L;
    const [x, y] = feet(), F = ground0();
    if (y > F.y + S || x < -W || x > innerWidth + W) { hide(); return null; }
    L = below(x, y, ledges()) || F;
    anchorTo(L.el);
    m.dataset.v = "f"; m.classList.add("m-on", "m-fall");
    await $(go(clamp(x, L.x1, L.x2), L.y, 160 + Math.sqrt(Math.max(0, L.y - y)) * 24, "cubic-bezier(.5,0,1,1)"));
    m.classList.remove("m-fall"); m.classList.add("m-land");
    await $(sleep(300));
    m.classList.remove("m-land");
    await $(A.limbs(m, false));
    refreshHit();
    return L;
  }
  async function walkTo(x, run) {
    const dx = x - feet()[0];
    if (Math.abs(dx) < 3) return;
    await $(A.walkBy(m, dx, run));
    await $(A.rest(m));
  }
  // D'un rebord au suivant : à côté il saute, plus haut il s'accroche au bord et
  // se hisse, plus bas il se laisse tomber.
  async function hop(a, b, x) {
    const fx = feet()[0];
    if (a.y - b.y > S * 1.6) {
      const sx = clamp(clamp(fx, b.x1, b.x2), Math.max(a.x1, b.x1), Math.min(a.x2, b.x2));
      await walkTo(sx, Math.abs(sx - fx) > W * 6);
      anchorTo(b.el);
      await $(A.scale(m, tx(feet()[0]), ty(b.y)));
    } else {
      const sx = b.x1 > a.x2 ? a.x2 : b.x2 < a.x1 ? a.x1 : fx;
      if (Math.abs(sx - fx) > W * 2.5) await walkTo(sx, true);
      const px = feet()[0], to = b.x1 > px ? Math.min(b.x1 + W * 0.8, b.x2) : b.x2 < px ? Math.max(b.x2 - W * 0.8, b.x1) : clamp(x === undefined ? px : clamp(x, px - W * 4, px + W * 4), b.x1, b.x2);
      anchorTo(b.el);
      await $(A.jumpTo(m, tx(to), ty(b.y)));
      await $(A.rest(m));
    }
    refreshHit();
  }
  // Un mur à grimper depuis le sol, jusqu'à la hauteur d'un rebord voisin.
  function wallWay(target) {
    const F = ground0(), out = [];
    for (const w of (cfg.walls && cfg.walls()) || []) {
      const wx = w.side === "L" ? w.x + W / 2 + 1 : w.x - W / 2 - 1;
      for (const L of ledges()) if (F.y - L.y > S * 1.5 && (w.side === "L" ? L.x1 - wx : wx - L.x2) < W * 5 && (w.side === "L" ? L.x2 > wx : L.x1 < wx)) out.push({ w, wx, L });
    }
    return target ? out.find((o) => same(o.L, target)) || out.find((o) => route(o.L, target)) || null : out.length ? pick(out) : null;
  }
  async function climbTo(o) {
    const F = ground0();
    if (!st.shown) await enter(F, clamp(o.wx + (o.w.side === "L" ? 1 : -1) * W * rnd(3, 6), F.x1, F.x2), "hoist");
    await walkTo(o.wx, false);
    await $(A.climbBy(m, o.w.side, feet()[1] - o.L.y + S * 0.25, true));
    const L = ledgeOf(o.L.el);
    if (!L) return;
    anchorTo(L.el);
    await $(A.jumpTo(m, tx(o.w.side === "L" ? Math.min(Math.max(o.wx, L.x1) + W * 0.8, L.x2) : Math.max(Math.min(o.wx, L.x2) - W * 0.8, L.x1)), ty(L.y), { quick: true }));
    await $(A.rest(m));
    refreshHit();
  }
  // Aller se poser sur un rebord, d'où qu'il soit. Aucun chemin : il passe
  // derrière son bloc et ressort derrière l'autre.
  async function reach(L, x, how) {
    let cur = st.shown ? await ground() : null;
    if (!cur) { await enter(L, x, how); return spot() || L; }
    if (!same(cur, L)) {
      let path = route(cur, L);
      const w = !path && cur.floor && !L.floor ? wallWay(L) : null;
      if (w) { await climbTo(w); cur = (await ground()) || cur; path = same(cur, L) ? [] : route(cur, L); }
      if (!path) {
        const [fx, fy] = feet();
        await $(A.duck(m, tx(fx), ty(fy)));
        L = fresh(L);
        if (!L) { hide(); return null; }
        await enter(L, x, pick(["hoist", "peek"]));
        return spot() || L;
      }
      for (const n of path) {
        const N = fresh(n);
        if (!N) break;
        await hop(cur, N, x);
        cur = spot() || (await ground());
        if (!cur) return null;
      }
    }
    if (same(cur, L)) { const to = clamp(x, cur.x1, cur.x2); if (Math.abs(to - feet()[0]) > W) await walkTo(to, true); }
    return spot() || cur;
  }

  // ------------------------------------------------------------ entrées, sorties
  async function enter(L, x, how) {
    anchorTo(L.el);
    x = clamp(x, L.x1, L.x2);
    const [, y0] = [0, L.y], over = L.floor || ledges().some((o) => !same(o, L) && o.y < y0 && x > o.x1 - W && x < o.x2 + W);
    // Par le haut seulement si rien n'est sur son passage.
    if (!how || (over && (how === "drop" || how === "float"))) how = pick(over ? ["hoist", "peek"] : ["hoist", "hoist", "peek", "peek", "drop", "float"]);
    if (how === "float" && L.y < S * 6) how = "peek";
    m.classList.remove("m-fall", "m-reach");
    if (how === "float") {
      at(x, -S * 0.2, 1); show();
      await $(A.floatTo(m, tx(x), ty(L.y), ty(-S * 0.2)));
    } else if (how === "drop") {
      at(x, -S * 0.4, 1); show();
      await $(A.drop(m, tx(x), ty(L.y), ty(-S * 0.4)));
    } else {
      at(x, L.y, 0); show();
      await $((how === "peek" ? A.peek : A.hoist)(m, tx(x), ty(L.y)));
    }
    refreshHit();
  }
  // Départ : derrière son bloc, en ballon jusqu'en haut, ou en planche dans le vide.
  async function leave(L) {
    L = (L && spot()) || (await ground());
    if (!L) { hide(); return; }
    const [x, y] = feet(), right = L.x2 - x > x - L.x1, end = right ? L.x2 + W : L.x1 - W;
    const clear = !L.floor && !below(end + (right ? W * 2 : -W * 2), y + 4, ledges());
    const how = pick(["duck", "duck", "duck", "float"].concat(clear ? ["skate", "skate"] : []));
    if (how === "duck") {
      await $(A.step(m, pick(["wave", "wink", "bow", "salute", "nod"])));
      st.leaving = true;
      await $(A.duck(m, tx(x), ty(y)));
    } else if (how === "float") {
      Mascot.pose(m, "balloon");
      await idle(600);
      st.leaving = true;
      await $(A.moveTo(m, tx(clamp(x + rnd(-40, 40), W, innerWidth - W)), ty(-S * 3), 900 + (y + S * 3) * 6, "cubic-bezier(.4,0,.7,.9)", undefined, true));
      Mascot.pose(m, null);
    } else {
      st.leaving = true;
      await $(A.gait(m, "skate", end - x));
      m.classList.add("m-fall", "m-on");
      await $(go(end + (right ? W * 2 : -W * 2), innerHeight + S * 2, 260 + Math.sqrt(innerHeight + S * 2 - y) * 22, "cubic-bezier(.4,0,1,1)"));
    }
    hide();
  }
  // La page n'est plus à lui (dialogue, modification) : il se laisse tomber.
  async function fallOut() {
    if (!st.shown) return;
    rebase();
    st.leaving = true;
    const [x, y] = feet();
    if (m.style.opacity !== "0" && y < innerHeight) {
      m.classList.add("m-on", "m-fall");
      await go(x, innerHeight + S * 2, 200 + Math.sqrt(innerHeight + S * 2 - y) * 18, "cubic-bezier(.5,0,1,1)");
    }
    hide();
  }
  // Fin d'une réaction : la musique d'abord, sinon il reprend sa vie d'où il est
  // (« Toujours ») ou s'en va.
  async function settle(L) {
    if (cfg.blocked && cfg.blocked()) return fallOut();
    const mu = lively() && stage();
    if (mu) await danceOn(mu);
    if (level() === "always" && !Mascot.still()) return st.shown ? stay() : resident();
    if (st.shown) await leave(mu ? null : L);
  }

  // ------------------------------------------------------------ ce qu'il fait
  // Une petite pause assise (avec tasse le lundi matin, yo-yo de temps en temps).
  async function sitAWhile(long) {
    const d = new Date();
    const p = d.getDay() === 1 && d.getHours() >= 6 && d.getHours() < 12 && Math.random() < 0.7 ? "mug" : pick(["sit", "sit", "sit", "yoyo", "read", "read", "juggle", "zen", "rope", "tunes"]);
    // Assis, les fesses posées pile sur le haut du bloc (le corps s'arrête à
    // la ligne des pieds), les jambes dans le vide devant.
    Mascot.pose(m, p);
    refreshHit();
    await idle(long || rnd(2600, 5200));
    Mascot.pose(m, null);
    await $(A.limbs(m, false));
  }
  // Un numéro au hasard : gestes, démarches, tours.
  const TRICKS = ["wave", "wink", "hop", "stretch", "nod", "up", "flip", "spin", "tada", "laugh", "glance", "idea", "phew", "love"];
  async function trick(cur) {
    const mo = new Date().getMonth(), x = feet()[0];
    const right = cur.x2 - x > x - cur.x1, room = right ? cur.x2 - x : x - cur.x1;
    if (room > W * 3 && Math.random() < 0.4) {
      await $(A.gait(m, pick(["moon", "roll", "tiptoe", "skate"]), (right ? 1 : -1) * Math.min(room, W * rnd(3, 7))));
      await $(A.rest(m));
    } else await $(A.step(m, pick(mo === 11 || mo < 2 ? TRICKS.concat("shiver", "sneeze") : TRICKS)));
  }
  // La nuit : il bâille, se couche, et dort jusqu'à ce qu'on le dérange.
  async function toBed(ms) {
    await $(A.step(m, "yawn"));
    Mascot.pose(m, "bed"); refreshHit();
    const t = Date.now(), since = st.lastInput;
    while (Date.now() - t < ms || st.lastInput === since) { await idle(400); if (Date.now() - t > 3600000) break; }
    Mascot.pose(m, null);
    await $(A.step(m, "stretch"));
  }
  async function lookAround() {
    for (const v of ["L", "R", "f"]) { m.dataset.v = v; await idle(rnd(380, 700)); }
  }
  // Tractions : il saute s'accrocher à une barre depuis le rebord du dessous, et
  // retombe dessus.
  function barWay() {
    const list = ledges(), out = [];
    for (const el of (cfg.bars && cfg.bars()) || []) {
      if (!el) continue;
      const r = el.getBoundingClientRect(), fy = r.bottom + 19.4 * C;
      if (r.width < W * 3 || r.bottom < S * 0.4) continue;
      for (const L of list) {
        const a = Math.max(L.x1, r.left + W * 1.5), b = Math.min(L.x2, r.right - W * 1.5);
        if (b > a && L.y > fy && L.y - fy < S * 4 && !list.some((o) => o !== L && o.y > r.bottom && o.y < L.y && o.x1 < b && o.x2 > a)) out.push({ el, L, a, b });
      }
    }
    return out.length ? pick(out) : null;
  }
  async function hangBar(o) {
    if (!(await reach(o.L, rnd(o.a, o.b)))) return;
    const [x, y] = feet(), fy = o.el.getBoundingClientRect().bottom + 19.4 * C;
    await $(A.limbs(m, true));
    m.classList.add("m-crouch"); await $(sleep(140)); m.classList.remove("m-crouch");
    m.classList.add("m-reach");
    await $(go(x, fy, 200 + Math.sqrt(Math.max(0, y - fy)) * 18, "cubic-bezier(.2,.7,.4,1)"));
    await $(A.hangOn(m, { hanging: true }));
    await idle(400);
    m.classList.remove("m-reach");
    await ground();
    await $(A.step(m, pick(["phew", "hop", "wave"])));
  }
  // Une chose à la fois, là où il se tient.
  async function doOne(calm) {
    const cur = await ground();
    if (!cur) return;
    const r = Math.random(), x = feet()[0];
    // Au sol, ou la tête hors de l'écran : il remonte.
    if ((cur.floor && r < 0.6) || cur.y < S * 1.2) {
      const list = ledges(), w = cur.floor && wallWay();
      if (w && Math.random() < 0.6) await climbTo(w);
      else if (list.length) { const L = choose(list); await reach(L, rnd(L.x1, L.x2)); }
      return;
    }
    if (r < 0.26) await sitAWhile(calm ? rnd(6000, 15000) : 0);
    else if (r < 0.44) {
      const nx = rnd(cur.x1, cur.x2);
      if (Math.abs(nx - x) > W) await walkTo(nx, Math.random() < 0.3);
    } else if (r < 0.64) {
      const near = ledges().filter((L) => !same(L, cur) && can(cur, L));
      if (near.length) await hop(cur, choose(near));
    } else if (r < 0.7) {
      const b = barWay(), w = wallWay();
      if (b && Math.random() < 0.6) await hangBar(b);
      else if (w && can(cur, ground0())) { await reach(ground0(), w.wx); await climbTo(w); }
    } else if (r < 0.88) await trick(cur);
    else await lookAround();
    refreshHit();
  }

  // ------------------------------------------------------------ balades
  async function visit(L, o) {
    o = o || {};
    await reach(L, rnd(L.x1, L.x2), o.how);
    const n = o.acts || 2 + Math.floor(Math.random() * 3);
    for (let i = 0; i < n; i++) { await doOne(false); await idle(rnd(250, 800)); }
    if (new Date().getDay() === 5 && new Date().getHours() >= 16 && Math.random() < 0.4) await $(A.step(m, "dance"));
    await settle(await ground());
  }
  async function wallTrip(o) {
    if (st.shown) await reach(ground0(), o.wx);
    await climbTo(o);
    await $(A.step(m, "wave"));
    await settle(await ground());
  }
  async function barTrip(o) { await hangBar(o); await settle(await ground()); }
  async function resident(how) {
    const list = ledges();
    if (!list.length) { await $(sleep(1500)); return; }
    const L = choose(list);
    await enter(L, rnd(L.x1, L.x2), how);
    await stay();
  }
  // « Toujours » : il vit là, d'une chose à l'autre, sans jamais s'éclipser.
  async function stay() {
    st.resident = true;
    for (;;) {
      const cur = await ground();
      if (!cur) return;
      st.resident = true;
      if (level() !== "always" || Mascot.still()) { await leave(cur); return; }
      const mu = stage();
      if (mu) { await danceOn(mu); await idle(400); continue; }
      if (night() && !noSleep() && Math.random() < 0.5) { await toBed(rnd(60000, 180000)); await idle(4000); continue; }
      // Rien ne bouge depuis un moment : sieste sur place jusqu'au prochain geste.
      if (!st.napDone && !noSleep() && Date.now() - st.lastInput > 100000) {
        st.napDone = true; st.napping = true;
        // Réveillé en l'attrapant : la sieste prend fin aussi (sinon il restait
        // « endormi » pour le reste de la visite et ne réagissait plus à rien).
        try {
          await $(A.step(m, "yawn"));
          Mascot.pose(m, "nap"); refreshHit();
          const since = st.lastInput;
          while (st.lastInput === since) await idle(400);
        } finally { st.napping = false; }
        Mascot.pose(m, null);
        await $(A.step(m, "startle")); await $(A.step(m, "stretch"));
      } else await doOne(true);
      await idle(rnd(2500, 8000));
    }
  }
  async function nap() {
    const list = ledges();
    if (!list.length) return;
    const L = choose(list);
    st.napping = true;
    try {
      await reach(L, rnd(L.x1, L.x2), "hoist");
      await $(A.step(m, "yawn"));
      Mascot.pose(m, "sit");
      await idle(1400);
      Mascot.pose(m, night() ? "bed" : "nap");
      refreshHit();
      const since = st.lastInput;
      while (st.lastInput === since) await idle(400);
    } finally { st.napping = false; }
    // Réveil en sursaut, étirement, et il s'en va.
    Mascot.pose(m, null);
    await $(A.step(m, "startle"));
    await $(A.step(m, "stretch"));
    await settle(await ground());
  }
  async function flag() {
    const list = ledges();
    if (!list.length) return;
    const L = choose(list);
    await reach(L, rnd(L.x1, Math.max(L.x1, L.x2 - W)));
    Mascot.pose(m, "flag");
    await idle(2600);
    Mascot.pose(m, null);
    await $(A.step(m, "happy"));
    await settle(await ground());
  }
  // Une balade au hasard parmi celles possibles sur cette page.
  function anyRoam() {
    const opts = [], list = ledges();
    // Après 23 h, il vient surtout dormir.
    if (list.length && night() && !noSleep() && Math.random() < 0.7) return async () => { const L = choose(list); await reach(L, rnd(L.x1, L.x2), "hoist"); await toBed(rnd(40000, 90000)); await settle(await ground()); };
    if (list.length) opts.push(...[1, 2, 3, 4].map(() => () => visit(choose(list))));
    const w = wallWay(), b = barWay();
    if (w) opts.push(() => wallTrip(w));
    if (b) opts.push(() => barTrip(b));
    if (list.length && Math.random() < 0.08) opts.push(flag);
    return opts.length ? pick(opts) : null;
  }

  // ------------------------------------------------------------ réactions
  // Un raccourci tourne : il court dessus, de long en large, tant que ça dure.
  // Il transpire au bout d'un moment, puis patiente en jonglant.
  async function onBusy(el, running) {
    const L = ledgeOf(cfg.cell ? cfg.cell(el) : el);
    if (!fits(L) || !running()) return settle(await ground());
    await reach(L, (L.x1 + L.x2) / 2);
    const t0 = Date.now();
    let right = Math.random() < 0.5;
    while (running()) {
      const cur = spot(), ms = Date.now() - t0;
      if (!cur) break;
      if (ms > 7000) m.classList.add("m-tired");
      if (ms > 26000) {
        m.classList.remove("m-tired");
        await $(A.step(m, "phew"));
        Mascot.pose(m, pick(["juggle", "read", "yoyo"]));
        while (running()) await idle(250);
        break;
      }
      if (cur.x2 - cur.x1 > W * 2.2) {
        await $(A.walkBy(m, (right ? cur.x2 : cur.x1) - feet()[0], true));
        right = !right;
      } else { Mascot.pose(m, "run"); await idle(500); }
    }
    // Terminé : la fin est annoncée par l'événement « run » ; sans nouvelles
    // (raccourci arrêté), il souffle et repart.
    m.classList.remove("m-tired"); Mascot.pose(m, null);
    await idle(900);
    await $(A.step(m, "phew"));
    await settle(await ground());
  }
  // 100ᵉ lancement (puis 500, 1000…) : confettis, chapeau et écriteau.
  async function party(n) {
    const list = ledges();
    if (!list.length) return settle(await ground());
    const wide = list.slice().sort((a, b) => (b.x2 - b.x1) - (a.x2 - a.x1))[0];
    await reach(wide, (wide.x1 + wide.x2) / 2, wide.y > S * 7 ? "float" : "hoist");
    Mascot.wear(m, n >= 1000 ? "crown" : "party");
    if (cfg.celebrated) cfg.celebrated(n);
    const bye = say(cfg.text ? cfg.text(n) : String(n));
    try {
      await $(A.step(m, "cheer")); await $(A.step(m, "flip")); await $(A.step(m, "cheer")); await $(A.step(m, "dance")); await $(A.step(m, "bow"));
      await idle(900);
    } finally { bye(); }
    Mascot.wear(m, Mascot.outfit());
    await settle(await ground());
  }
  // Caressé (le pointeur va et vient sur lui) : des cœurs.
  async function onPet() {
    await ground();
    await $(A.step(m, "love"));
    await idle(1800);
    await settle(await ground());
  }
  async function onRun(el, ok) {
    const L = ledgeOf(cfg.cell ? cfg.cell(el) : el);
    if (!fits(L)) return settle(await ground());
    await reach(L, (L.x1 + L.x2) / 2);
    if (ok) { await $(A.step(m, pick(["stomp", "stomp", "flip", "tada", "spin"]))); await $(A.step(m, pick(["happy", "salute", "wink"]))); }
    else await $(A.step(m, "puzzled"));
    await idle(500);
    await settle(await ground());
  }
  async function onError() {
    const t = cfg.toast && cfg.toast();
    await sleep(80);
    const L = t && !t.hidden ? ledgeOf(t) : null;
    if (fits(L)) await reach(L, rnd(L.x1, L.x2));
    else if (!st.shown) return;
    else await ground();
    await $(A.step(m, "puzzled"));
    await idle(600);
    await settle(await ground());
  }
  // Coursier : un fichier (feuille) ou un presse-papier (il l'attrape d'abord).
  async function courier(what) {
    const target = cfg.courier && cfg.courier(), list = ledges();
    const r = target && target.getBoundingClientRect(), post = r && inside(r);
    if (st.shown) await ground();
    if (!st.shown && what === "send" && post) { // il arrive en courant par le bord de l'écran
      Mascot.carry(m, "sheet");
      anchorTo(null);
      at(innerWidth + W, floorY(), 1); show();
    } else {
      if (!st.shown) { if (!list.length) return; const L = choose(list); await enter(L, rnd(L.x1, L.x2), "hoist"); }
      if (what === "clip") await $(A.step(m, "catch"));
      Mascot.carry(m, "sheet");
      await $(sleep(300));
    }
    if (post) { // jusqu'à « Envoyer » : il saute dessus et se glisse derrière avec sa feuille
      const F = ground0(), end = Math.max(F.x1, r.right + W);
      if (spot() && !spot().floor) { anchorTo(null); await $(A.jumpTo(m, tx(clamp(feet()[0], F.x1, F.x2)), ty(F.y))); }
      if (Math.abs(end - feet()[0]) > 3) await $(A.walkBy(m, end - feet()[0], true));
      const q = target.getBoundingClientRect(), qx = q.left + q.width / 2;
      anchorTo(target);
      await $(A.jumpTo(m, tx(qx), ty(q.top)));
      st.leaving = true;
      await $(A.duck(m, tx(qx), ty(q.top)));
      hide();
    } else { // pas de destination à l'écran : il s'envole avec
      const [x, y] = feet();
      Mascot.pose(m, "balloon");
      await idle(500);
      st.leaving = true;
      await $(A.moveTo(m, tx(x), ty(-S * 3), 900 + (y + S * 3) * 5, "cubic-bezier(.4,0,.7,.9)", undefined, true));
      hide();
    }
    Mascot.pose(m, null); Mascot.carry(m, null);
  }
  // Le widget qui joue de la musique, s'il a la place d'y monter (sans rien
  // déplacer : appelé aussi pendant qu'il bouge).
  function stage() {
    const el = cfg.music && cfg.music();
    if (!el) return null;
    const cell = cfg.cell ? cfg.cell(el) : el, r = cell.getBoundingClientRect();
    return inside(r) && r.width > W * 1.8 && r.top >= headroom() && r.top < innerHeight - 10 && !covered(cell, r.left + r.width / 2, r.top + 4) ? el : null;
  }
  // Il monte sur le widget et danse tant que la musique joue (ms : une visite
  // seulement). Un autre style toutes les dix secondes, et à chaque morceau.
  async function danceOn(el, ms) {
    const L0 = ledgeOf(cfg.cell ? cfg.cell(el) : el);
    if (!L0) return;
    st.dancing = true;
    let last = "", track = el.dataset.track || "", asked = 0;
    const t0 = Date.now(), over = () => ms && Date.now() - t0 > ms;
    // Le widget se redessine de temps en temps : un court silence ne compte pas.
    const playing = async () => { for (let i = 0; i < 12; i++) { const e = cfg.music(); if (e) return e; await idle(250); } return null; };
    try {
      if (!(await reach(L0, rnd(L0.x1, L0.x2)))) return;
      m.classList.add("m-dj");
      while (!over()) {
        const now = await playing(), cur = now && spot();
        if (!cur || !same(cur, { el: cfg.cell ? cfg.cell(now) : now })) break; // fini, ou le widget n'est plus là
        // Plus personne depuis longtemps : le casque, tranquille.
        const calm = Date.now() - st.lastInput > 600000;
        last = calm ? "tunes" : "d-" + pick(Mascot.dances.filter((d) => "d-" + d !== last));
        Mascot.pose(m, last); refreshHit();
        const until = Date.now() + (calm ? 30000 : rnd(8000, 14000));
        let next = false;
        while (Date.now() < until && !over()) {
          await idle(150);
          if (cfg.tempo && !calm && Date.now() - asked > 1600) { asked = Date.now(); cfg.tempo(); }
          Mascot.beat(m);
          const e = cfg.music();
          if (!e) break;
          if ((e.dataset.track || "") !== track) { track = e.dataset.track || ""; next = true; break; }
        }
        Mascot.pose(m, null);
        await $(sleep(180));
        if (next) await $(A.step(m, pick(["spin", "tada", "flip"]))); // nouveau morceau
        else if (!calm && cfg.music() && Math.random() < 0.35) {
          const c = spot();
          if (c && c.x2 - c.x1 > W * 3) { await $(A.gait(m, pick(["moon", "skate", "tiptoe"]), rnd(c.x1, c.x2) - feet()[0])); await $(A.rest(m)); }
        }
      }
      m.classList.remove("m-dj");
      await $(A.limbs(m, false));
      if (!cfg.music() && spot()) await $(A.step(m, "puzzled")); // plus de son ?
    } finally { st.dancing = false; m.classList.remove("m-dj"); }
  }
  async function onMusic(el, ms) {
    await danceOn(el, ms);
    if (ms) { if (st.shown) await leave(null); } else await settle(await ground());
  }
  async function onLive(el) {
    const L = ledgeOf(cfg.cell ? cfg.cell(el) : el);
    if (!fits(L)) return settle(await ground());
    await reach(L, rnd(L.x1, L.x2));
    await $(A.step(m, "startle"));
    const r = el.getBoundingClientRect();
    await $(A.step(m, r.left + r.width / 2 < feet()[0] ? "left" : "right"));
    await idle(400);
    await settle(await ground());
  }
  // Clic sur lui : un geste ; quatre clics d'affilée, il boude et se cache.
  async function onClick() {
    await ground();
    const now = Date.now();
    st.clicks = st.clicks.filter((t) => now - t < 3000).concat(now);
    if (st.clicks.length >= 4) {
      st.clicks = [];
      await $(A.step(m, "sulk"));
      const [x, y] = feet();
      await $(A.duck(m, tx(x), ty(y)));
      await idle(4000);
      await settle(await ground());
      return;
    }
    await $(A.step(m, pick(["wave", "wink", "hop", "happy", "stomp", "dance", "laugh", "laugh", "flip", "spin", "salute", "tada", "sneeze"])));
    await idle(stage() ? 300 : 2600);
    await settle(await ground());
  }
  // Le pointeur s'approche alors qu'il est sur quelque chose de cliquable : il
  // saute plus loin sur le même rebord, ou se baisse derrière un instant.
  async function dodge(px) {
    const L = await ground();
    if (!L) return settle(null);
    const [x, y] = feet(), to = px < x ? Math.min(L.x2, x + W * 3.5) : Math.max(L.x1, x - W * 3.5);
    if (Math.abs(to - x) > W * 1.5) {
      await $(A.jumpTo(m, tx(to), ty(L.y), { ms: 420 }));
      await $(A.rest(m)); refreshHit(); await idle(1500);
    } else {
      await $(A.duck(m, tx(x), ty(y)));
      do await idle(1800); while (Math.abs(st.px - x) < S * 2 && Math.abs(st.py - y) < S * 2 && Date.now() - st.lastInput < 20000);
    }
    await settle(await ground());
  }

  // ------------------------------------------------------------ attraper, lancer
  // Le doigt (ou le pointeur) est suivi sur toute la fenêtre, pas seulement sur
  // la mascotte : tenu par les mains, il est au-dessus de son corps, et Safari
  // sur iPad n'envoyait plus la fin du geste à la mascotte (restée figée,
  // « tenue » pour toujours). Toute fin possible relâche : doigt levé, geste
  // annulé par le système, fenêtre quittée.
  let drag = null;
  const DRAG_OPT = { capture: true, passive: true };
  function grab(e) {
    if (!st.shown || e.button > 0 || drag) return;
    e.preventDefault();
    try { m.setPointerCapture(e.pointerId); } catch (_) {}
    const [fx, fy] = feet();
    drag = { id: e.pointerId, x0: e.clientX, y0: e.clientY, dx: fx - e.clientX, dy: fy - e.clientY, moved: false, hist: [], turns: 0, lastVx: 0 };
    addEventListener("pointermove", dragMove, DRAG_OPT);
    addEventListener("pointerup", dragEnd, DRAG_OPT);
    addEventListener("pointercancel", dragEnd, DRAG_OPT);
    addEventListener("touchend", touchEnd, DRAG_OPT);
    addEventListener("touchcancel", touchEnd, DRAG_OPT);
    addEventListener("blur", dragAbort);
    document.addEventListener("visibilitychange", dragAbort);
  }
  // Plus aucun doigt sur l'écran : le geste est fini, quoi qu'en dise le pointeur.
  function touchEnd(e) { if (drag && (!e.touches || !e.touches.length)) dragEnd({ pointerId: drag.id, type: e.type === "touchend" ? "pointerup" : "pointercancel", synthetic: true }); }
  function dragAbort() { if (drag) dragEnd({ pointerId: drag.id, type: "pointercancel", synthetic: true }); }
  // Le doigt glisse sur la mascotte : la page ne défile pas (ancien Safari
  // sans touch-action) et pas de loupe ni de menu d'appui long.
  function noScroll(e) { if (st.shown && e.cancelable) e.preventDefault(); }
  function dragMove(e) {
    if (!drag || e.pointerId !== drag.id) return;
    if (!drag.moved && Math.hypot(e.clientX - drag.x0, e.clientY - drag.y0) < 5) return;
    if (!drag.moved) {
      anchorTo(null);
      drag.moved = true; st.dragging = true; m._held = true; m.style.clipPath = ""; m.style.opacity = "1";
      drag.release = new Promise((r) => (drag.done = r));
      const d = drag;
      Mascot.pose(m, null);
      m.dataset.v = "f"; m.className = "mascot m-on m-drag";
      // Tenu par les mains : le pointeur est entre ses mains levées.
      d.dx = 0; d.dy = 19.4 * C;
      interrupt(() => thrown(d));
    }
    m.classList.add("m-on", "m-drag");
    const t = performance.now();
    drag.hist.push([t, e.clientX, e.clientY]);
    drag.hist = drag.hist.filter((h) => t - h[0] < 110);
    if (drag.hist.length > 1) {
      const a = drag.hist[0], b = drag.hist[drag.hist.length - 1], vx = (b[1] - a[1]) / Math.max(1, b[0] - a[0]);
      if (Math.abs(vx) > 0.4 && Math.sign(vx) !== Math.sign(drag.lastVx) && drag.lastVx) drag.turns++;
      if (Math.abs(vx) > 0.4) drag.lastVx = vx;
    }
    at(e.clientX + drag.dx, e.clientY + drag.dy);
  }
  function dragEnd(e) {
    if (!drag || e.pointerId !== drag.id) return;
    removeEventListener("pointermove", dragMove, DRAG_OPT);
    removeEventListener("pointerup", dragEnd, DRAG_OPT);
    removeEventListener("pointercancel", dragEnd, DRAG_OPT);
    removeEventListener("touchend", touchEnd, DRAG_OPT);
    removeEventListener("touchcancel", touchEnd, DRAG_OPT);
    removeEventListener("blur", dragAbort);
    document.removeEventListener("visibilitychange", dragAbort);
    try { m.releasePointerCapture(drag.id); } catch (_) {}
    const d = drag; drag = null;
    if (!d.moved) { if (e.type === "pointerup" && st.shown) interrupt(onClick); return; }
    const h = d.hist, a = h[0], b = h[h.length - 1];
    d.vx = h.length > 1 ? ((b[1] - a[1]) / Math.max(16, b[0] - a[0])) * 1000 : 0;
    d.vy = h.length > 1 ? ((b[2] - a[2]) / Math.max(16, b[0] - a[0])) * 1000 : 0;
    d.done();
  }
  async function thrown(d) {
    await d.release;
    st.dragging = false; m._held = false;
    m.classList.remove("m-drag");
    m.classList.add("m-fall");
    const list = ledges(), fl = floorY(), g = 2600;
    let [x, y] = feet(), vx = clamp(d.vx, -2600, 2600), vy = clamp(d.vy, -2600, 2600);
    let t0 = performance.now(), landed = null, impact = 0;
    await new Promise((done) => {
      const f = (now) => {
        const dt = Math.min(0.033, (now - t0) / 1000); t0 = now;
        if (document.hidden) { y = fl; landed = { x1: W, x2: innerWidth - W, y: fl, el: null, floor: true }; }
        const oy = y;
        vy += g * dt; x += vx * dt; y += vy * dt;
        if (x < W / 2) { x = W / 2; vx = -vx * 0.55; }
        if (x > innerWidth - W / 2) { x = innerWidth - W / 2; vx = -vx * 0.55; }
        if (y - H0 < 0 && vy < 0) { y = H0; vy = -vy * 0.4; }
        if (!landed && vy > 0) {
          for (const L of list) if (oy <= L.y && y >= L.y && x >= L.x1 - W / 2 && x <= L.x2 + W / 2) { landed = L; y = L.y; break; }
          if (!landed && y >= fl) { y = fl; landed = { x1: W, x2: innerWidth - W, y: fl, el: null, floor: true }; }
        }
        A.place(m, tx(x), ty(y));
        if (landed) { impact = vy; done(); } else A.frame(f);
      };
      A.frame(f);
    });
    m.classList.remove("m-fall");
    anchorTo(landed.el || null);
    if (impact > 1500 || d.turns >= 5) { await $(A.step(m, "splat")); await $(A.step(m, "dizzy")); }
    else { m.classList.add("m-land"); await $(sleep(260)); m.classList.remove("m-land"); await $(A.step(m, "nod")); }
    await A.limbs(m, false);
    refreshHit();
    await idle(800);
    await settle(await ground());
  }

  // ------------------------------------------------------------ calendrier
  const level = () => { const l = cfg && cfg.level ? cfg.level() : "some"; return l === "off" || l === "often" || l === "always" ? l : "some"; };
  const lively = () => level() === "often" || level() === "always";
  // « Ne dort jamais » : pas de sieste, même quand rien ne bouge depuis longtemps.
  const noSleep = () => !!(cfg && cfg.noSleep && cfg.noSleep());
  function canRoam() {
    return cfg && level() !== "off" && !Mascot.still() && !document.hidden && !st.busy && !(cfg.blocked && cfg.blocked()) &&
      Date.now() - st.lastKey > 5000 && !typing();
  }
  // Un champ de saisie a le focus (sans sélecteur récent : Safari d'avant
  // iOS 15.4 ne connaît pas :focus-visible et l'erreur arrêtait tout).
  function typing() {
    const a = document.activeElement;
    return !!a && (a.isContentEditable || a.tagName === "TEXTAREA" || a.tagName === "SELECT" ||
      (a.tagName === "INPUT" && !/^(checkbox|radio|button|submit|range|color|file)$/.test(a.type)));
  }
  function schedule(ms) { clearTimeout(st.timer); st.timer = setTimeout(tick, ms); }
  const nextDelay = () => (level() === "always" ? rnd(2, 4) : lively() ? rnd(18, 40) : rnd(50, 110)) * 1000;
  function tick() {
    let wait = level() === "always" ? 3000 : 8000;
    try {
      if (canRoam()) { const fn = level() === "always" ? () => resident() : anyRoam(); if (fn) run(fn); wait = nextDelay(); }
    } catch (e) { console.warn("mascotte :", e); }
    schedule(wait);
  }
  // Ce qui tourne sur le PC, d'où que ce soit lancé : sa silhouette près du nom
  // de l'appli court sur place. Et le cap de lancements à fêter.
  async function ask() {
    if (!cfg || !cfg.status || document.hidden || Mascot.still() || level() === "off") return;
    let s;
    try { s = await cfg.status(); } catch (_) { return; }
    if (!s) return;
    const busy = s.running > 0;
    if (busy !== st.brandBusy) {
      st.brandBusy = busy;
      watchers.forEach((w) => { if (!w.isConnected || w._busy) return; Mascot.pose(w, busy ? "run" : null); if (!busy) Mascot.play(w, "phew"); });
    }
    if (s.celebrate && st.party !== s.celebrate && canRoam() && ledges().length) { st.party = s.celebrate; run(() => party(s.celebrate)); }
  }
  // À sa place, il vit un peu : un regard, un clin d'œil, un bâillement le soir.
  function fidget() {
    if (Date.now() < st.fidget || document.hidden || !cfg || level() === "off") return;
    st.fidget = Date.now() + (lively() ? rnd(15000, 40000) : rnd(35000, 90000));
    watchers.forEach((w) => {
      if (!w.isConnected || w.classList.contains("m-away") || w.dataset.pose) return;
      Mascot.wear(w, Mascot.outfit());
      Mascot.play(w, pick(night() ? ["yawn", "yawn", "glance"] : ["glance", "glance", "wink", "nod", "hop", "stretch", "spin", "sneeze"]));
    });
  }
  // Surveillance : sieste, musique, direct OBS.
  function watch() { try { ask(); fidget(); watchNow(); } catch (e) { console.warn("mascotte :", e); } }
  function watchNow() {
    if (!cfg) return;
    // Déjà là : il réagit au direct et à la musique, d'où il est.
    if (st.shown && (st.resident || st.dancing) && !st.pending && !st.dragging && !st.leaving) {
      const live = cfg.live && cfg.live();
      if (live && !st.live && !st.napping) { st.live = true; interrupt(() => onLive(live)); return; }
      st.live = !!live;
      const mu = !st.dancing && stage();
      if (mu) interrupt(() => onMusic(mu));
      return;
    }
    if (st.busy || !canRoam()) { if (cfg.live) st.live = !!cfg.live(); return; }
    // Passé à « Toujours » (ou revenu sur la page) : il arrive sans attendre.
    if (level() === "always") { run(() => resident()); return; }
    const idleMs = Date.now() - st.lastInput;
    if (!st.napDone && !noSleep() && !stage() && idleMs > (lively() ? 60000 : 100000)) { st.napDone = true; run(nap); return; }
    const live = cfg.live && cfg.live();
    if (live && !st.live) { st.live = true; run(() => onLive(live)); return; }
    st.live = !!live;
    // Souvent : toute la musique ; Parfois : un petit passage de temps en temps.
    const mu = stage();
    if (mu && Date.now() - st.lastVisit > (lively() ? 3000 : 15000) && (lively() || Date.now() - st.lastMusic > 150000)) {
      st.lastMusic = Date.now(); run(() => onMusic(mu, lively() ? 0 : 45000));
    }
  }

  // ------------------------------------------------------------ entrées de l'utilisateur
  let raf = 0;
  function onPointer(e) {
    st.lastInput = Date.now(); st.napDone = false;
    st.px = e.clientX; st.py = e.clientY;
    if (!raf) raf = requestAnimationFrame(() => {
      raf = 0;
      watchers.forEach((w) => (w.isConnected ? Mascot.look(w, st.px, st.py) : watchers.delete(w)));
      if (!st.shown || !m || st.dragging) return;
      Mascot.look(m, st.px, st.py);
      petted(st.px, st.py);
      if (!st.napping && m.style.opacity !== "0" && !st.leaving && m.style.pointerEvents === "none" && near(st.px, st.py, e.pointerType === "touch" ? 60 : 34) && !st.pending) interrupt(() => dodge(st.px));
    });
  }
  // Trois allers-retours sur lui en moins de deux secondes : une caresse.
  function petted(x, y) {
    const now = Date.now(), dx = x - st.rubX;
    if (Math.abs(dx) < 3) return;
    st.rubX = x;
    if (m.style.pointerEvents === "none" || st.napping || st.pending || !near(x, y, 4)) { st.rubs = []; return; }
    if (Math.sign(dx) !== st.rubDir) { st.rubDir = Math.sign(dx); st.rubs = st.rubs.filter((t) => now - t < 1800).concat(now); }
    if (st.rubs.length >= 4 && now - st.lastPet > 4000) { st.rubs = []; st.lastPet = now; interrupt(onPet); }
  }
  function onTouch(e) {
    st.lastInput = Date.now(); st.napDone = false;
    const t = e.touches && e.touches[0];
    if (!t || !st.shown || st.dragging || st.napping || !m) return;
    if (m.style.opacity !== "0" && !st.leaving && m.style.pointerEvents === "none" && near(t.clientX, t.clientY, 60) && !st.pending) interrupt(() => dodge(t.clientX));
  }
  function onKey() {
    st.lastInput = Date.now(); st.lastKey = Date.now(); st.napDone = false;
    if (st.shown && !st.napping && !st.dragging && !st.pending && !st.leaving && level() !== "always") interrupt(() => leave(null));
  }
  // Défilement : il reste sur son bloc. Fenêtre redimensionnée : il se remet
  // d'aplomb (la seule hauteur, sur un téléphone, ne change que le sol).
  function onScroll() { if (st.shown && !followRaf) { followRaf = 1; A.frame(follow); } }
  let shiftT = 0, wide = innerWidth;
  function onShift() {
    clearTimeout(shiftT);
    shiftT = setTimeout(() => {
      const same = wide === innerWidth; wide = innerWidth;
      if (st.shown && !st.dragging && !st.pending && !st.leaving && !st.napping && !(same && st.curEl)) interrupt(async () => settle(await ground()));
    }, 300);
  }

  function start(c) {
    if (cfg) return;
    cfg = c || {};
    addEventListener("pointermove", onPointer, { passive: true });
    addEventListener("pointerdown", onPointer, { passive: true, capture: true });
    addEventListener("touchstart", onTouch, { passive: true, capture: true });
    addEventListener("keydown", onKey, true);
    addEventListener("scroll", onScroll, { passive: true, capture: true });
    addEventListener("resize", onShift);
    setInterval(watch, 3000);
    schedule((level() === "always" ? rnd(1.5, 3) : lively() ? rnd(5, 10) : rnd(10, 20)) * 1000);
  }
  function event(type, d) {
    d = d || {};
    if (!cfg || level() === "off" || Mascot.still() || document.hidden || st.dragging || (cfg.blocked && cfg.blocked())) return;
    const often = lively(), now = Date.now();
    const fn = type === "busy" && d.el && d.running ? () => onBusy(d.el, d.running) : type === "run" && d.el ? () => onRun(d.el, d.ok !== false) : type === "error" ? onError : type === "send" ? () => courier("send") : type === "clip" ? () => courier("clip") : null;
    if (!fn) return;
    // Déjà là : il réagit toujours. Sinon, de temps en temps seulement.
    if (st.shown && !st.napping) { interrupt(fn); return; }
    if (st.busy) return;
    const chance = type === "send" || type === "clip" ? (often ? 1 : 0.7) : d.ok === false || type === "error" ? (often ? 0.9 : 0.6) : often ? 0.7 : 0.35;
    if (now - st.lastEvent < (often ? 8000 : 25000) || Math.random() > chance) return;
    st.lastEvent = now;
    run(fn);
  }
  // Une balade tout de suite ; kind (facultatif) en choisit une précise :
  // visit, wall, bar, nap, flag, send, clip, party, dance.
  function now(kind) {
    if (!cfg || Mascot.still()) return;
    if (st.shown && kind === undefined) { interrupt(async () => { await doOne(false); await settle(await ground()); }); return; }
    const list = ledges(), w = wallWay(), b = barWay(), mu = stage();
    const fn = kind === "visit" && list.length ? () => visit(choose(list)) : kind === "wall" && w ? () => wallTrip(w) :
      kind === "bar" && b ? () => barTrip(b) : kind === "nap" ? nap : kind === "flag" ? flag : kind === "party" && list.length ? () => party(100) :
      kind === "dance" && mu ? () => onMusic(mu) : kind === "send" || kind === "clip" ? () => courier(kind) : anyRoam();
    if (fn) interrupt(fn);
  }
  // La page a changé (onglet, page de touches) : vérifier tout de suite sa place.
  function moved() { if (st.shown && !st.pending) { strikes = 1; placement(); } }

  window.MascotRoam = { start, event, now, moved, watch: (w) => { if (w) { watchers.add(w); Mascot.wear(w, Mascot.outfit()); } } };
})();
