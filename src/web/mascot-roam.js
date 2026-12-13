// Declic se balade dans l'appli (PC et téléphone) : il marche sur le haut des
// touches et des cartes, saute de l'une à l'autre, grimpe le long d'un mur,
// fait des tractions sous une barre, s'assoit les jambes dans le vide, fait la
// sieste quand personne ne touche à rien, et réagit à ce qui se passe (touche
// lancée, erreur, fichier envoyé, musique, direct OBS).
//
// Il ne gêne jamais : il passe dans une couche que les clics traversent ;
// au-dessus de quelque chose de cliquable, il devient lui aussi « transparent »
// aux clics et s'écarte si le pointeur ou le doigt approche. Il part quand on
// tape au clavier, fait défiler ou redimensionne, et ne vient pas pendant une
// modification, un glisser-déposer ou une boîte de dialogue.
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
//     music: () => élément | null,             // un widget qui joue de la musique
//     live: () => élément | null,              // le bouton « Direct » allumé d'OBS
//     cell: (el) => élément,                   // la case qui contient un élément
//   });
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
  const st = { busy: false, abort: false, pending: null, shown: false, dragging: false, napping: false, napDone: false,
    lastInput: Date.now(), lastKey: 0, lastVisit: 0, lastEvent: 0, lastMusic: 0, live: false, clicks: [], timer: 0, px: -1, py: -1,
    curEl: null, anchor: null, ox: 0, oy: 0 };
  const watchers = new Set();

  // ------------------------------------------------------------ géométrie
  let S = 30, W = 19, H0 = 29, C = 1.9;
  function measure() {
    S = Math.round(cfg.size() || 30);
    C = S / 15.8; W = Math.round(S * 9.8 / 15.8); H0 = S * 15.4 / 15.8;
    if (m && Math.abs(m._cell - C) > 0.01) Mascot.size(m, S);
  }
  // Les pieds en (x, y) : position de l'élément (translation).
  const tx = (x) => x - W / 2, ty = (y) => y - H0;
  const feet = () => [m._x + W / 2, m._y + H0];
  const at = (x, y, op) => A.place(m, tx(x), ty(y), op);
  const go = (x, y, ms, ease, op) => A.moveTo(m, tx(x), ty(y), ms, ease, op);
  function check() { if (st.abort) throw ABORT; }
  const $ = async (p) => { await p; check(); };
  async function idle(ms) { const t = Date.now(); while (Date.now() - t < ms) { await sleep(110); check(); } }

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
      if (r.width < W * 1.8 || r.top < 30 || r.top > innerHeight - 14 || r.left < -1 || r.right > innerWidth + 1) continue;
      if (covered(el, r.left + r.width / 2, r.top + 4)) continue;
      out.push({ x1: r.left + W / 2 + 3, x2: r.right - W / 2 - 3, y: r.top, el });
    }
    return out;
  }
  function ledgeOf(el) {
    if (!el) return null;
    rebase();
    const r = el.getBoundingClientRect();
    if (!r.width || r.top < 20 || r.top > innerHeight - 10) return null;
    return { x1: r.left + W / 2 + 3, x2: Math.max(r.left + W / 2 + 3, r.right - W / 2 - 3), y: r.top, el };
  }
  const floorY = () => Math.min(innerHeight - 2, cfg.floor ? cfg.floor() : innerHeight - 2);
  // Le rebord le plus proche sous un point (pour atterrir).
  function below(x, y, list) {
    let best = null;
    for (const L of list) if (x >= L.x1 - W / 2 && x <= L.x2 + W / 2 && L.y >= y - 2 && (!best || L.y < best.y)) best = L;
    return best;
  }
  function neighbor(cur, list) {
    const near = list.filter((L) => L !== cur && L.y > cur.y - S * 1.7 && L.y < cur.y + S * 2.2 &&
      (Math.abs(L.x1 - cur.x2) < W * 5 || Math.abs(cur.x1 - L.x2) < W * 5));
    return near.length ? pick(near) : null;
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
    layer.style.transform = "";
    if (st.curEl) st.anchor = st.curEl.getBoundingClientRect();
  }
  function anchorTo(el) { rebase(); st.curEl = el || null; st.anchor = el ? el.getBoundingClientRect() : null; }
  let followRaf = 0;
  function follow() {
    followRaf = 0;
    if (!st.shown || !st.anchor || !st.curEl || st.dragging || !st.curEl.isConnected) return;
    const r = st.curEl.getBoundingClientRect();
    st.ox = r.left - st.anchor.left; st.oy = r.top - st.anchor.top;
    layer.style.transform = st.ox || st.oy ? "translate(" + st.ox + "px," + st.oy + "px)" : "";
    // Son bloc est sorti de l'écran : il s'en va (ou change de bloc en « Toujours »).
    if ((r.bottom < 0 || r.top > innerHeight) && !st.pending) relocate();
  }
  // Surveillance pendant qu'il est là : bloc caché (changement d'onglet), retiré
  // de la page ou sorti de l'écran, mascotte hors de l'écran, page devenue
  // indisponible (feuille ouverte, modification) : il s'en va ou change de bloc.
  let guard = 0, strikes = 0;
  function lost() {
    if (cfg.blocked && cfg.blocked()) return "blocked";
    const fx = m._x + W / 2 + st.ox, fy = m._y + H0 + st.oy;
    if (fx < -W || fx > innerWidth + W) return "out";
    if (st.curEl) {
      const r = st.curEl.getBoundingClientRect();
      if (!st.curEl.isConnected || !r.width || !r.height || r.bottom < 0 || r.top > innerHeight) return "gone";
      // Son bloc passe sous autre chose (fenêtre, aperçu, barre du haut).
      if (r.top > 0 && covered(st.curEl, r.left + r.width / 2, r.top + 4)) return "gone";
    } else if (fy < -H0 || fy > innerHeight + H0 * 2) return "out";
    return "";
  }
  function placement() {
    if (!st.shown || st.dragging || st.pending || !m) { strikes = 0; return; }
    const why = lost();
    if (!why) { strikes = 0; return; }
    if (++strikes < 2) return;
    strikes = 0;
    if (why === "blocked") interrupt(async () => {}); else relocate();
  }
  function relocate() {
    if (st.pending) return;
    interrupt(level() === "always" ? () => resident("drop") : async () => {});
  }
  function refreshHit() { if (m && st.shown && !st.dragging) m.style.pointerEvents = overClickable() ? "none" : "auto"; }
  function near(x, y, d) { const r = m.getBoundingClientRect(); return x > r.left - d && x < r.right + d && y > r.top - d && y < r.bottom + d; }

  // ------------------------------------------------------------ apparition
  function ensure() {
    if (layer) return;
    const s = document.createElement("style");
    s.textContent = ".m-roam{position:fixed;top:0;left:0;right:0;bottom:0;pointer-events:none;z-index:70;overflow:hidden}" +
      ".m-roam[hidden]{display:none}.m-roam .mascot{position:absolute;left:0;top:0;touch-action:none;cursor:grab;will-change:transform;-webkit-touch-callout:none;-webkit-user-drag:none}" +
      ".m-roam .mascot.m-drag{cursor:grabbing}" +
      ".mascot.m-away{opacity:.18;filter:grayscale(.7);transition:opacity .35s,filter .35s}";
    document.head.append(s);
    layer = document.createElement("div");
    layer.className = "m-roam";
    layer.hidden = true;
    layer.setAttribute("aria-hidden", "true");
    m = Mascot.create({ size: S, playful: false });
    m.style.opacity = "0";
    layer.append(m);
    document.body.append(layer);
    m.addEventListener("pointerdown", grab);
    m.addEventListener("touchstart", noScroll, { passive: false });
    m.addEventListener("touchmove", noScroll, { passive: false });
    m.addEventListener("contextmenu", (e) => e.preventDefault());
  }
  function reset() {
    Mascot.pose(m, null); Mascot.carry(m, null); Mascot.look(m, null);
    m.className = "mascot"; m.dataset.v = "f";
    Mascot.mood(m, "idle");
    const h = new Date().getHours();
    Mascot.wear(m, h >= 22 || h < 6 ? "cap" : null);
  }
  function hide() {
    if (st.shown) away(false);
    clearInterval(guard); guard = 0; strikes = 0;
    st.shown = false; st.napping = false; st.resident = false;
    st.ox = st.oy = 0; st.anchor = null; st.curEl = null;
    if (layer) layer.style.transform = "";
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
        if (fn && !st.dragging) { Mascot.pose(m, null); m.className = "mascot"; m.dataset.v = "f"; }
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
    st.shown = true; refreshHit();
    if (!guard) guard = setInterval(placement, 700);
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

  // ------------------------------------------------------------ entrées, sorties
  async function enter(L, x, how) {
    anchorTo(L.el);
    how = how || (Math.random() < 0.6 ? "hoist" : "drop");
    if (how === "drop") {
      at(x, -S * 1.6, 1); show();
      await $(A.drop(m, tx(x), ty(L.y), ty(-S * 0.4)));
    } else {
      show();
      await $(A.hoist(m, tx(x), ty(L.y), true));
    }
    refreshHit();
  }
  async function leave(L) {
    if (L && L.el) L = ledgeOf(L.el) || L;
    const [x, y] = feet();
    const how = pick(L ? ["fall", "vanish", "down"] : ["vanish"]);
    if (how === "fall" && L) {
      const end = x - L.x1 < L.x2 - x ? L.x1 - W * 0.9 : L.x2 + W * 0.9;
      await $(A.walkBy(m, end - x, false));
      m.classList.add("m-fall");
      await $(go(end, y + S * 6, 520, "cubic-bezier(.5,0,1,1)", 0));
    } else if (how === "down" && L) {
      m.dataset.v = "f"; m.classList.add("m-on", "m-reach");
      await $(sleep(260));
      await $(go(x, y + S * 1.2, 620, "cubic-bezier(.4,0,.6,1)", 0));
    } else {
      await $(A.step(m, pick(["wave", "hop", "wink"])));
      await $(go(x, y - S * 0.3, 260, "ease-out", 0));
    }
  }
  // Une petite pause assise (avec tasse le lundi matin, yo-yo de temps en temps).
  async function sitAWhile(L, long) {
    const d = new Date();
    const p = d.getDay() === 1 && d.getHours() >= 6 && d.getHours() < 12 && Math.random() < 0.7 ? "mug" : Math.random() < 0.12 ? "yoyo" : "sit";
    // Assis, les fesses posées pile sur le haut du bloc (le corps s'arrête à
    // la ligne des pieds), les jambes dans le vide devant.
    Mascot.pose(m, p);
    refreshHit();
    await idle(long || rnd(2600, 5200));
    Mascot.pose(m, null);
    await $(sleep(200));
  }
  async function lookAround() {
    for (const v of ["L", "R", "f"]) { m.dataset.v = v; await idle(rnd(380, 700)); }
  }

  // ------------------------------------------------------------ balades
  async function visit(L, o) {
    o = o || {};
    let cur = L, x = rnd(L.x1, L.x2), hops = 0;
    await enter(L, x, o.how);
    const fri = new Date().getDay() === 5 && new Date().getHours() >= 16;
    const n = o.acts || 2 + Math.floor(Math.random() * 3);
    for (let i = 0; i < n; i++) {
      const r = Math.random();
      cur = ledgeOf(cur.el) || cur;
      x = feet()[0];
      if (r < 0.3) {
        const nx = rnd(cur.x1, cur.x2);
        if (Math.abs(nx - x) > W) { await $(A.walkBy(m, nx - x, Math.random() < 0.3)); await $(A.rest(m)); x = nx; }
      } else if (r < 0.5 && hops < 2) {
        const N = neighbor(cur, ledges());
        if (N) { anchorTo(N.el); const nx = clamp(x < N.x1 ? N.x1 + W : x > N.x2 ? N.x2 - W : x, N.x1, N.x2); await $(A.jumpTo(m, tx(nx), ty(N.y))); await $(A.rest(m)); x = nx; cur = N; hops++; refreshHit(); }
      } else if (r < 0.72) {
        await $(A.step(m, pick(fri ? ["dance", "hop", "wave", "happy"] : ["wave", "wink", "hop", "stretch", "nod", "up"])));
      } else if (r < 0.9) {
        await sitAWhile(cur);
      } else {
        await lookAround();
      }
      await idle(rnd(250, 800));
      refreshHit();
    }
    await leave(cur);
  }
  async function climbWall(w) {
    anchorTo(null);
    const fl = floorY(), dir = w.side === "L" ? 1 : -1;
    const wx = w.x + dir * (W / 2 + 1), start = wx + dir * W * 4;
    at(start, fl, 0); show();
    m.style.transition = "opacity .3s"; m.style.opacity = "1";
    await $(A.walkBy(m, wx - start, false));
    await $(A.climbBy(m, w.side, clamp(rnd(0.25, 0.5) * (fl - 90), S, 420)));
    await $(A.rest(m));
    await $(A.step(m, "wave"));
    await $(A.walkBy(m, dir * W * 3, false));
    await $(go(feet()[0], fl, 250, "ease", 0));
  }
  async function hangBar(el) {
    const r = el.getBoundingClientRect();
    if (r.width < W * 3 || r.bottom < 10 || r.bottom > innerHeight - S * 2) return;
    anchorTo(el);
    const x = rnd(r.left + W * 1.5, r.right - W * 1.5), fy = r.bottom + 19.4 * C;
    at(x, fy, 0); show();
    m.dataset.v = "f"; m.classList.add("m-on", "m-reach");
    m.style.transition = "opacity .3s"; m.style.opacity = "1";
    await $(sleep(420));
    await $(A.hangOn(m, { hanging: true }));
    await idle(500);
    m.classList.remove("m-reach");
    const list = ledges(), [x2, fy2] = feet();
    const L = below(x2, fy2, list);
    if (L && L.y - fy2 < S * 8) {
      anchorTo(L.el);
      m.classList.add("m-fall");
      await $(go(x2, L.y, 240 + Math.sqrt(Math.max(0, L.y - fy2)) * 22, "cubic-bezier(.5,0,1,1)"));
      m.classList.remove("m-fall");
      await $(A.step(m, "splat"));
      refreshHit();
      await idle(400);
      await leave(L);
    } else {
      m.classList.add("m-fall");
      await $(go(x2, fy2 + S * 6, 520, "cubic-bezier(.5,0,1,1)", 0));
    }
  }
  async function resident(how) {
    const list = ledges();
    if (!list.length) { await $(sleep(1500)); return; }
    let cur = pick(list), hops = 0;
    await enter(cur, rnd(cur.x1, cur.x2), how);
    st.resident = true;
    for (;;) {
      cur = ledgeOf(cur.el) || cur;
      if (level() !== "always" || Mascot.still()) { await leave(cur); return; }
      const x = feet()[0], r = Math.random();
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
      } else if (r < 0.3) await sitAWhile(cur, rnd(6000, 15000));
      else if (r < 0.5) {
        const nx = rnd(cur.x1, cur.x2);
        if (Math.abs(nx - x) > W) { await $(A.walkBy(m, nx - x, Math.random() < 0.3)); await $(A.rest(m)); }
      } else if (r < 0.65 || hops > 6) {
        const N = neighbor(cur, ledges());
        if (N) { anchorTo(N.el); const nx = clamp(x < N.x1 ? N.x1 + W : x > N.x2 ? N.x2 - W : x, N.x1, N.x2); await $(A.jumpTo(m, tx(nx), ty(N.y))); await $(A.rest(m)); cur = N; hops++; }
      } else if (r < 0.82) await $(A.step(m, pick(["wave", "wink", "hop", "stretch", "nod", "up", "happy"])));
      else await lookAround();
      refreshHit();
      await idle(rnd(2500, 8000));
    }
  }
  async function nap() {
    const list = ledges();
    if (!list.length) return;
    const L = pick(list);
    st.napping = true;
    try {
      await enter(L, rnd(L.x1, L.x2), "hoist");
      await $(A.step(m, "yawn"));
      Mascot.pose(m, "sit");
      await idle(1400);
      Mascot.pose(m, "nap");
      refreshHit();
      const since = st.lastInput;
      while (st.lastInput === since) await idle(400);
    } finally { st.napping = false; }
    // Réveil en sursaut, étirement, et il s'en va.
    Mascot.pose(m, null);
    await $(A.step(m, "startle"));
    await $(A.step(m, "stretch"));
    await leave(L);
  }
  async function flag() {
    const list = ledges();
    if (!list.length) return;
    const L = pick(list);
    await enter(L, rnd(L.x1, L.x2 - W));
    Mascot.pose(m, "flag");
    await idle(2600);
    Mascot.pose(m, null);
    await $(A.step(m, "happy"));
    await leave(L);
  }
  // Une balade au hasard parmi celles possibles sur cette page.
  function anyRoam() {
    const opts = [];
    const list = ledges();
    if (list.length) opts.push(...[1, 2, 3, 4].map(() => () => visit(pick(list))));
    const walls = (cfg.walls && cfg.walls()) || [];
    if (walls.length) opts.push(() => climbWall(pick(walls)));
    const bars = ((cfg.bars && cfg.bars()) || []).filter(Boolean);
    if (bars.length && list.length) opts.push(() => hangBar(pick(bars)));
    if (list.length && Math.random() < 0.08) opts.push(flag);
    return opts.length ? pick(opts) : null;
  }

  // ------------------------------------------------------------ réactions
  async function toLedge(L, x) {
    anchorTo(L.el);
    if (st.shown) {
      const [fx, fy] = feet();
      if (Math.abs(fy - L.y) < 3 && fx >= L.x1 - 2 && fx <= L.x2 + 2) await $(A.walkBy(m, x - fx, true));
      else await $(A.jumpTo(m, tx(x), ty(L.y), { ms: 620 }));
      await $(A.rest(m));
    } else await enter(L, x, "drop");
    refreshHit();
  }
  async function onRun(el, ok) {
    const L = ledgeOf(cfg.cell ? cfg.cell(el) : el);
    if (!L) return;
    await toLedge(L, (L.x1 + L.x2) / 2);
    if (ok) { await $(A.step(m, "stomp")); await $(A.step(m, "happy")); }
    else await $(A.step(m, "puzzled"));
    await idle(500);
    await leave(L);
  }
  async function onError() {
    const t = cfg.toast && cfg.toast();
    await sleep(80);
    const L = t && !t.hidden ? ledgeOf(t) : null;
    if (!L) return;
    await toLedge(L, rnd(L.x1, L.x2));
    await $(A.step(m, "puzzled"));
    await idle(600);
    await leave(null);
  }
  // Coursier : un fichier (feuille) ou un presse-papier (il l'attrape d'abord).
  async function courier(what) {
    const target = cfg.courier && cfg.courier();
    const list = ledges();
    anchorTo(null);
    if (what === "clip" && list.length) {
      const L = pick(list);
      await enter(L, rnd(L.x1, L.x2), "hoist");
      await $(A.step(m, "catch"));
    }
    Mascot.carry(m, "sheet");
    const r = target && target.getBoundingClientRect();
    if (r && r.width) {
      const fl = floorY(), x0 = st.shown ? feet()[0] : innerWidth - W * 2;
      if (st.shown) await $(A.jumpTo(m, tx(x0), ty(fl), { ms: 520 }));
      else { at(x0, fl, 0); show(); m.style.transition = "opacity .3s"; m.style.opacity = "1"; }
      const tx0 = r.right + W;
      await $(A.walkBy(m, tx0 - x0, true));
      await $(A.jumpTo(m, tx(r.left + r.width / 2), ty(r.top + r.height * 0.7), { ms: 560 }));
      await $(go(r.left + r.width / 2, r.top + r.height * 0.7, 200, "ease", 0));
      return;
    }
    // Pas de destination à l'écran : il part par le haut.
    if (!st.shown) { if (!list.length) return; const L = pick(list); await enter(L, rnd(L.x1, L.x2), "hoist"); }
    await $(A.step(m, "hop"));
    const [x] = feet();
    await $(A.jumpTo(m, tx(x + rnd(-40, 40)), ty(-S * 2), { ms: 700, height: S * 2 }));
  }
  async function onMusic(el) {
    const L = ledgeOf(cfg.cell ? cfg.cell(el) : el);
    if (!L) return;
    await toLedge(L, rnd(L.x1, L.x2));
    for (let i = 0; i < 2; i++) await $(A.step(m, "dance"));
    await leave(L);
  }
  async function onLive(el) {
    const cell = cfg.cell ? cfg.cell(el) : el;
    const L = ledgeOf(cell);
    if (!L) return;
    await toLedge(L, rnd(L.x1, L.x2));
    await $(A.step(m, "startle"));
    const r = el.getBoundingClientRect();
    await $(A.step(m, r.left + r.width / 2 < feet()[0] ? "left" : "right"));
    await idle(400);
    await leave(L);
  }
  // Clic sur lui : un geste ; quatre clics d'affilée, il boude.
  async function onClick() {
    const now = Date.now();
    st.clicks = st.clicks.filter((t) => now - t < 3000).concat(now);
    if (st.clicks.length >= 4) { st.clicks = []; await $(A.step(m, "sulk")); await idle(300); await leave(null); return; }
    await $(A.step(m, pick(["wave", "wink", "hop", "happy", "stomp", "dance"])));
    await idle(2600);
    const list = ledges(), [x, y] = feet();
    await leave(below(x, y - 3, list));
  }
  // Le pointeur s'approche alors qu'il est sur quelque chose de cliquable :
  // il saute plus loin sur le même rebord, ou s'en va.
  async function dodge(px) {
    const list = ledges(), [x, y] = feet();
    const L = below(x, y - 3, list);
    if (L) {
      const away = px < x ? Math.min(L.x2, x + W * 3.5) : Math.max(L.x1, x - W * 3.5);
      if (Math.abs(away - x) > W * 1.5) { await $(A.jumpTo(m, tx(away), ty(L.y), { ms: 420 })); await $(A.rest(m)); refreshHit(); await idle(1500); await leave(L); return; }
    }
    await $(go(x, y - S * 0.3, 220, "ease-out", 0));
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
      drag.moved = true; st.dragging = true; m._held = true;
      drag.release = new Promise((r) => (drag.done = r));
      const d = drag;
      Mascot.pose(m, null);
      m.dataset.v = "f"; m.className = "mascot m-on m-drag";
      // Tenu par les mains : le pointeur est entre ses mains levées.
      d.dx = 0; d.dy = 19.4 * C;
      interrupt(() => thrown(d));
    }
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
        if (document.hidden) { y = fl; landed = { x1: W, x2: innerWidth - W, y: fl, floor: true }; }
        const oy = y;
        vy += g * dt; x += vx * dt; y += vy * dt;
        if (x < W / 2) { x = W / 2; vx = -vx * 0.55; }
        if (x > innerWidth - W / 2) { x = innerWidth - W / 2; vx = -vx * 0.55; }
        if (y - H0 < 0 && vy < 0) { y = H0; vy = -vy * 0.4; }
        if (!landed && vy > 0) {
          for (const L of list) if (oy <= L.y && y >= L.y && x >= L.x1 - W / 2 && x <= L.x2 + W / 2) { landed = L; y = L.y; break; }
          if (!landed && y >= fl) { y = fl; landed = { x1: W, x2: innerWidth - W, y: fl, floor: true }; }
        }
        A.place(m, tx(x), ty(y));
        if (landed) { impact = vy; done(); } else A.frame(f);
      };
      A.frame(f);
    });
    m.classList.remove("m-fall");
    if (landed.el) anchorTo(landed.el);
    if (impact > 1500 || d.turns >= 5) { await $(A.step(m, "splat")); await $(A.step(m, "dizzy")); }
    else { m.classList.add("m-land"); await $(sleep(260)); m.classList.remove("m-land"); await $(A.step(m, "nod")); }
    await A.limbs(m, false);
    refreshHit();
    await idle(800);
    await leave(landed.floor ? null : landed);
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
  // Surveillance : sieste, musique, direct OBS.
  function watch() { try { watchNow(); } catch (e) { console.warn("mascotte :", e); } }
  function watchNow() {
    // « Toujours » : déjà là, il réagit au direct et à la musique sur place.
    if (cfg && st.resident && st.shown && !st.pending && !st.napping && !st.dragging) {
      const live = cfg.live && cfg.live();
      if (live && !st.live) { st.live = true; interrupt(() => onLive(live)); return; }
      st.live = !!live;
      const mu = cfg.music && cfg.music();
      if (mu && Date.now() - st.lastMusic > 60000) { st.lastMusic = Date.now(); interrupt(() => onMusic(mu)); }
      return;
    }
    if (!cfg || st.busy || !canRoam()) { if (cfg && cfg.live) st.live = !!cfg.live(); return; }
    // Passé à « Toujours » (ou revenu sur la page) : il arrive sans attendre.
    if (level() === "always") { run(() => resident()); return; }
    const idleMs = Date.now() - st.lastInput;
    if (!st.napDone && !noSleep() && idleMs > (lively() ? 60000 : 100000)) { st.napDone = true; run(nap); return; }
    const live = cfg.live && cfg.live();
    if (live && !st.live) { st.live = true; run(() => onLive(live)); return; }
    st.live = !!live;
    const mu = cfg.music && cfg.music();
    if (mu && Date.now() - st.lastMusic > (lively() ? 60000 : 150000) && Date.now() - st.lastVisit > 15000) {
      st.lastMusic = Date.now(); run(() => onMusic(mu));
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
      if (!st.napping && m.style.pointerEvents === "none" && near(st.px, st.py, e.pointerType === "touch" ? 60 : 34) && !st.pending) interrupt(() => dodge(st.px));
    });
  }
  function onTouch(e) {
    st.lastInput = Date.now(); st.napDone = false;
    const t = e.touches && e.touches[0];
    if (!t || !st.shown || st.dragging || st.napping || !m) return;
    if (m.style.pointerEvents === "none" && near(t.clientX, t.clientY, 60) && !st.pending) interrupt(() => dodge(t.clientX));
  }
  function onKey() {
    st.lastInput = Date.now(); st.lastKey = Date.now(); st.napDone = false;
    if (st.shown && !st.napping && !st.dragging && !st.pending && level() !== "always") interrupt(() => leave(null));
  }
  // Défilement : il reste sur son bloc. Fenêtre redimensionnée : il s'en va.
  function onScroll() { if (st.shown && !followRaf) { followRaf = 1; A.frame(follow); } }
  function onShift() { if (st.shown && !st.dragging && !st.pending) interrupt(() => leave(null)); }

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
    const fn = type === "run" && d.el ? () => onRun(d.el, d.ok !== false) : type === "error" ? onError : type === "send" ? () => courier("send") : type === "clip" ? () => courier("clip") : null;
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
  // visit, wall, bar, nap, flag, send, clip.
  function now(kind) {
    if (!cfg || Mascot.still()) return;
    const list = ledges(), walls = (cfg.walls && cfg.walls()) || [], bars = ((cfg.bars && cfg.bars()) || []).filter(Boolean);
    const fn = kind === "visit" && list.length ? () => visit(pick(list)) : kind === "wall" && walls.length ? () => climbWall(pick(walls)) :
      kind === "bar" && bars.length ? () => hangBar(pick(bars)) : kind === "nap" ? nap : kind === "flag" ? flag :
      kind === "send" || kind === "clip" ? () => courier(kind) : anyRoam();
    if (fn) interrupt(fn);
  }
  // La page a changé (onglet, page de touches) : vérifier tout de suite sa place.
  function moved() { if (st.shown && !st.pending) { strikes = 1; placement(); } }

  window.MascotRoam = { start, event, now, moved, watch: (w) => { if (w) watchers.add(w); } };
})();
