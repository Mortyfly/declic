// Déclic, la mascotte : un curseur en triangle, en pixels. Au repos, c'est
// un pur curseur ; le temps d'un geste, lui poussent deux pattes et deux bras
// fins en arc de cercle (bras extensibles pour pointer en haut, grimper, faire
// des tractions). Vue de face, profil droit et profil gauche.
//
// Même dessin que les icônes de l'appli (tools/mascot/icons.go, grille FRONT
// à garder en accord).
//
// Utilisation (PC, téléphone, petites fenêtres) :
//   const m = Mascot.create({ size: 48 });        // élément <span>, size = hauteur du corps
//   Mascot.play(m, "hop");     // un geste (voir MOVES : hop, wave, wink, yawn, dance…)
//   Mascot.walk(m, 60);        // marche de 60 px vers la droite ({ run: true } pour courir)
//   Mascot.climb(m, "R", 40);  // grimpe de 40 px contre un mur à droite, puis redescend
//   Mascot.hang(m);            // tractions à une barre juste au-dessus
//   Mascot.scene(m, ["walk:60", "right", "wave"]);   // enchaînement
//   Mascot.mood(m, "sleep");   // humeur durable : idle, think, sleep, happy
//   Mascot.pose(m, "sit");     // pose durable : sit, nap, phone, pad, type, mug, yoyo, flag
//   Mascot.wear(m, "cap");     // bonnet de nuit ; Mascot.carry(m, "sheet") : feuille sur la tête
//   Mascot.look(m, x, y);      // les yeux suivent un point de l'écran (null : droit devant)
// Chaque geste renvoie une promesse. Un geste demandé pendant un autre est
// ignoré. Rien ne bouge si le système demande moins d'animations, ou si la
// page porte l'attribut data-mascot-still (Réglages › Apparence).
// mascot-roam.js s'en sert pour les balades dans l'appli (Mascot.run et
// Mascot.act donnent accès aux mouvements de base).
(function () {
  "use strict";
  if (window.Mascot) return;

  // Vue de face : marches régulières (une case tous les trois rangs), pointe
  // d'un pixel comme un vrai curseur. e = œil.
  const FRONT = ["....#....", "....#....", "....#....", "...###...", "...###...", "...###...", "..#####..", "..#####..", "..#####..",
    ".#######.", ".#e###e#.", ".#e###e#.", "#########", "#########", "#########"];
  // Profil (regard vers la droite) : la tête d'un vrai curseur, dos droit,
  // pente devant, les deux yeux décalés vers l'avant.
  const PROF = ["#......", "#......", "##.....", "##.....", "###....", "###....", "####...", "####...", "#####..", "#####..",
    "##e#e#.", "##e#e#.", "#######", "#######", "#######"];

  // Cases → un seul tracé (plus léger que des centaines de rectangles).
  function cellsPath(g, test) {
    let d = "";
    g.forEach((row, y) => [...row].forEach((c, x) => { if (test(c, x)) d += "M" + x + " " + y + "h1.02v1.02h-1.02z"; }));
    return d;
  }
  // Œil gauche, œil droit.
  function eyes(g) {
    const xs = [];
    g.forEach((row) => [...row].forEach((c, x) => { if (c === "e") xs.push(x); }));
    const mid = (Math.min(...xs) + Math.max(...xs)) / 2;
    return [cellsPath(g, (c, x) => c === "e" && x < mid), cellsPath(g, (c, x) => c === "e" && x >= mid)];
  }
  // Fin d'un tracé « M0 0 q… » (pour y poser la main).
  function endOf(d) {
    let x = 0, y = 0;
    (d.replace(/^M0 0/, "").match(/q[^q]+/g) || []).forEach((p) => {
      const n = p.slice(1).trim().split(/[\s,]+|(?=-)/).filter(Boolean).map(Number);
      x += n[2]; y += n[3];
    });
    return [x, y];
  }
  const arc = (d) => '<path class="m-lo" d="' + d + '"/><path class="m-li" d="' + d + '"/>';
  const ripple = (x, y) => '<g class="m-rip" transform="translate(' + x + " " + y + ')"><circle r="1.5"/><circle r="1.5"/></g>';
  // Membre court : pousse depuis son attache (classe m-on).
  function limb(x, y, cls, d, hand, rip) {
    const [ex, ey] = endOf(d);
    return '<g transform="translate(' + x + " " + y + ')"><g class="m-grow"><g class="' + cls + '">' + arc(d) +
      (hand ? '<circle class="m-hand" r=".85" cx="' + ex + '" cy="' + ey + '"/>' : "") + (rip ? ripple(ex, ey) : "") + "</g></g></g>";
  }
  // Bras extensible : n'apparaît que pour un geste précis.
  function long(x, y, cls, d, rip, extra) {
    const [ex, ey] = endOf(d);
    return '<g transform="translate(' + x + " " + y + ')"><g class="m-lg ' + cls + '"><g class="m-lgi">' + arc(d) +
      (extra ? '<g transform="translate(' + ex + " " + ey + ')">' + extra + "</g>" : "") +
      '<circle class="m-hand" r=".9" cx="' + ex + '" cy="' + ey + '"/>' + (rip ? ripple(ex, ey) : "") + "</g></g></g>";
  }

  // Accessoires posés sur la pointe (x, y = la pointe, en cases de la vue).
  const onTip = (x, y) =>
    '<g class="m-cap" transform="translate(' + x + " " + y + ')"><path d="M-1.35 2.3H1.35Q1.3-.9 3.4-1.7Q.2-2.4-1.35 2.3Z"/><rect class="m-w" x="-1.6" y="1.7" width="3.2" height=".9" rx=".35"/><circle class="m-w" cx="3.5" cy="-1.8" r=".8"/></g>' +
    '<g class="m-sheet" transform="translate(' + x + " " + (y - 0.1) + ')"><g class="m-shi"><path class="m-w" d="M-2.6-3.4h4.1l1.1 1.1v3.3h-5.2z"/><path class="m-fold" d="M1.5-3.4v1.1h1.1"/><path class="m-line" d="M-1.8-1.6h3M-1.8-.5h3.4M-1.8 .5h2.2"/></g></g>';
  // Téléphone levé au bout du bras (réseau, signal qui clignote).
  const PHONE = '<g class="m-phone" transform="rotate(-12)"><rect x="-1.15" y="-3.6" width="2.3" height="3.9" rx=".45"/><rect class="m-scr" x="-.8" y="-3.15" width="1.6" height="2.7" rx=".15"/>' +
    '<path class="m-sig a" d="M1.6-4.6q1 1 0 2.2"/><path class="m-sig b" d="M2.5-5.4q1.8 1.8 0 3.8"/></g>';
  // Accessoires tenus devant (vue de face, en cases de la grille).
  const HELD =
    '<g class="m-pad"><path d="M.9 11.6h7.2q1.6 0 1.6 1.4q0 1.7-1.5 1.7q-.8 0-1.3-.8h-4.8q-.5.8-1.3.8q-1.5 0-1.5-1.7q0-1.4 1.6-1.4z"/><circle class="m-o" cx="6.6" cy="12.5" r=".42"/><circle class="m-o" cx="7.6" cy="13.1" r=".42"/><path class="m-w" d="M1.9 12.8h1.4M2.6 12.1v1.4"/></g>' +
    '<g class="m-keys"><rect x="-.6" y="12.3" width="10.2" height="2.1" rx=".4"/><path class="m-k" d="M.2 12.9h8.6M.2 13.7h8.6"/></g>' +
    '<g class="m-mug" transform="translate(10.2 11.2)"><path class="m-steam a" d="M-.3-1.2q-.6-.7 0-1.4t0-1.4"/><path class="m-steam b" d="M.6-1.4q-.6-.7 0-1.4t0-1.4"/><path class="m-mh" d="M.9-.4q1.1 0 1.1 1t-1.1 1"/><rect x="-1" y="-.9" width="2" height="2.3" rx=".3"/></g>' +
    '<g class="m-yo" transform="translate(10.6 14.6)"><path class="m-yos" d="M0 0v1"/><g class="m-yod"><circle r=".9"/><circle class="m-w" r=".3"/></g></g>';

  const [FL, FR] = eyes(FRONT), [PL, PR] = eyes(PROF);
  const body = (g, l, r) => '<path class="m-body" d="' + cellsPath(g, (c) => c !== ".") + '"/><g class="m-eyes"><path class="m-eye m-eyeL" d="' + l + '"/><path class="m-eye m-eyeR" d="' + r + '"/></g>';
  const VIEW_FRONT = '<g class="m-vf" transform="translate(-4.5 -15)">' +
    limb(3, 14.6, "m-leg l", "M0 0q-1.5 1.3-.4 2.8") + limb(6, 14.6, "m-leg r", "M0 0q1.5 1.3 .4 2.8") +
    limb(1.2, 10.9, "m-arm l", "M0 0q-2.6 .6-2.8 3.7", true) + limb(7.8, 10.9, "m-arm r", "M0 0q2.6 .6 2.8 3.7", true) +
    long(1.2, 10.9, "h", "M0 0q-3-6 1.3-13.4") + long(7.8, 10.9, "h", "M0 0q3-6-1.3-13.4") +
    long(7.8, 10.9, "p", "M0 0q3.6-6-2.6-13.4", true, PHONE) +
    body(FRONT, FL, FR) + HELD + onTip(4.5, 0) + "</g>";
  const VIEW_PROFILE = '<g class="m-vp"><g class="m-pmir"><g transform="translate(-3.5 -15)">' +
    limb(0.6, 12.6, "m-arm b", "M0 0q-1.9 .6-1.7 3.2", true) + long(5.2, 11.6, "c b", "M0 0q2.6-3 2.3-8.6") +
    limb(2, 14.6, "m-leg l", "M0 0q1.2 1.3 .1 2.8") + limb(5, 14.6, "m-leg r", "M0 0q1.2 1.3 .1 2.8") +
    body(PROF, PL, PR) + limb(6.3, 12.7, "m-arm f", "M0 0q2.1 .6 1.9 3.3", true, true) + long(6, 12.4, "c a", "M0 0q2.8-4 1.7-10.6") +
    onTip(0.5, 0) + "</g></g></g>";
  // Petits signes au-dessus de la tête : z, ?, !, étoiles, notes, bulle.
  const FX = '<text class="m-z" x="3.4" y="-15.6">z</text><text class="m-q" x="2.2" y="-16.4">?</text><text class="m-bang" x="2.4" y="-16.4">!</text>' +
    '<g class="m-stars" transform="translate(0 -16.6) scale(1 .38)"><g class="m-sti"><path d="M2.6-.9l.3.6.6.3-.6.3-.3.6-.3-.6-.6-.3.6-.3z"/><path d="M-2.2-1.4l.3.6.6.3-.6.3-.3.6-.3-.6-.6-.3.6-.3z"/><path d="M-.3 2.4l.3.6.6.3-.6.3-.3.6-.3-.6-.6-.3.6-.3z"/></g></g>' +
    '<text class="m-note a" x="3" y="-14">♪</text><text class="m-note b" x="-4.6" y="-12">♫</text>' +
    '<circle class="m-bub" cx="3.4" cy="-5.2" r="1.4"/>' +
    '<g transform="translate(0 -17.6)"><g class="m-it"><rect class="m-w" x="-1.6" y="-1.3" width="3.2" height="2.6" rx=".2"/><rect class="m-clip" x="-.7" y="-1.65" width="1.4" height=".7" rx=".2"/></g></g>';
  // Au sol (ne monte pas avec le saut) : ombre, drapeau, ondes du pied.
  const GROUND = '<ellipse class="m-shd" cx="0" cy=".2" rx="3.2" ry=".5"/>' +
    '<g class="m-gr"><ellipse rx="3" ry=".6"/><ellipse rx="3" ry=".6"/></g>' +
    '<g class="m-flag" transform="translate(5.6 0)"><path class="m-pole" d="M0 0V-17"/><path class="m-cloth" d="M.2-16.8h4.4l-1 1.6 1 1.6H.2z"/></g>';
  const MARKUP = GROUND +
    '<g class="m-jump"><g class="m-lift"><g class="m-lean"><g class="m-bob"><g class="m-pull">' + VIEW_FRONT + VIEW_PROFILE + FX + "</g></g></g></g></g>";
  // Cadre du corps au repos ; bras, pattes et sauts en débordent (overflow visible).
  const VB = [-4.9, -15.4, 9.8, 15.8];

  let styled = false;
  function addStyle() {
    if (styled) return;
    styled = true;
    const s = document.createElement("style");
    s.id = "mascot-style";
    s.textContent = CSS;
    document.head.append(s);
  }

  // Taille du corps (px) ; les bras restent fins comme sur la démo validée :
  // environ 1,35 px de trait orange et 2,25 px avec le liseré sombre, un peu
  // plus seulement quand la mascotte est grande.
  function setSize(b, size) {
    const svg = b.firstChild;
    svg.setAttribute("width", Math.round(size * VB[2] / VB[3]));
    svg.setAttribute("height", Math.round(size));
    const c = size / VB[3];
    b._cell = c;
    const wi = Math.max(1.35, c * 0.19), wo = wi + Math.max(0.9, c * 0.12);
    b.style.setProperty("--m-wi", (wi / c).toFixed(3));
    b.style.setProperty("--m-wo", (wo / c).toFixed(3));
    b.style.setProperty("--m-wh", (Math.max(0.35, c * 0.05) / c).toFixed(3));
  }

  function create(opts) {
    opts = opts || {};
    addStyle();
    const box = document.createElement("span");
    box.className = "mascot" + (opts.className ? " " + opts.className : "");
    box.dataset.v = "f";
    box.dataset.mood = opts.mood || "idle";
    if (opts.pose) box.dataset.pose = opts.pose;
    if (opts.label) { box.setAttribute("role", "img"); box.setAttribute("aria-label", opts.label); }
    else box.setAttribute("aria-hidden", "true");
    box.innerHTML = '<svg viewBox="' + VB.join(" ") + '" focusable="false" aria-hidden="true" translate="no">' + MARKUP + "</svg>";
    setSize(box, opts.size || 48);
    box._x = opts.x || 0;
    box._y = opts.y || 0;
    if (box._x || box._y) box.style.transform = "translate(" + box._x + "px," + box._y + "px)";
    // Un clic sur la mascotte la fait réagir (elle aime ça).
    if (opts.playful !== false) box.addEventListener("click", () => play(box, ["hop", "wink", "wave", "up"][Math.floor(Math.random() * 4)]));
    if (opts.greet) requestAnimationFrame(() => (Array.isArray(opts.greet) ? scene(box, opts.greet) : play(box, opts.greet)));
    return box;
  }

  // ---------------------------------------------------------------- gestes
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  // Image suivante ; fenêtre cachée (plus d'images), un minuteur prend le relais.
  function frame(f) {
    let done = false;
    const g = () => { if (!done) { done = true; f(performance.now()); } };
    requestAnimationFrame(g);
    setTimeout(g, 100);
  }
  const still = () => document.documentElement.hasAttribute("data-mascot-still") ||
    !!(window.matchMedia && matchMedia("(prefers-reduced-motion: reduce)").matches);
  const on = (b, c, v) => b.classList.toggle(c, v !== false);
  // Les membres restent sortis tant qu'une pose durable est prise.
  async function limbs(b, v) { on(b, "m-on", v || !!b.dataset.pose); await sleep(v ? 240 : 200); }
  // Déplacement en ligne droite (op : opacité d'arrivée, facultative).
  // b._held : tenu par le pointeur (balade), les déplacements sont ignorés.
  async function moveTo(b, x, y, ms, ease, op) {
    if (b._held) return;
    ms = Math.max(0, Math.round(ms));
    b.style.transition = "transform " + ms + "ms " + (ease || "linear") + ", opacity " + Math.min(ms, 260) + "ms";
    b._x = x; b._y = y;
    b.style.transform = "translate(" + x + "px," + y + "px)";
    if (op !== undefined) b.style.opacity = String(op);
    await sleep(ms);
  }
  function place(b, x, y, op) {
    b.style.transition = "none";
    b._x = x; b._y = y;
    b.style.transform = "translate(" + x + "px," + y + "px)";
    if (op !== undefined) b.style.opacity = String(op);
    void b.offsetWidth;
  }
  // Saut en cloche jusqu'à (x, y), bras en l'air ; réception écrasée.
  async function jumpTo(b, x, y, o) {
    o = o || {};
    const x0 = b._x, y0 = b._y, d = Math.hypot(x - x0, y - y0);
    const ms = o.ms || Math.max(380, Math.min(900, 300 + d * 1.6));
    const peak = Math.min(y0, y) - (o.height || Math.max(b._cell * 7, Math.abs(x - x0) * 0.25));
    if (Math.abs(x - x0) > 1) b.dataset.v = "f";
    await limbs(b, true);
    on(b, "m-air");
    b.style.transition = "none";
    await new Promise((done) => {
      const t0 = performance.now();
      const f = (now) => {
        if (b._held) { done(); return; }
        // Fenêtre cachée : plus d'images, il arrive directement.
        const t = document.hidden ? 1 : Math.min(1, (now - t0) / ms), u = 1 - t;
        // Courbe de Bézier quadratique : départ, sommet, arrivée.
        const cy = 2 * peak - (y0 + y) / 2;
        b._x = x0 + (x - x0) * t;
        b._y = u * u * y0 + 2 * u * t * cy + t * t * y;
        b.style.transform = "translate(" + b._x + "px," + b._y + "px)";
        if (t < 1) frame(f); else done();
      };
      frame(f);
    });
    on(b, "m-air", false);
    on(b, "m-land"); await sleep(260); on(b, "m-land", false);
  }
  async function rest(b) { b.dataset.v = "f"; await sleep(120); await limbs(b, false); }
  async function gesture(b, cls, ms, after) { b.dataset.v = "f"; await limbs(b, true); on(b, cls); await sleep(ms); on(b, cls, false); await sleep(after || 200); await limbs(b, false); }
  async function point(b, v) { b.dataset.v = v; await limbs(b, true); on(b, "m-point"); await sleep(1000); on(b, "m-point", false); await sleep(200); await rest(b); }
  // Geste sans membres (les yeux, la tête).
  async function face(b, cls, ms) { b.dataset.v = "f"; on(b, cls); await sleep(ms); on(b, cls, false); }

  const MOVES = {
    hop: (b) => gesture(b, "m-hop", 800, 160),
    async happy(b) { b.dataset.v = "f"; await limbs(b, true); for (let i = 0; i < 2; i++) { on(b, "m-hop"); await sleep(800); on(b, "m-hop", false); await sleep(60); } await limbs(b, false); },
    wink: (b) => face(b, "m-wink", 900),
    wave: (b) => gesture(b, "m-wave", 1600, 220),
    up: (b) => gesture(b, "m-pointup", 1200, 250),
    click: (b) => gesture(b, "m-pointup", 850, 200),
    left: (b) => point(b, "L"),
    right: (b) => point(b, "R"),
    nod: (b) => face(b, "m-nod", 420),
    yawn: (b) => gesture(b, "m-yawn", 1700, 150),
    stretch: (b) => gesture(b, "m-stretch", 1300, 150),
    startle: (b) => gesture(b, "m-startle", 900, 120),
    splat: (b) => face(b, "m-splat", 900),
    dizzy: (b) => face(b, "m-dizzy", 2300),
    puzzled: (b) => gesture(b, "m-puzzled", 1900, 150),
    dance: (b) => gesture(b, "m-dance", 3300, 150),
    stomp: (b) => gesture(b, "m-stomp", 1000, 120),
    async catch(b) { b.dataset.v = "f"; await limbs(b, true); on(b, "m-reach"); on(b, "m-catch"); await sleep(1500); on(b, "m-catch", false); on(b, "m-reach", false); await sleep(150); await MOVES.hop(b); },
    async sulk(b) { b.dataset.v = Math.random() < 0.5 ? "L" : "R"; on(b, "m-sulk"); await sleep(2000); on(b, "m-sulk", false); b.dataset.v = "f"; },
  };
  async function walkBy(b, dx, run) {
    if (!dx) return;
    b.dataset.v = dx > 0 ? "R" : "L";
    await limbs(b, true);
    on(b, run ? "m-run" : "m-walk");
    await moveTo(b, b._x + dx, b._y, Math.abs(dx) / b._cell * (run ? 32 : 80));
    on(b, "m-run", false); on(b, "m-walk", false);
    await sleep(100);
  }
  async function climbBy(b, v, px, stay) {
    b.dataset.v = v === "L" ? "L" : "R";
    await limbs(b, true);
    const y0 = b._y;
    on(b, "m-climb");
    await moveTo(b, b._x, y0 - px, px / b._cell * 165);
    on(b, "m-climb", false);
    if (stay) return;
    on(b, "m-slide");
    await sleep(450);
    await moveTo(b, b._x, y0, 520, "cubic-bezier(.5,0,1,1)");
    on(b, "m-slide", false);
    await sleep(120);
  }
  // Tractions. jump : hauteur du saut jusqu'à la barre (px) ; hanging : déjà
  // accroché (arrivée par le haut), pas de saut ni de retour au sol.
  async function hangOn(b, o) {
    o = o || {};
    b.dataset.v = "f";
    await limbs(b, true);
    const y0 = b._y, jump = o.jump !== undefined ? o.jump : 2.1 * b._cell;
    on(b, "m-reach"); await sleep(260);
    if (!o.hanging) await moveTo(b, b._x, y0 - jump, 260, "cubic-bezier(.3,0,.3,1)");
    on(b, "m-hang"); await sleep(2050); on(b, "m-hang", false);
    if (o.hanging) return;
    await moveTo(b, b._x, y0, 240, "cubic-bezier(.6,0,1,1)");
    on(b, "m-reach", false);
    on(b, "m-hop"); await sleep(250); on(b, "m-hop", false);
    await limbs(b, false);
  }
  // Arrivée par le bas d'un rebord : les mains d'abord, puis il se hisse.
  async function hoist(b, x, y, fade) {
    const s = b._cell * VB[3];
    b.dataset.v = "f";
    place(b, x, y + s * 1.25, fade ? 0 : undefined);
    on(b, "m-on"); on(b, "m-reach");
    await moveTo(b, x, y + s * 0.72, 420, "cubic-bezier(.2,.7,.4,1)", fade ? 1 : undefined);
    await sleep(380);
    await moveTo(b, x, y, 560, "cubic-bezier(.3,.1,.3,1)");
    on(b, "m-reach", false);
    await sleep(120);
    on(b, "m-hop"); await sleep(500); on(b, "m-hop", false);
    await limbs(b, false);
  }
  // Arrivée par le haut : il tombe, bras en l'air, et s'écrase un peu.
  async function drop(b, x, y, from) {
    place(b, x, from, 1);
    b.dataset.v = "f";
    on(b, "m-on"); on(b, "m-fall");
    await moveTo(b, x, y, Math.min(700, 180 + Math.sqrt(Math.max(0, y - from)) * 26), "cubic-bezier(.5,0,1,1)");
    on(b, "m-fall", false);
    on(b, "m-splat"); await sleep(700); on(b, "m-splat", false);
    await limbs(b, false);
  }

  // Une seule chose à la fois ; rien du tout en mode immobile.
  async function guard(b, fn) {
    if (!b || b._busy || still()) return false;
    b._busy = true;
    try { await fn(); } finally { b._busy = false; }
    return true;
  }
  // Une étape de scène : "hop", "walk:60", "run:-80", "home", "climb:R:40", "hang", "wait:500".
  async function step(b, s) {
    const [k, a, c] = String(s).split(":");
    if (MOVES[k]) return MOVES[k](b);
    if (k === "walk" || k === "run") { await walkBy(b, Number(a) || 0, k === "run"); return rest(b); }
    if (k === "home") { await walkBy(b, -b._x, a === "run"); return rest(b); }
    if (k === "climb") { await climbBy(b, a, Number(c) || 30); return rest(b); }
    if (k === "hang") return hangOn(b);
    if (k === "wait") return sleep(Number(a) || 300);
  }
  const play = (b, move) => guard(b, () => step(b, move));
  const walk = (b, dx, o) => guard(b, async () => { await walkBy(b, dx, o && o.run); await rest(b); });
  const climb = (b, v, px) => guard(b, async () => { await climbBy(b, v, px); await rest(b); });
  const hang = (b) => guard(b, () => hangOn(b));
  const scene = (b, steps) => guard(b, async () => { for (const s of steps) { await step(b, s); await sleep(200); } });
  function mood(b, m) { if (b) b.dataset.mood = m || "idle"; }
  // Poses durables. Elles montrent les membres (sauf la sieste debout).
  function pose(b, p) {
    if (!b) return;
    if (p) { b.dataset.pose = p; b.dataset.v = "f"; on(b, "m-on"); } else { delete b.dataset.pose; if (!b._busy) on(b, "m-on", false); }
    if (p === "nap") mood(b, "sleep"); else if (b.dataset.mood === "sleep") mood(b, "idle");
  }
  function wear(b, hat) { if (b) { if (hat) b.dataset.hat = hat; else delete b.dataset.hat; } }
  function carry(b, it) { if (b) { if (it) b.dataset.carry = it; else delete b.dataset.carry; } }
  // Les yeux regardent un point de l'écran (coordonnées de la fenêtre).
  function look(b, x, y) {
    if (!b) return;
    if (x == null) { b.style.setProperty("--m-lx", "0px"); b.style.setProperty("--m-ly", "0px"); return; }
    const r = b.getBoundingClientRect();
    if (!r.width) return;
    const dx = x - (r.left + r.width / 2), dy = y - (r.top + r.height * 0.7);
    const k = 1 / Math.max(1, Math.hypot(dx, dy) / 140);
    const lx = Math.max(-1, Math.min(1, (dx * k) / 140)), ly = Math.max(-1, Math.min(1, (dy * k) / 140));
    b.style.setProperty("--m-lx", (lx * 0.6).toFixed(2) + "px");
    b.style.setProperty("--m-ly", (ly * 0.45).toFixed(2) + "px");
  }

  const CSS = `
.mascot { --m-orange: #ff6a13; --m-ink: #15120e; display: inline-block; position: relative; line-height: 0; vertical-align: middle; flex: none; color: #9a958c; -webkit-tap-highlight-color: transparent; user-select: none; -webkit-user-select: none; }
.mascot svg { display: block; overflow: visible; }
.mascot .m-body { fill: var(--m-orange); shape-rendering: crispEdges; }
.mascot .m-eyes { transform: translate(var(--m-lx, 0px), var(--m-ly, 0px)); transition: transform .3s ease-out; }
.mascot .m-eye { fill: var(--m-ink); shape-rendering: crispEdges; transform-box: fill-box; transform-origin: 50% 100%; animation: mq-blink 4.4s infinite; }
.mascot .m-eyeR { animation-delay: .12s; }
.mascot .m-lo { fill: none; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: var(--m-wo, 1.2); stroke-linecap: round; }
.mascot .m-li { fill: none; stroke: var(--m-orange); stroke-width: var(--m-wi, .72); stroke-linecap: round; }
.mascot .m-hand { fill: var(--m-orange); stroke: var(--m-ink); stroke-opacity: .5; stroke-width: var(--m-wh, .2); }
.mascot .m-shd { fill: rgba(0, 0, 0, .16); transform-box: fill-box; transform-origin: center; }
.mascot .m-rip circle { fill: none; stroke: var(--m-orange); stroke-width: .3; opacity: 0; transform-box: fill-box; transform-origin: center; }
.mascot .m-z, .mascot .m-q, .mascot .m-bang, .mascot .m-note { font: 700 3.2px/1 system-ui, sans-serif; fill: currentColor; opacity: 0; transform-box: fill-box; transform-origin: center; }
.mascot .m-q, .mascot .m-bang { font-size: 4.2px; fill: var(--m-orange); stroke: var(--m-ink); stroke-width: .25; paint-order: stroke; }
.mascot .m-note { font-size: 3.6px; }
.mascot .m-w { fill: #fbfaf7; }
.mascot .m-cap, .mascot .m-sheet, .mascot .m-pad, .mascot .m-keys, .mascot .m-mug, .mascot .m-yo, .mascot .m-flag, .mascot .m-phone, .mascot .m-stars, .mascot .m-bub, .mascot .m-it, .mascot .m-gr { display: none; }
.mascot .m-cap path { fill: #3f5bd8; stroke: var(--m-ink); stroke-opacity: .45; stroke-width: .2; }
.mascot .m-sheet .m-w { stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .22; }
.mascot .m-fold, .mascot .m-line { fill: none; stroke: #8f8a80; stroke-width: .25; stroke-linecap: round; }
.mascot .m-shi { transform-box: fill-box; transform-origin: 50% 100%; }
.mascot .m-phone rect { fill: #24221f; }
.mascot .m-phone .m-scr { fill: #8fe3c9; }
.mascot .m-sig { fill: none; stroke: var(--m-orange); stroke-width: .35; stroke-linecap: round; opacity: 0; }
.mascot .m-pad path:first-child { fill: #2c2a2f; stroke: var(--m-ink); stroke-width: .2; }
.mascot .m-pad .m-o { fill: var(--m-orange); }
.mascot .m-pad .m-w { fill: none; stroke: #fbfaf7; stroke-width: .38; stroke-linecap: round; }
.mascot .m-keys rect { fill: #d9d4ca; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-keys .m-k { fill: none; stroke: #8f8a80; stroke-width: .35; stroke-dasharray: .7 .3; }
.mascot .m-mug rect { fill: #f2eee6; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-mug .m-mh { fill: none; stroke: #f2eee6; stroke-width: .4; }
.mascot .m-steam { fill: none; stroke: #b9b3a8; stroke-width: .25; stroke-linecap: round; opacity: 0; }
.mascot .m-yos { stroke: #8f8a80; stroke-width: .18; transform-box: fill-box; transform-origin: 50% 0; }
.mascot .m-yod circle:first-child { fill: #3f5bd8; }
.mascot .m-pole { stroke: #8f8a80; stroke-width: .45; stroke-linecap: round; }
.mascot .m-cloth { fill: var(--m-orange); stroke: var(--m-ink); stroke-opacity: .45; stroke-width: .2; transform-box: fill-box; transform-origin: 0 50%; }
.mascot .m-stars path { fill: #ffd23f; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .15; }
.mascot .m-bub { fill: rgba(170, 215, 255, .55); stroke: rgba(255, 255, 255, .8); stroke-width: .15; transform-box: fill-box; transform-origin: 0 100%; }
.mascot .m-clip { fill: var(--m-orange); }
.mascot .m-it .m-w { stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-gr ellipse { fill: none; stroke: var(--m-orange); stroke-width: .3; opacity: 0; transform-box: fill-box; transform-origin: center; }
.mascot .m-lift { transition: transform .22s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-on .m-lift { transform: translateY(-2.4px); }
.mascot .m-grow { transform: scale(0); transition: transform .22s cubic-bezier(.3, 1.5, .5, 1); }
.mascot.m-on .m-grow { transform: scale(1); }
.mascot .m-lg { transform: scale(0); transition: transform .25s cubic-bezier(.3, 1.4, .5, 1); }
.mascot.m-reach .m-vf .m-lg.h, .mascot.m-fall .m-vf .m-lg.h, .mascot.m-pointup .m-vf .m-lg.p, .mascot[data-pose="phone"] .m-vf .m-lg.p, .mascot.m-climb .m-vp .m-lg.c, .mascot.m-slide .m-vp .m-lg.c { transform: scale(1); }
.mascot.m-reach .m-vf .m-arm, .mascot.m-fall .m-vf .m-arm, .mascot.m-pointup .m-vf .m-arm.r, .mascot[data-pose="phone"] .m-vf .m-arm.r, .mascot.m-climb .m-vp .m-arm, .mascot.m-slide .m-vp .m-arm { opacity: 0; }
.mascot .m-arm { transition: transform .18s, opacity .1s; }
.mascot .m-leg { transition: transform .18s; }
.mascot[data-v="f"] .m-vp, .mascot[data-v="R"] .m-vf, .mascot[data-v="L"] .m-vf { display: none; }
.mascot[data-v="L"] .m-pmir { transform: scale(-1, 1); }
.mascot .m-lean, .mascot .m-bob { transform-box: fill-box; transform-origin: 50% 100%; }
.mascot .m-lean { transition: transform .2s; }
/* Humeurs */
.mascot[data-mood="idle"] .m-bob { animation: mq-breathe 3.6s ease-in-out infinite; }
.mascot[data-mood="think"] .m-eye { animation: mq-look 2.4s ease-in-out infinite; }
.mascot[data-mood="think"] .m-lean { animation: mq-sway 2.4s ease-in-out infinite; }
.mascot[data-mood="happy"] .m-jump { animation: mq-bounce 1.1s cubic-bezier(.3, 0, .3, 1) infinite; }
.mascot[data-mood="sleep"] .m-eye { animation: none; transform: scaleY(.25); }
.mascot[data-mood="sleep"] .m-bob { animation: mq-breathe 4.8s ease-in-out infinite; }
.mascot[data-mood="sleep"] .m-z { animation: mq-z 2.8s ease-out infinite; }
/* Accessoires */
.mascot[data-hat="cap"] .m-cap, .mascot[data-carry="sheet"] .m-sheet { display: inline; }
.mascot[data-carry="sheet"] .m-shi { animation: mq-wobble 1.3s ease-in-out infinite; }
/* Poses : assis au bord (jambes qui pendent), sieste, téléphone levé, manette,
   clavier, tasse, yo-yo, drapeau planté. */
.mascot[data-pose="sit"] .m-lift, .mascot[data-pose="nap"] .m-lift, .mascot[data-pose="type"] .m-lift, .mascot[data-pose="mug"] .m-lift, .mascot[data-pose="yoyo"] .m-lift { transform: none; }
.mascot[data-pose="sit"] .m-vf .m-leg.l, .mascot[data-pose="mug"] .m-vf .m-leg.l, .mascot[data-pose="yoyo"] .m-vf .m-leg.l { animation: mq-swing 1.5s ease-in-out infinite alternate; }
.mascot[data-pose="sit"] .m-vf .m-leg.r, .mascot[data-pose="mug"] .m-vf .m-leg.r, .mascot[data-pose="yoyo"] .m-vf .m-leg.r { animation: mq-swing 1.5s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="nap"] .m-lean { transform: rotate(11deg); transition: transform 1.2s ease-in-out; }
.mascot[data-pose="nap"] .m-vf .m-leg { transform: rotate(8deg); }
.mascot[data-pose="nap"] .m-bub { display: inline; animation: mq-snore 3.4s ease-in-out infinite; }
.mascot[data-pose="phone"] .m-eyes { transform: translate(.3px, -.45px); }
.mascot[data-pose="phone"] .m-lean { animation: mq-sway 2.4s ease-in-out infinite; }
.mascot[data-pose="phone"] .m-vf .m-lg.p .m-rip { display: none; }
.mascot[data-pose="phone"] .m-phone { display: inline; }
.mascot[data-pose="phone"] .m-sig.a { animation: mq-sig 1.4s infinite; }
.mascot[data-pose="phone"] .m-sig.b { animation: mq-sig 1.4s .25s infinite; }
.mascot[data-pose="pad"] .m-pad, .mascot[data-pose="type"] .m-keys, .mascot[data-pose="mug"] .m-mug, .mascot[data-pose="yoyo"] .m-yo, .mascot[data-pose="flag"] .m-flag { display: inline; }
.mascot[data-pose="pad"] .m-vf .m-arm.l, .mascot[data-pose="type"] .m-vf .m-arm.l { transform: rotate(-55deg) scale(.62); }
.mascot[data-pose="pad"] .m-vf .m-arm.r, .mascot[data-pose="type"] .m-vf .m-arm.r { transform: rotate(55deg) scale(.62); }
.mascot[data-pose="pad"] .m-eyes, .mascot[data-pose="type"] .m-eyes { transform: translate(0, .4px); }
.mascot[data-pose="pad"] .m-vf .m-arm.l { animation: mq-thumb .22s ease-in-out infinite alternate; }
.mascot[data-pose="pad"] .m-vf .m-arm.r { animation: mq-thumbr .3s ease-in-out infinite alternate; }
.mascot[data-pose="pad"] .m-lean { animation: mq-sway 1.6s ease-in-out infinite; }
.mascot[data-pose="type"] .m-vf .m-arm.l { animation: mq-thumb .16s ease-in-out infinite alternate; }
.mascot[data-pose="type"] .m-vf .m-arm.r { animation: mq-thumbr .16s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="mug"] .m-vf .m-arm.r { transform: rotate(-42deg) scale(.5); }
.mascot[data-pose="mug"] .m-steam.a { animation: mq-steam 2.2s ease-out infinite; }
.mascot[data-pose="mug"] .m-steam.b { animation: mq-steam 2.2s 1.1s ease-out infinite; }
.mascot[data-pose="yoyo"] .m-yos { animation: mq-yos 1.3s ease-in-out infinite; }
.mascot[data-pose="yoyo"] .m-yod { animation: mq-yod 1.3s ease-in-out infinite; }
.mascot[data-pose="flag"] .m-vf .m-arm.r { transform: rotate(-138deg) scale(.82); }
.mascot[data-pose="flag"] .m-cloth { animation: mq-flag .5s ease-in-out infinite alternate; }
/* Déplacements */
.mascot.m-walk .m-leg.l, .mascot.m-hang .m-leg.l, .mascot.m-climb .m-leg.l, .mascot.m-fall .m-leg.l, .mascot.m-drag .m-leg.l { animation: mq-lw .34s ease-in-out infinite alternate; }
.mascot.m-walk .m-leg.r, .mascot.m-hang .m-leg.r, .mascot.m-climb .m-leg.r, .mascot.m-fall .m-leg.r, .mascot.m-drag .m-leg.r { animation: mq-lw .34s ease-in-out infinite alternate-reverse; }
.mascot.m-fall .m-leg, .mascot.m-drag .m-leg { animation-duration: .16s !important; }
.mascot.m-walk .m-arm.f { animation: mq-aw .34s ease-in-out infinite alternate-reverse; }
.mascot.m-walk .m-arm.b { animation: mq-aw .34s ease-in-out infinite alternate; }
.mascot.m-walk .m-bob, .mascot.m-climb .m-bob { animation: mq-bob .17s ease-in-out infinite alternate; }
.mascot.m-run .m-leg.l { animation: mq-lr .17s ease-in-out infinite alternate; }
.mascot.m-run .m-leg.r { animation: mq-lr .17s ease-in-out infinite alternate-reverse; }
.mascot.m-run .m-arm.f { animation: mq-ar .17s ease-in-out infinite alternate-reverse; }
.mascot.m-run .m-arm.b { animation: mq-ar .17s ease-in-out infinite alternate; }
.mascot.m-run .m-bob { animation: mq-bobr .085s ease-in-out infinite alternate; }
.mascot.m-run[data-v="R"] .m-lean { transform: rotate(9deg); }
.mascot.m-run[data-v="L"] .m-lean { transform: rotate(-9deg); }
.mascot.m-climb .m-vp .m-lg.c.a .m-lgi { animation: mq-cl .32s ease-in-out infinite alternate; }
.mascot.m-climb .m-vp .m-lg.c.b .m-lgi { animation: mq-cl .32s ease-in-out infinite alternate-reverse; }
.mascot.m-hang .m-pull { animation: mq-pull 1s ease-in-out 2; }
.mascot.m-hang .m-vf .m-lg.h .m-lgi { animation: mq-shrink 1s ease-in-out 2; }
.mascot.m-air .m-vf .m-arm.l { transform: rotate(140deg); }
.mascot.m-air .m-vf .m-arm.r { transform: rotate(-140deg); }
.mascot.m-air .m-vf .m-leg.l { transform: rotate(30deg); }
.mascot.m-air .m-vf .m-leg.r { transform: rotate(-30deg); }
.mascot.m-land .m-jump { animation: mq-land .26s ease-out; }
.mascot.m-drag .m-vf .m-lg.h { transform: scale(1); }
.mascot.m-drag .m-vf .m-arm { opacity: 0; }
.mascot.m-drag .m-lean { animation: mq-sway .5s ease-in-out infinite; }
/* Gestes */
.mascot.m-hop .m-jump { animation: mq-hop .8s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-hop .m-shd { animation: mq-shadow .8s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-hop .m-vf .m-arm.l, .mascot.m-startle .m-vf .m-arm.l, .mascot.m-stomp .m-vf .m-arm.l { transform: rotate(125deg); }
.mascot.m-hop .m-vf .m-arm.r, .mascot.m-startle .m-vf .m-arm.r, .mascot.m-stomp .m-vf .m-arm.r { transform: rotate(-125deg); }
.mascot.m-hop .m-vf .m-leg.l { transform: rotate(22deg); }
.mascot.m-hop .m-vf .m-leg.r { transform: rotate(-22deg); }
.mascot.m-wave .m-vf .m-arm.r { animation: mq-wave .26s ease-in-out 6 alternate; }
.mascot.m-wink .m-eyeR { animation: mq-wink .9s; }
.mascot.m-wink .m-jump { animation: mq-tilt .9s; }
.mascot.m-nod .m-jump { animation: mq-nod .42s ease-out; }
.mascot.m-point .m-arm.f { animation: mq-point .8s cubic-bezier(.3, 0, .3, 1) forwards; }
.mascot.m-point .m-vp .m-rip circle { animation: mq-ripple .6s ease-out .3s; }
.mascot.m-point .m-vp .m-rip circle + circle { animation-delay: .42s; }
.mascot.m-point[data-v="R"] .m-lean { transform: rotate(5deg); }
.mascot.m-point[data-v="L"] .m-lean { transform: rotate(-5deg); }
.mascot.m-pointup .m-jump { animation: mq-up .9s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-pointup .m-vf .m-lg.p .m-rip circle { animation: mq-ripple .6s ease-out .35s; }
.mascot.m-pointup .m-vf .m-lg.p .m-rip circle + circle { animation-delay: .47s; }
.mascot.m-yawn .m-bob { animation: mq-yawn 1.7s ease-in-out; }
.mascot.m-yawn .m-eye, .mascot.m-stretch .m-eye { animation: mq-squint 1.7s ease-in-out; }
.mascot.m-yawn .m-vf .m-arm.l { transform: rotate(150deg); }
.mascot.m-yawn .m-vf .m-arm.r { transform: rotate(-150deg); }
.mascot.m-stretch .m-vf .m-lg.h { transform: scale(1); }
.mascot.m-stretch .m-vf .m-arm { opacity: 0; }
.mascot.m-stretch .m-bob { animation: mq-yawn 1.3s ease-in-out; }
.mascot.m-startle .m-eye { animation: none; transform: scale(1.45); }
.mascot.m-startle .m-jump { animation: mq-startle .5s cubic-bezier(.2, 0, .3, 1); }
.mascot.m-startle .m-bang { animation: mq-pop .9s ease-out forwards; }
.mascot.m-splat .m-jump { animation: mq-splat .9s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-dizzy .m-stars { display: inline; }
.mascot.m-dizzy .m-sti { animation: mq-spin .8s linear infinite; transform-origin: 0 0; }
.mascot.m-dizzy .m-lean { animation: mq-sway .9s ease-in-out infinite; }
.mascot.m-dizzy .m-eye { animation: none; transform: scaleY(.45); }
.mascot.m-puzzled .m-q { animation: mq-pop 1.9s ease-out forwards; }
.mascot.m-puzzled .m-lean { transform: rotate(-7deg); }
.mascot.m-puzzled .m-vf .m-arm.r { animation: mq-scratch .22s ease-in-out infinite alternate; }
.mascot.m-dance .m-lean { animation: mq-dance .8s ease-in-out infinite; }
.mascot.m-dance .m-jump { animation: mq-bounce .4s cubic-bezier(.3, 0, .3, 1) infinite; }
.mascot.m-dance .m-vf .m-arm.l { animation: mq-wavel .4s ease-in-out infinite alternate; }
.mascot.m-dance .m-vf .m-arm.r { animation: mq-wave .4s ease-in-out infinite alternate-reverse; }
.mascot.m-dance .m-vf .m-leg.l { animation: mq-lw .4s ease-in-out infinite alternate; }
.mascot.m-dance .m-vf .m-leg.r { animation: mq-lw .4s ease-in-out infinite alternate; }
.mascot.m-dance .m-note.a { animation: mq-note 1.6s ease-out infinite; }
.mascot.m-dance .m-note.b { animation: mq-note 1.6s .8s ease-out infinite; }
.mascot.m-stomp .m-jump { animation: mq-stomp 1s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-stomp .m-gr { display: inline; }
.mascot.m-stomp .m-gr ellipse { animation: mq-ripple .55s ease-out .5s; }
.mascot.m-stomp .m-gr ellipse + ellipse { animation-delay: .62s; }
.mascot.m-catch .m-it { display: inline; animation: mq-catch .75s cubic-bezier(.5, 0, 1, 1) both; }
.mascot.m-sulk .m-eye { animation: none; transform: scaleY(.45); }
.mascot.m-sulk[data-v="R"] .m-lean { transform: rotate(-6deg); }
.mascot.m-sulk[data-v="L"] .m-lean { transform: rotate(6deg); }
@keyframes mq-blink { 0%, 93%, 100% { transform: scaleY(1); } 95.5% { transform: scaleY(.1); } }
@keyframes mq-breathe { 50% { transform: scale(1.015, .985); } }
@keyframes mq-look { 0%, 100% { transform: translate(0, 0); } 30%, 60% { transform: translate(.4px, -.6px); } }
@keyframes mq-sway { 0%, 100% { transform: rotate(0); } 50% { transform: rotate(-3deg); } }
@keyframes mq-bounce { 0%, 100% { transform: translateY(0) scale(1, 1); } 12% { transform: scale(1.05, .92); } 45% { transform: translateY(-2.5px) scale(.97, 1.04); } 80% { transform: scale(1.04, .94); } }
@keyframes mq-z { 0% { opacity: 0; transform: translate(0, 0); } 30% { opacity: .85; } 100% { opacity: 0; transform: translate(1.5px, -3px); } }
@keyframes mq-lw { from { transform: rotate(30deg); } to { transform: rotate(-30deg); } }
@keyframes mq-lr { from { transform: rotate(50deg); } to { transform: rotate(-50deg); } }
@keyframes mq-aw { from { transform: rotate(35deg); } to { transform: rotate(-35deg); } }
@keyframes mq-ar { from { transform: rotate(60deg); } to { transform: rotate(-70deg); } }
@keyframes mq-bob { to { transform: translateY(-.35px); } }
@keyframes mq-bobr { to { transform: translateY(-.7px); } }
@keyframes mq-cl { from { transform: scale(.6); } to { transform: scale(1); } }
@keyframes mq-pull { 50% { transform: translateY(-3px); } }
@keyframes mq-shrink { 50% { transform: scale(1, .77); } }
@keyframes mq-hop { 15% { transform: scale(1.06, .9); } 45%, 55% { transform: translateY(-5px); } 85% { transform: scale(1.05, .93); } }
@keyframes mq-shadow { 45%, 55% { transform: scale(.5); opacity: .35; } }
@keyframes mq-wave { from { transform: rotate(-115deg); } to { transform: rotate(-165deg); } }
@keyframes mq-wavel { from { transform: rotate(115deg); } to { transform: rotate(165deg); } }
@keyframes mq-wink { 0%, 100% { transform: scaleY(1); } 15%, 72% { transform: scaleY(.12); } }
@keyframes mq-tilt { 25%, 75% { transform: rotate(-5deg); } }
@keyframes mq-nod { 40% { transform: translateY(-1.6px); } }
@keyframes mq-point { 0% { transform: rotate(0); } 30% { transform: rotate(-78deg); } 45% { transform: rotate(-92deg) scale(1.12); } 60%, 100% { transform: rotate(-80deg); } }
@keyframes mq-up { 35% { transform: translateY(-1px); } 50% { transform: translateY(.3px); } }
@keyframes mq-ripple { 0% { opacity: .95; transform: scale(.2); } 100% { opacity: 0; transform: scale(1.8); } }
@keyframes mq-swing { from { transform: rotate(-24deg); } to { transform: rotate(24deg); } }
@keyframes mq-snore { 0%, 100% { transform: scale(.25); opacity: .4; } 55% { transform: scale(1); opacity: .9; } 62% { transform: scale(1.08); opacity: 0; } }
@keyframes mq-sig { 0%, 100% { opacity: 0; } 30%, 70% { opacity: 1; } }
@keyframes mq-thumb { from { transform: rotate(-55deg) scale(.62); } to { transform: rotate(-48deg) scale(.6); } }
@keyframes mq-thumbr { from { transform: rotate(55deg) scale(.62); } to { transform: rotate(48deg) scale(.6); } }
@keyframes mq-steam { 0% { opacity: 0; transform: translateY(0); } 30% { opacity: .9; } 100% { opacity: 0; transform: translateY(-1.6px); } }
@keyframes mq-yos { 0%, 100% { transform: scaleY(.6); } 50% { transform: scaleY(6.5); } }
@keyframes mq-yod { 0%, 100% { transform: translateY(.6px) rotate(0); } 50% { transform: translateY(6.5px) rotate(360deg); } }
@keyframes mq-flag { from { transform: scaleX(1) skewY(0); } to { transform: scaleX(.9) skewY(-6deg); } }
@keyframes mq-wobble { 0%, 100% { transform: rotate(-5deg); } 50% { transform: rotate(5deg); } }
@keyframes mq-land { 30% { transform: scale(1.18, .8); } }
@keyframes mq-yawn { 30%, 70% { transform: scale(.95, 1.07); } }
@keyframes mq-squint { 0%, 100% { transform: scaleY(1); } 25%, 75% { transform: scaleY(.3); } }
@keyframes mq-startle { 30% { transform: translateY(-3.5px); } 60% { transform: translateY(0) scale(1.06, .92); } }
@keyframes mq-pop { 0% { opacity: 0; transform: translateY(1px) scale(.4); } 20% { opacity: 1; transform: translateY(0) scale(1.15); } 30%, 80% { opacity: 1; transform: scale(1); } 100% { opacity: 0; transform: translateY(-1.5px); } }
@keyframes mq-splat { 0% { transform: scale(1.45, .5); } 35% { transform: scale(.88, 1.12); } 65% { transform: scale(1.05, .95); } }
@keyframes mq-spin { to { transform: rotate(360deg); } }
@keyframes mq-scratch { from { transform: rotate(-138deg) scale(.82); } to { transform: rotate(-156deg) scale(.82); } }
@keyframes mq-dance { 0%, 100% { transform: rotate(-9deg); } 50% { transform: rotate(9deg); } }
@keyframes mq-note { 0% { opacity: 0; transform: translate(0, 0) rotate(0); } 25% { opacity: 1; } 100% { opacity: 0; transform: translate(1.8px, -4px) rotate(14deg); } }
@keyframes mq-stomp { 35% { transform: translateY(-6px); } 55% { transform: translateY(0) scale(1.28, .7); } 75% { transform: scale(.95, 1.06); } }
@keyframes mq-catch { 0% { opacity: 0; transform: translateY(-24px) rotate(-30deg); } 15% { opacity: 1; } 60% { transform: translateY(0) rotate(4deg); } 75% { transform: translateY(.8px); } 100% { opacity: 1; transform: translateY(0); } }
[data-mascot-still] .mascot, [data-mascot-still] .mascot * { animation: none !important; transition: none !important; }
@media (prefers-reduced-motion: reduce) { .mascot, .mascot * { animation: none !important; transition: none !important; } }
@media (forced-colors: active) { .mascot .m-body, .mascot .m-hand { fill: CanvasText; } .mascot .m-eye { fill: Canvas; } .mascot .m-li { stroke: CanvasText; } }
`;

  // Mouvements de base, pour les balades (à appeler dans Mascot.run).
  const act = { frame, step, rest, limbs, moveTo, place, jumpTo, walkBy, climbBy, hangOn, hoist, drop, sleep, moves: MOVES };
  window.Mascot = { create, play, walk, climb, hang, scene, mood, pose, wear, carry, look, size: setSize, run: guard, still, act };
})();
