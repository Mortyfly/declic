// Declic, la mascotte : un curseur en triangle, en pixels. Au repos, c'est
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
//   (et aussi : run, read, juggle, rope, zen, bed, balloon, tunes, et les danses
//   de Mascot.dances : d-groove, d-disco, d-robot…)
//   Mascot.wear(m, "cap");     // bonnet de nuit, santa, party, witch, crown, shades, scarf
//   Mascot.wear(m, Mascot.outfit());   // la tenue du moment (nuit, fêtes, saison)
//   Mascot.carry(m, "sheet") : feuille sur la tête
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
    '<g class="m-party" transform="translate(' + x + " " + y + ')"><path class="m-pc" d="M-1.9 2.6L0-3.4 1.9 2.6Z"/><path class="m-pl" d="M-1.2.6L1 1.6M-.6-1.4L.7-.8"/><circle class="m-pp" cy="-3.6" r=".85"/></g>' +
    '<g class="m-witch" transform="translate(' + x + " " + y + ')"><path d="M-1.7 2.4Q-.9-1 1.6-3.6Q.9-.6 1.7 2.4Z"/><ellipse cy="2.5" rx="3.6" ry=".7"/><path class="m-wb" d="M-1.5 1.7H1.5"/></g>' +
    '<g class="m-crown" transform="translate(' + x + " " + y + ')"><path d="M-2 1.6V-1.6L-.9-.2 0-2.2.9-.2 2-1.6V1.6Z"/><circle cy=".6" r=".42"/></g>' +
    '<g class="m-sheet" transform="translate(' + x + " " + (y - 0.1) + ')"><g class="m-shi"><path class="m-w" d="M-2.6-3.4h4.1l1.1 1.1v3.3h-5.2z"/><path class="m-fold" d="M1.5-3.4v1.1h1.1"/><path class="m-line" d="M-1.8-1.6h3M-1.8-.5h3.4M-1.8 .5h2.2"/></g></g>';
  // Téléphone levé au bout du bras (réseau, signal qui clignote).
  const PHONE = '<g class="m-phone" transform="rotate(-12)"><rect x="-1.15" y="-3.6" width="2.3" height="3.9" rx=".45"/><rect class="m-scr" x="-.8" y="-3.15" width="1.6" height="2.7" rx=".15"/>' +
    '<path class="m-sig a" d="M1.6-4.6q1 1 0 2.2"/><path class="m-sig b" d="M2.5-5.4q1.8 1.8 0 3.8"/></g>';
  // Accessoires tenus devant (vue de face, en cases de la grille).
  const HELD =
    '<g class="m-scarf"><rect x="-.3" y="12.1" width="9.6" height="1.5" rx=".6"/><path class="m-sct" d="M7 13.2l.5 3.2h1.6l-.3-3.2z"/></g>' +
    '<g class="m-shades"><path d="M.9 9.8h7.2"/><rect x="1.1" y="9.7" width="2.9" height="2" rx=".5"/><rect x="5" y="9.7" width="2.9" height="2" rx=".5"/></g>' +
    '<g class="m-tunes"><path d="M.5 10.8Q.7 4.6 4.5 4.6T8.5 10.8"/><rect x="-.5" y="9.6" width="1.7" height="2.9" rx=".7"/><rect x="7.8" y="9.6" width="1.7" height="2.9" rx=".7"/></g>' +
    '<g class="m-book"><path class="m-bc" d="M-.4 11.9Q2.4 11.2 4.5 12.2Q6.6 11.2 9.4 11.9V15.4Q6.6 14.7 4.5 15.7Q2.4 14.7-.4 15.4Z"/><path class="m-w" d="M.1 12.2Q2.5 11.6 4.4 12.5V15.2Q2.5 14.4.1 15Z"/><path class="m-w" d="M8.9 12.2Q6.5 11.6 4.6 12.5V15.2Q6.5 14.4 8.9 15Z"/><path class="m-line" d="M1 13h2.4M1 13.9h2.4M5.6 13H8M5.6 13.9H8"/><path class="m-w m-page" d="M8.9 12.2Q6.5 11.6 4.6 12.5V15.2Q6.5 14.4 8.9 15Z"/></g>' +
    '<g class="m-joy"><path d="M1.3 11.6L2.5 10.4 3.7 11.6M5.3 11.6L6.5 10.4 7.7 11.6"/></g>' +
    '<g class="m-blush"><ellipse cx="1.4" cy="12.8" rx=".9" ry=".5"/><ellipse cx="7.6" cy="12.8" rx=".9" ry=".5"/></g>' +
    '<ellipse class="m-mouth" cx="4.5" cy="12.9" rx=".9" ry=".8"/>' +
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
  const HEART = "M0 1.3Q-2-.1-1.5-1.1T0-.7Q1-2 1.5-1.1T0 1.3Z";
  const SPARK = "M0-1.3L.3-.3 1.3 0 .3.3 0 1.3-.3.3-1.3 0-.3-.3Z";
  const vars = (o) => ' style="' + Object.keys(o).map((k) => "--" + k + ":" + o[k]).join(";") + '"';
  const FX2 =
    '<g class="m-hearts"><g transform="translate(3.4 -13)"><path d="' + HEART + '"/></g><g transform="translate(-4 -11)"><path d="' + HEART + '"/></g><g transform="translate(.4 -17)"><path d="' + HEART + '"/></g></g>' +
    '<g class="m-idea" transform="translate(0 -19)"><path class="m-ray" d="M0-3V-4M2.6-1.6L3.4-2.2M-2.6-1.6L-3.4-2.2M3 .8H4M-3 .8H-4"/><circle r="1.9"/><rect x="-.8" y="1.6" width="1.6" height="1.2" rx=".3"/></g>' +
    '<g class="m-spk"><g transform="translate(5 -12)"><path d="' + SPARK + '"/></g><g transform="translate(-5.4 -9)"><path d="' + SPARK + '"/></g><g transform="translate(-3 -16)"><path d="' + SPARK + '"/></g></g>' +
    '<path class="m-sweat" d="M4.6-8.4Q3.8-7 4.6-6.6T5.2-7.4Z"/>' +
    '<g class="m-ball"><path class="m-str" d="M0-15Q.8-17.5 0-20"/><path class="m-bl" d="M0-20Q-4.2-23-3.6-26.4T0-30 3.6-26.4 0-20Z"/><path class="m-gl" d="M-2-27.6Q-1.6-28.6-.8-28.8"/></g>' +
    '<g class="m-jug"><rect x="-.8" y="-.8" width="1.6" height="1.6"/><rect x="-.8" y="-.8" width="1.6" height="1.6"/><rect x="-.8" y="-.8" width="1.6" height="1.6"/></g>';
  // Confettis : un éventail de petits carrés, chacun sa direction.
  const CONF = '<g class="m-conf" transform="translate(0 -13)">' + [[-9, -8, 1], [-6, -12, 2], [-3, -10, 3], [0, -14, 4], [3, -11, 5], [6, -12, 1], [9, -7, 2], [-11, -3, 3], [11, -4, 4], [-4, -6, 5], [5, -7, 3], [1, -8, 2]]
    .map(([x, y, c], i) => '<rect class="c' + c + '" x="-.5" y="-.35" width="1" height=".7"' + vars({ x: x + "px", y: y + "px", r: (i % 2 ? 420 : -360) + "deg" }) + "/>").join("") + "</g>";
  // Au sol (ne monte pas avec le saut) : ombre, drapeau, ondes du pied,
  // poussière, traits de vitesse, planche, lit.
  const GROUND = '<g class="m-dust">' + [[-2.6, -5], [-1.2, -3], [1.2, 3], [2.6, 5]].map(([x, d]) => '<circle cx="' + x + '" cy="-.5" r="1"' + vars({ x: d + "px" }) + "/>").join("") + "</g>" +
    '<path class="m-wind" d="M-7.4-9.4h-3.4M-6.8-6.4h-5M-7.4-3.4h-2.8"/>' +
    '<g class="m-board"><rect x="-5.4" y="-1.5" width="10.8" height=".9" rx=".45"/><circle cx="-3.3" cy="-.3" r=".65"/><circle cx="3.3" cy="-.3" r=".65"/></g>' +
    '<path class="m-ropeb" d="M-5.2-6.6Q-6 0 0 .3T5.2-6.6"/>' +
    '<g class="m-moon" transform="translate(8.4 -15)"><path d="M0-2.4A2.6 2.6 0 1 0 2.3 1.2 2.2 2.2 0 0 1 0-2.4Z"/></g><rect class="m-pillow" x="-9.6" y="-2.6" width="6.4" height="2.6" rx="1.1"/>' +
    '<text class="m-zz a" x="-2" y="-9.6">z</text><text class="m-zz b" x="-.4" y="-10.6">z</text>' +
    '<ellipse class="m-shd" cx="0" cy=".2" rx="3.2" ry=".5"/>' +
    '<g class="m-gr"><ellipse rx="3" ry=".6"/><ellipse rx="3" ry=".6"/></g>' +
    '<g class="m-flag" transform="translate(5.6 0)"><path class="m-pole" d="M0 0V-17"/><path class="m-cloth" d="M.2-16.8h4.4l-1 1.6 1 1.6H.2z"/></g>';
  const MARKUP = GROUND +
    '<g class="m-jump"><g class="m-lift"><g class="m-lean"><g class="m-bob"><g class="m-pull">' + VIEW_FRONT + VIEW_PROFILE + FX + FX2 + "</g></g></g></g></g>" +
    '<path class="m-ropef" d="M-5.2-6.6Q-6 0 0 .3T5.2-6.6"/><path class="m-cover" d="M4.3 0V-8.2Q4.3-9.6 5.6-9.6H7.6Q9.4-9.6 9.4-7.6V0Z"/>' + CONF;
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
    if (opts.playful !== false) box.addEventListener("click", () => play(box, pick(["hop", "wink", "wave", "up", "flip", "spin", "laugh", "love", "tada"])));
    if (opts.greet) requestAnimationFrame(() => (Array.isArray(opts.greet) ? scene(box, opts.greet) : play(box, opts.greet)));
    return box;
  }

  // ---------------------------------------------------------------- gestes
  const pick = (l) => l[Math.floor(Math.random() * l.length)];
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
  // Se tourner : un petit pivot plutôt qu'un changement d'image.
  function turn(b, v) {
    if (b.dataset.v === v) return;
    b.dataset.v = v;
    on(b, "m-turn", false); void b.offsetWidth; on(b, "m-turn");
    setTimeout(() => on(b, "m-turn", false), 180);
  }
  // Un nuage de poussière aux pieds (réception, départ en trombe, freinage).
  function dust(b) { on(b, "m-dusty", false); void b.offsetWidth; on(b, "m-dusty"); setTimeout(() => on(b, "m-dusty", false), 520); }
  // Déplacement en ligne droite (op : opacité d'arrivée, facultative).
  // b._held : tenu par le pointeur (balade), les déplacements sont ignorés.
  // soft : ce déplacement peut s'arrêter en route (b._cut) sans laisser le corps
  // dans le vide : marche, démarches, escalade.
  async function moveTo(b, x, y, ms, ease, op, soft) {
    if (b._held) return;
    ms = Math.max(0, Math.round(ms));
    b.style.transition = "transform " + ms + "ms " + (ease || "linear") + ", opacity " + Math.min(ms, 260) + "ms";
    b._x = x; b._y = y;
    b.style.transform = "translate(" + x + "px," + y + "px)";
    if (op !== undefined) b.style.opacity = String(op);
    if (!soft || !b._cut) { await sleep(ms); return; }
    for (const t0 = Date.now(); Date.now() - t0 < ms;) {
      await sleep(Math.min(70, Math.max(1, ms - (Date.now() - t0))));
      if (b._held) return;
      if (b._cut()) { // figé là où il est vraiment
        const now = new DOMMatrix(getComputedStyle(b).transform);
        place(b, now.m41, now.m42);
        return;
      }
    }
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
    const free = Math.min(y0, y) - (o.height || Math.max(b._cell * 7, Math.abs(x - x0) * 0.25));
    const peak = b._minY ? Math.max(free, Math.min(y0, y, b._minY())) : free; // sans toucher le haut de l'écran
    if (Math.abs(x - x0) > 1) turn(b, "f");
    await limbs(b, true);
    // L'élan : il se ramasse, puis se détend.
    if (!o.quick) { on(b, "m-crouch"); await sleep(130); on(b, "m-crouch", false); }
    on(b, "m-air");
    // Grand saut : parfois un salto au passage.
    const flip = o.flip || (ms > 520 && peak === free && Math.random() < 0.22);
    if (flip) { b.style.setProperty("--m-fd", (x < x0 ? -360 : 360) + "deg"); b.style.setProperty("--m-ft", ms + "ms"); on(b, "m-salto"); }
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
    on(b, "m-air", false); on(b, "m-salto", false);
    dust(b);
    on(b, "m-land"); await sleep(320); on(b, "m-land", false);
  }
  async function rest(b) { turn(b, "f"); await sleep(120); await limbs(b, false); }
  async function gesture(b, cls, ms, after) { b.dataset.v = "f"; await limbs(b, true); on(b, cls); await sleep(ms); on(b, cls, false); await sleep(after || 200); await limbs(b, false); }
  async function point(b, v) { turn(b, v); await limbs(b, true); on(b, "m-point"); await sleep(1000); on(b, "m-point", false); await sleep(200); await rest(b); }
  // Geste sans membres (les yeux, la tête).
  async function face(b, cls, ms) { b.dataset.v = "f"; on(b, cls); await sleep(ms); on(b, cls, false); }

  // Styles de danse : chacun est une pose durable (« d-disco »…), tenue tant
  // que la musique joue.
  const DANCES = ["groove", "disco", "robot", "twist", "rock", "wave", "shuffle", "floss", "top", "kick", "pogo"];

  const MOVES = {
    // Acrobaties
    async flip(b) { b.style.setProperty("--m-fd", (Math.random() < 0.5 ? -360 : 360) + "deg"); await gesture(b, "m-flip", 950, 0); dust(b); },
    async spin(b) { await limbs(b, true); on(b, "m-spin"); for (let i = 0; i < 9; i++) { b.dataset.v = ["R", "f", "L"][i % 3]; await sleep(75 + i * 6); } b.dataset.v = "f"; on(b, "m-spin", false); on(b, "m-tilt"); await sleep(260); on(b, "m-tilt", false); await limbs(b, false); },
    // Joies
    async tada(b) { await gesture(b, "m-tada", 1500, 150); },
    async cheer(b) { b.dataset.v = "f"; await limbs(b, true); on(b, "m-joyful"); on(b, "m-party-on"); for (let i = 0; i < 3; i++) { on(b, "m-hop"); await sleep(800); on(b, "m-hop", false); dust(b); if (i === 1) { on(b, "m-party-on", false); void b.offsetWidth; on(b, "m-party-on"); } await sleep(40); } on(b, "m-party-on", false); on(b, "m-joyful", false); await limbs(b, false); },
    async love(b) { b.dataset.v = "f"; on(b, "m-joyful"); on(b, "m-love"); await sleep(2100); on(b, "m-love", false); on(b, "m-joyful", false); },
    async laugh(b) { b.dataset.v = "f"; await limbs(b, true); on(b, "m-joyful"); on(b, "m-laugh"); await sleep(1700); on(b, "m-laugh", false); on(b, "m-joyful", false); await limbs(b, false); },
    // Politesses
    bow: (b) => gesture(b, "m-bow", 1400, 150),
    salute: (b) => gesture(b, "m-salute", 1300, 150),
    no: (b) => face(b, "m-no", 900),
    // Petites choses de la vie
    async sneeze(b) { b.dataset.v = "f"; await limbs(b, true); on(b, "m-atchoo"); await sleep(1500); dust(b); await sleep(500); on(b, "m-atchoo", false); await limbs(b, false); await face(b, "m-wink", 500); },
    shiver: (b) => gesture(b, "m-shiver", 1600, 150),
    idea: (b) => gesture(b, "m-eureka", 1700, 150),
    phew: (b) => gesture(b, "m-phew", 1500, 150),
    async glance(b) { for (const v of [-0.62, 0.62, 0]) { b.style.setProperty("--m-lx", v + "px"); await sleep(v ? 620 : 200); } },
    hop: (b) => gesture(b, "m-hop", 800, 160),
    async happy(b) { b.dataset.v = "f"; await limbs(b, true); for (let i = 0; i < 2; i++) { on(b, "m-hop"); await sleep(800); on(b, "m-hop", false); await sleep(60); } await limbs(b, false); },
    wink: (b) => face(b, "m-wink", 900),
    wave: (b) => gesture(b, "m-wave", 1600, 220),
    up: (b) => gesture(b, "m-pointup", 1200, 250),
    click: (b) => gesture(b, "m-pointup", 850, 200),
    left: (b) => point(b, "L"),
    right: (b) => point(b, "R"),
    nod: (b) => face(b, "m-nod", 420),
    yawn: (b) => gesture(b, "m-yawn", 2000, 150),
    stretch: (b) => gesture(b, "m-stretch", 1300, 150),
    startle: (b) => gesture(b, "m-startle", 900, 120),
    splat: (b) => face(b, "m-splat", 900),
    dizzy: (b) => face(b, "m-dizzy", 2300),
    puzzled: (b) => gesture(b, "m-puzzled", 1900, 150),
    async dance(b) { pose(b, "d-" + pick(DANCES)); await sleep(3300); pose(b, null); await limbs(b, false); },
    stomp: (b) => gesture(b, "m-stomp", 1000, 120),
    async catch(b) { b.dataset.v = "f"; await limbs(b, true); on(b, "m-reach"); on(b, "m-catch"); await sleep(1500); on(b, "m-catch", false); on(b, "m-reach", false); await sleep(150); await MOVES.hop(b); },
    async sulk(b) { b.dataset.v = Math.random() < 0.5 ? "L" : "R"; on(b, "m-sulk"); await sleep(2000); on(b, "m-sulk", false); b.dataset.v = "f"; },
  };
  async function walkBy(b, dx, run) {
    if (!dx) return;
    turn(b, dx > 0 ? "R" : "L");
    await limbs(b, true);
    const far = Math.abs(dx) / b._cell;
    if (run && far > 9) { // départ en trombe : les pattes d'abord, le corps ensuite
      on(b, "m-run"); on(b, "m-spot"); dust(b); await sleep(200); on(b, "m-spot", false);
    }
    on(b, run ? "m-run" : "m-walk");
    await moveTo(b, b._x + dx, b._y, far * (run ? 32 : 80) + (run ? 0 : 60), run ? "cubic-bezier(.25,.1,.8,.95)" : "cubic-bezier(.3,.18,.7,.82)", undefined, true);
    on(b, "m-run", false); on(b, "m-walk", false);
    if (run && far > 9) { on(b, "m-skid"); dust(b); await sleep(260); on(b, "m-skid", false); }
    await sleep(100);
  }
  // Autres façons d'avancer : à reculons sur la lune, sur la pointe des
  // pieds, en roulade, sur une planche.
  const GAITS = { moon: ["m-moon-w", 95, "linear"], tiptoe: ["m-tip", 130, "linear"], roll: ["m-roll", 42, "cubic-bezier(.3,.1,.6,1)"], skate: ["m-skate", 30, "cubic-bezier(.3,.2,.4,1)"] };
  async function gait(b, name, dx) {
    const g = GAITS[name];
    if (!g || !dx) return;
    const right = dx > 0;
    turn(b, name === "moon" ? (right ? "L" : "R") : right ? "R" : "L");
    await limbs(b, true);
    const far = Math.abs(dx) / b._cell, ms = Math.max(500, far * g[1]);
    if (name === "roll") { b.style.setProperty("--m-rd", (right ? 1 : -1) * 360 * Math.max(1, Math.round(far / 22)) + "deg"); b.style.setProperty("--m-rt", ms + "ms"); }
    if (name === "skate") { on(b, "m-crouch"); await sleep(140); on(b, "m-crouch", false); }
    on(b, g[0]);
    await moveTo(b, b._x + dx, b._y, ms, g[2], undefined, true);
    on(b, g[0], false);
    if (name === "roll") { on(b, "m-tilt"); await sleep(260); on(b, "m-tilt", false); }
    await sleep(80);
  }
  async function climbBy(b, v, px, stay) {
    b.dataset.v = v === "L" ? "L" : "R";
    await limbs(b, true);
    const y0 = b._y;
    on(b, "m-climb");
    await moveTo(b, b._x, y0 - px, px / b._cell * (stay ? 75 : 165), "linear", undefined, stay);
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
  // Derrière un rebord : descendu de d px, seul ce qui dépasse au-dessus du
  // rebord (hauteur y) est dessiné. C'est ainsi qu'il arrive et repart, sans
  // jamais apparaître ni s'effacer au milieu de l'écran.
  async function behind(b, x, y, d, ms, ease) {
    if (b._held) { b.style.clipPath = ""; await sleep(ms || 0); return; }
    ease = ease || "ease-in-out";
    b.style.transition = ms ? "transform " + ms + "ms " + ease + ", clip-path " + ms + "ms " + ease : "none";
    b._x = x; b._y = y + d;
    b.style.transform = "translate(" + x + "px," + (y + d) + "px)";
    b.style.clipPath = "inset(-400% -400% " + (d + (d > 0 ? b._cell * 0.4 : -b._cell * 4)).toFixed(1) + "px -400%)";
    void b.offsetWidth;
    await sleep(ms || 0);
  }
  const armsTo = (b, k) => b.style.setProperty("--m-haul", k);
  // Il se hisse : les mains agrippent le bord, le corps suit, les bras se plient.
  async function haul(b, move) {
    const s = b._cell * VB[3];
    on(b, "m-haul"); armsTo(b, 1);
    await sleep(420);
    armsTo(b, 0.12);
    await move(s * 0.5, 620, "cubic-bezier(.4,.1,.4,1)");
    await sleep(140);
    on(b, "m-reach", false); on(b, "m-haul", false);
    await move(0, 260, "cubic-bezier(.3,.6,.4,1)");
    on(b, "m-land"); await sleep(320); on(b, "m-land", false);
    await limbs(b, false);
  }
  // Arrivée par l'arrière d'un rebord : deux mains dépassent, puis il se hisse.
  async function hoist(b, x, y) {
    const s = b._cell * VB[3], arms = b._cell * 19.6;
    b.dataset.v = "f";
    on(b, "m-on"); on(b, "m-reach"); armsTo(b, 1);
    b.style.opacity = "1";
    try {
      await behind(b, x, y, arms + s * 0.3, 0);
      await behind(b, x, y, arms, 260, "ease-out");
      await haul(b, (d, ms, ease) => behind(b, x, y, d, ms, ease));
    } finally { b.style.clipPath = ""; }
  }
  // D'un bloc à celui du dessus : il saute, s'accroche à son bord, se hisse.
  async function scale(b, x, y) {
    const arms = b._cell * 19.6, up = Math.max(0, b._y - (y + arms));
    turn(b, "f"); await limbs(b, true);
    on(b, "m-crouch"); await sleep(130); on(b, "m-crouch", false);
    on(b, "m-reach"); armsTo(b, 1);
    await moveTo(b, x, y + arms, 220 + Math.sqrt(up) * 18, "cubic-bezier(.2,.7,.4,1)");
    await haul(b, (d, ms, ease) => moveTo(b, x, y + d, ms, ease));
  }
  // Caché derrière un rebord : la pointe, puis les yeux, un regard de chaque
  // côté, et il saute dessus.
  async function peek(b, x, y) {
    const s = b._cell * VB[3];
    turn(b, "f");
    b.style.opacity = "1";
    try {
      await behind(b, x, y, s * 1.3, 0);
      await behind(b, x, y, s * 0.62, 420, "cubic-bezier(.2,.8,.3,1)"); // la pointe
      await sleep(500);
      await behind(b, x, y, s * 0.2, 380, "cubic-bezier(.2,.8,.3,1.2)"); // les yeux
      await MOVES.glance(b);
      await behind(b, x, y, s * 0.55, 160, "ease-in");
      await behind(b, x, y, -s * 0.45, 200, "cubic-bezier(.2,.7,.4,1)"); // et hop
      await behind(b, x, y, 0, 160, "cubic-bezier(.6,0,1,1)");
    } finally { b.style.clipPath = ""; }
    dust(b);
    on(b, "m-land"); await sleep(320); on(b, "m-land", false);
  }
  // Départ : il se laisse glisser derrière le rebord. Reste caché à la fin.
  async function duck(b, x, y) {
    const s = b._cell * VB[3];
    turn(b, "f"); await limbs(b, false);
    await behind(b, x, y, 0.01, 0);
    await behind(b, x, y, s * 0.35, 260, "cubic-bezier(.4,0,.6,1)");
    await sleep(260);
    await behind(b, x, y, s * 1.4, 300, "cubic-bezier(.5,0,1,1)");
    if (!b._held) b.style.opacity = "0";
    b.style.clipPath = "";
  }
  // Arrivée en ballon : il descend en se balançant, puis lâche le fil.
  async function floatTo(b, x, y, from) {
    place(b, x, from, 1);
    pose(b, "balloon");
    await moveTo(b, x, y, Math.min(5200, 1400 + (y - from) * 7), "cubic-bezier(.35,.3,.4,1)");
    pose(b, null);
    on(b, "m-land"); dust(b); await sleep(320); on(b, "m-land", false);
  }
  // Arrivée par le haut : il tombe, bras en l'air, et s'écrase un peu.
  async function drop(b, x, y, from) {
    place(b, x, from, 1);
    b.dataset.v = "f";
    on(b, "m-on"); on(b, "m-fall");
    await moveTo(b, x, y, Math.min(700, 180 + Math.sqrt(Math.max(0, y - from)) * 26), "cubic-bezier(.5,0,1,1)");
    on(b, "m-fall", false);
    dust(b);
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
  // Jusqu'où monte la tête (en hauteurs de corps) quand le geste saute ou lève
  // les bras haut. Là où la place manque (b._room, au même format), un geste
  // plus calme le remplace : il n'est jamais coupé par le haut de l'écran.
  const REACH = { flip: 1.75, stomp: 1.48, hop: 1.42, happy: 1.42, cheer: 1.42, click: 1.42, up: 1.42, stretch: 1.42, catch: 1.42, idea: 1.34, startle: 1.34,
    "d-pogo": 1.55, "d-groove": 1.33, phone: 1.65, rope: 1.7, zen: 1.56, tunes: 1.45, pad: 1.48, juggle: 1.5, flag: 1.48 };
  const CALM = { flip: "spin", stomp: "nod", hop: "nod", happy: "laugh", cheer: "laugh", click: "nod", up: "nod", stretch: "yawn", catch: "nod", idea: "wink", startle: "shiver",
    "d-pogo": "d-shuffle", "d-groove": "d-disco", phone: "read", rope: "yoyo", zen: "sit", pad: "yoyo", juggle: "yoyo", flag: "sit" };
  function low(b, k) {
    if (!REACH[k] || !b._room) return k;
    return REACH[k] + 0.04 > b._room() ? CALM[k] || k : k;
  }
  // Une étape de scène : "hop", "walk:60", "run:-80", "home", "climb:R:40", "hang", "wait:500".
  async function step(b, s) {
    let [k, a, c] = String(s).split(":");
    k = low(b, k);
    if (MOVES[k]) return MOVES[k](b);
    if (k === "walk" || k === "run") { await walkBy(b, Number(a) || 0, k === "run"); return rest(b); }
    if (GAITS[k]) { await gait(b, k, Number(a) || 0); return rest(b); }
    if (k === "pose") { pose(b, a); await sleep(Number(c) || 2600); pose(b, null); return limbs(b, false); }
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
    if (p) p = low(b, p);
    if (p) { b.dataset.pose = p; b.dataset.v = "f"; on(b, "m-on"); } else { delete b.dataset.pose; if (!b._busy) on(b, "m-on", false); }
    if (p === "nap" || p === "bed") mood(b, "sleep"); else if (b.dataset.mood === "sleep") mood(b, "idle");
  }
  // La tenue du moment : bonnet de nuit, bonnet de Noël, chapeau du Nouvel An
  // ou d'Halloween, écharpe l'hiver, lunettes les après-midi d'été.
  function outfit(d) {
    d = d || new Date();
    const h = d.getHours(), mo = d.getMonth() + 1, j = d.getDate();
    if (h >= 22 || h < 6) return "cap";
    if (mo === 12 && j >= 18 && j <= 26) return "santa";
    if ((mo === 12 && j === 31) || (mo === 1 && j === 1)) return "party";
    if (mo === 10 && j === 31) return "witch";
    if (mo === 12 || mo <= 2) return "scarf";
    if ((mo === 7 || mo === 8) && h >= 11 && h < 18) return "shades";
    return null;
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
.mascot .m-eye { fill: var(--m-ink); shape-rendering: crispEdges; transform-box: fill-box; transform-origin: 50% 100%; animation: mq-blink 13s infinite; }
.mascot .m-eyeR { animation-delay: .03s; }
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
.mascot .m-party, .mascot .m-witch, .mascot .m-crown, .mascot .m-scarf, .mascot .m-shades, .mascot .m-tunes, .mascot .m-book, .mascot .m-joy, .mascot .m-blush, .mascot .m-mouth, .mascot .m-hearts, .mascot .m-idea, .mascot .m-spk, .mascot .m-sweat, .mascot .m-ball, .mascot .m-jug, .mascot .m-conf, .mascot .m-dust, .mascot .m-wind, .mascot .m-board, .mascot .m-ropeb, .mascot .m-ropef, .mascot .m-moon, .mascot .m-pillow, .mascot .m-zz, .mascot .m-cover { display: none; }
.mascot .m-pc { fill: #ffd23f; stroke: var(--m-ink); stroke-opacity: .45; stroke-width: .2; }
.mascot .m-pl { fill: none; stroke: #e0457b; stroke-width: .6; }
.mascot .m-pp { fill: #e0457b; }
.mascot .m-witch path, .mascot .m-witch ellipse { fill: #4b3a78; stroke: var(--m-ink); stroke-opacity: .45; stroke-width: .2; }
.mascot .m-witch .m-wb { fill: none; stroke: #ffd23f; stroke-opacity: 1; stroke-width: .6; }
.mascot .m-crown path { fill: #ffd23f; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-crown circle { fill: #e0457b; }
.mascot .m-scarf rect, .mascot .m-scarf path { fill: #2f8f83; stroke: var(--m-ink); stroke-opacity: .4; stroke-width: .2; }
.mascot .m-sct { transform-box: fill-box; transform-origin: 50% 0; animation: mq-flap 2.6s ease-in-out infinite; }
.mascot .m-shades rect { fill: #1b1a1d; }
.mascot .m-shades path { stroke: #1b1a1d; stroke-width: .5; }
.mascot .m-tunes path { fill: none; stroke: #d9d4ca; stroke-width: .8; }
.mascot .m-tunes rect { fill: #3f5bd8; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-bc { fill: #a5432d; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-page { transform-box: fill-box; transform-origin: 0 50%; stroke: #8f8a80; stroke-width: .12; }
.mascot .m-joy path { fill: none; stroke: var(--m-ink); stroke-width: .75; stroke-linecap: square; }
.mascot .m-blush { fill: #ff4d6d; opacity: .55; }
.mascot .m-mouth { fill: var(--m-ink); transform-box: fill-box; transform-origin: 50% 0; }
.mascot .m-hearts path { fill: #ff4d6d; stroke: var(--m-ink); stroke-opacity: .4; stroke-width: .15; opacity: 0; transform-box: fill-box; transform-origin: center; }
.mascot .m-idea { fill: #ffd23f; stroke: var(--m-ink); stroke-opacity: .45; stroke-width: .2; }
.mascot .m-idea rect { fill: #b9b3a8; }
.mascot .m-idea .m-ray { fill: none; stroke: #ffd23f; stroke-opacity: 1; stroke-width: .4; stroke-linecap: round; }
.mascot .m-spk path { fill: #ffd23f; stroke: var(--m-ink); stroke-opacity: .35; stroke-width: .12; opacity: 0; transform-box: fill-box; transform-origin: center; }
.mascot .m-sweat { fill: #8fd0ff; stroke: var(--m-ink); stroke-opacity: .4; stroke-width: .12; }
.mascot .m-str { fill: none; stroke: #8f8a80; stroke-width: .22; }
.mascot .m-bl { fill: #e0457b; stroke: var(--m-ink); stroke-opacity: .45; stroke-width: .2; }
.mascot .m-gl { fill: none; stroke: #fff; stroke-opacity: .8; stroke-width: .5; stroke-linecap: round; }
.mascot .m-jug rect { fill: #ffd23f; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-jug rect + rect { fill: #3f5bd8; }
.mascot .m-jug rect + rect + rect { fill: #2f8f83; }
.mascot .m-conf rect { opacity: 0; transform-box: fill-box; transform-origin: center; }
.mascot .c1 { fill: #ff6a13; } .mascot .c2 { fill: #ffd23f; } .mascot .c3 { fill: #3f5bd8; } .mascot .c4 { fill: #2f8f83; } .mascot .c5 { fill: #e0457b; }
.mascot .m-dust circle { fill: currentColor; opacity: 0; transform-box: fill-box; transform-origin: center; }
.mascot .m-wind { fill: none; stroke: currentColor; stroke-width: .4; stroke-linecap: round; stroke-dasharray: 3 1.4; }
.mascot .m-board rect { fill: #3f5bd8; stroke: var(--m-ink); stroke-opacity: .5; stroke-width: .2; }
.mascot .m-board circle { fill: #2c2a2f; stroke: #d9d4ca; stroke-width: .25; }
.mascot .m-ropeb, .mascot .m-ropef { fill: none; stroke: #3f8fd8; stroke-width: .45; stroke-linecap: round; transform-origin: 0 -6.6px; }
.mascot .m-moon path { fill: #ffe08a; }
.mascot .m-pillow { fill: #f2eee6; stroke: var(--m-ink); stroke-opacity: .4; stroke-width: .2; }
.mascot .m-cover { fill: #3f5bd8; stroke: var(--m-ink); stroke-opacity: .45; stroke-width: .2; transform-box: fill-box; transform-origin: 50% 100%; }
.mascot .m-zz { font: 700 3.4px/1 system-ui, sans-serif; fill: currentColor; opacity: 0; }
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
.mascot[data-hat="cap"] .m-cap, .mascot[data-hat="santa"] .m-cap, .mascot[data-carry="sheet"] .m-sheet, .mascot[data-hat="party"] .m-party, .mascot[data-hat="witch"] .m-witch, .mascot[data-hat="crown"] .m-crown, .mascot[data-hat="scarf"] .m-scarf, .mascot[data-hat="shades"] .m-shades { display: inline; }
.mascot[data-hat="santa"] .m-cap path { fill: #d5303a; }
.mascot .m-cap { transition: none; }
.mascot.m-run .m-cap > path, .mascot.m-skate .m-cap > path { transform-origin: 0 2px; animation: mq-flap .25s ease-in-out infinite; }
.mascot.m-run .m-sct, .mascot[data-pose="d-groove"] .m-sct { animation-duration: .3s; }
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
/* Poses ajoutées : course sur place, lecture, jonglage, corde à sauter,
   méditation, dodo au lit, ballon, casque. */
.mascot.m-spot .m-lean { transform: none !important; }
.mascot[data-pose="run"] .m-vf .m-leg.l { animation: mq-trot .26s ease-in-out infinite alternate; }
.mascot[data-pose="run"] .m-vf .m-leg.r { animation: mq-trot .26s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="run"] .m-vf .m-arm.l { animation: mq-pump .26s ease-in-out infinite alternate; }
.mascot[data-pose="run"] .m-vf .m-arm.r { animation: mq-pumpr .26s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="run"] .m-bob { animation: mq-bobr .13s ease-in-out infinite alternate; }
.mascot[data-pose="run"] .m-lean { animation: mq-sway .52s ease-in-out infinite; }
.mascot.m-tired .m-sweat { display: inline; animation: mq-sweat 1.1s ease-in infinite; }
.mascot[data-pose="read"] .m-lift, .mascot[data-pose="zen"] .m-lift, .mascot[data-pose="bed"] .m-lift { transform: none; }
.mascot[data-pose="read"] .m-book { display: inline; transform: translateY(.7px); }
.mascot[data-pose="read"] .m-page { animation: mq-page 4.2s ease-in-out infinite; }
.mascot[data-pose="read"] .m-eyes { transform: none; animation: mq-read 2.1s ease-in-out infinite; }
.mascot[data-pose="read"] .m-vf .m-arm.l { transform: rotate(-22deg) scale(.7); }
.mascot[data-pose="read"] .m-vf .m-arm.r { transform: rotate(22deg) scale(.7); }
.mascot[data-pose="read"] .m-vf .m-leg.l { animation: mq-swing 2.2s ease-in-out infinite alternate; }
.mascot[data-pose="read"] .m-vf .m-leg.r { animation: mq-swing 2.2s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="juggle"] .m-jug { display: inline; }
.mascot[data-pose="juggle"] .m-jug rect { animation: mq-jug 1.5s linear infinite; }
.mascot[data-pose="juggle"] .m-jug rect + rect { animation-delay: -.5s; }
.mascot[data-pose="juggle"] .m-jug rect + rect + rect { animation-delay: -1s; }
.mascot[data-pose="juggle"] .m-vf .m-arm.l { animation: mq-toss .375s ease-in-out infinite alternate; }
.mascot[data-pose="juggle"] .m-vf .m-arm.r { animation: mq-tossr .375s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="juggle"] .m-eyes { transform: none; animation: mq-follow .75s ease-in-out infinite alternate; }
.mascot[data-pose="juggle"] .m-lean { animation: mq-sway 1.5s ease-in-out infinite; }
.mascot[data-pose="rope"] .m-ropeb { display: inline; animation: mq-ropeb .62s linear infinite; }
.mascot[data-pose="rope"] .m-ropef { display: inline; animation: mq-ropef .62s linear infinite; }
.mascot[data-pose="rope"] .m-jump { animation: mq-skip .62s cubic-bezier(.3, 0, .4, 1) infinite; }
.mascot[data-pose="rope"] .m-shd { animation: mq-shadow .62s ease-in-out infinite; }
.mascot[data-pose="rope"] .m-vf .m-arm.l { animation: mq-crank .155s linear infinite alternate; }
.mascot[data-pose="rope"] .m-vf .m-arm.r { animation: mq-crankr .155s linear infinite alternate; }
.mascot[data-pose="zen"] .m-jump { animation: mq-float 3.4s ease-in-out infinite; }
.mascot[data-pose="zen"] .m-shd { animation: mq-shadow 3.4s ease-in-out infinite; }
.mascot[data-pose="zen"] .m-eye { animation: none; transform: scaleY(.22); }
.mascot[data-pose="zen"] .m-vf .m-leg.l { transform: rotate(-62deg); }
.mascot[data-pose="zen"] .m-vf .m-leg.r { transform: rotate(62deg); }
.mascot[data-pose="zen"] .m-vf .m-arm.l { transform: rotate(24deg); }
.mascot[data-pose="zen"] .m-vf .m-arm.r { transform: rotate(-24deg); }
.mascot[data-pose="zen"] .m-spk { display: inline; }
.mascot[data-pose="zen"] .m-spk path { animation: mq-twinkle 3s ease-in-out infinite; }
.mascot[data-pose="zen"] .m-spk g + g path { animation-delay: 1s; }
.mascot[data-pose="zen"] .m-spk g + g + g path { animation-delay: 2s; }
.mascot[data-pose="bed"] .m-lean { transform-box: view-box; transform-origin: 0 0; transform: translate(7px, -4.4px) rotate(-90deg); transition: transform .7s cubic-bezier(.4, 0, .3, 1); }
.mascot[data-pose="bed"] .m-pillow, .mascot[data-pose="bed"] .m-cover, .mascot[data-pose="bed"] .m-moon, .mascot[data-pose="bed"] .m-zz { display: inline; }
.mascot[data-pose="bed"] .m-cover { animation: mq-cover 4.4s ease-in-out infinite; }
.mascot[data-pose="bed"] .m-bob, .mascot[data-pose="bed"] .m-z { animation: none; }
.mascot[data-pose="bed"] .m-vf .m-grow { opacity: 0; }
.mascot[data-pose="bed"] .m-eyes { transform: translate(0, -.9px); }
.mascot[data-pose="bed"] .m-moon path { animation: mq-rise 1.4s ease-out both; }
.mascot[data-pose="bed"] .m-zz.a { animation: mq-z 3.6s ease-out infinite; }
.mascot[data-pose="bed"] .m-zz.b { animation: mq-z 3.6s 1.8s ease-out infinite; }
.mascot[data-pose="balloon"] .m-ball { display: inline; }
.mascot[data-pose="balloon"] .m-lean { transform-box: view-box; transform-origin: 0 -24px; animation: mq-hangs 2.6s ease-in-out infinite; }
.mascot[data-pose="balloon"] .m-vf .m-lg.h { transform: scale(1); }
.mascot[data-pose="balloon"] .m-vf .m-arm, .mascot[data-pose="balloon"] .m-shd { opacity: 0; }
.mascot[data-pose="balloon"] .m-vf .m-leg.l { animation: mq-swing 1.3s ease-in-out infinite alternate; }
.mascot[data-pose="balloon"] .m-vf .m-leg.r { animation: mq-swing 1.3s ease-in-out infinite alternate; }
.mascot[data-pose="tunes"] .m-tunes, .mascot.m-dj .m-tunes { display: inline; }
.mascot[data-pose="tunes"] .m-lean { animation: mq-dance 1.1s ease-in-out infinite; }
.mascot[data-pose="tunes"] .m-bob { animation: mq-beat .55s ease-in-out infinite; }
.mascot[data-pose="tunes"] .m-eye { animation: none; transform: scaleY(.25); }
.mascot[data-pose="tunes"] .m-note.a { animation: mq-note 2.2s ease-out infinite; }
.mascot[data-pose="tunes"] .m-note.b { animation: mq-note 2.2s 1.1s ease-out infinite; }
/* Élan, réception, virages */
.mascot.m-turn .m-pull { animation: mq-turn .18s ease-out; }
.mascot.m-crouch .m-jump { transform-box: fill-box; transform-origin: 50% 100%; transform: scale(1.1, .82); }
.mascot .m-jump { transition: transform .12s ease-out; transform-box: fill-box; transform-origin: 50% 100%; }
.mascot.m-salto .m-lean { transform-box: view-box; transform-origin: 0 -7.5px; transition: none; animation: mq-flip var(--m-ft, .6s) cubic-bezier(.35, .1, .5, 1); }
.mascot.m-dusty .m-dust { display: inline; }
.mascot.m-dusty .m-dust circle { animation: mq-dust .5s ease-out both; }
.mascot.m-skid[data-v="R"] .m-lean { transform: rotate(-13deg); }
.mascot.m-skid[data-v="L"] .m-lean { transform: rotate(13deg); }
.mascot.m-skid .m-leg { transform: rotate(-26deg) !important; }
.mascot.m-tilt .m-lean { animation: mq-settle .26s ease-out; }
.mascot.m-run .m-wind, .mascot.m-skate .m-wind { display: inline; animation: mq-wind .3s linear infinite; }
.mascot.m-spot .m-wind { display: none; }
.mascot[data-v="L"] .m-wind { transform: scale(-1, 1); }
.mascot.m-moon-w .m-leg.l { animation: mq-moon .62s ease-in-out infinite; }
.mascot.m-moon-w .m-leg.r { animation: mq-moon .62s -.31s ease-in-out infinite; }
.mascot.m-moon-w .m-arm.f { animation: mq-aw .62s ease-in-out infinite alternate; }
.mascot.m-moon-w[data-v="R"] .m-lean { transform: rotate(6deg); }
.mascot.m-moon-w[data-v="L"] .m-lean { transform: rotate(-6deg); }
.mascot.m-tip .m-leg.l { animation: mq-lw .55s steps(3, jump-none) infinite alternate; }
.mascot.m-tip .m-leg.r { animation: mq-lw .55s steps(3, jump-none) infinite alternate-reverse; }
.mascot.m-tip .m-arm.f { transform: rotate(-95deg); }
.mascot.m-tip .m-arm.b { transform: rotate(60deg); }
.mascot.m-tip .m-bob { animation: mq-tip .55s ease-in-out infinite; }
.mascot.m-roll .m-lean { transform-box: view-box; transform-origin: 0 -7.5px; transition: none; animation: mq-roll var(--m-rt, .9s) cubic-bezier(.3, .1, .6, 1); }
.mascot.m-roll .m-lift { transform: scale(.86); }
.mascot.m-skate .m-board { display: inline; }
.mascot.m-skate .m-lift { transform: translateY(-3.6px); }
.mascot.m-skate .m-arm.f { transform: rotate(-80deg); }
.mascot.m-skate .m-arm.b { transform: rotate(75deg); }
.mascot.m-skate .m-lean { animation: mq-balance .9s ease-in-out infinite; }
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
.mascot.m-land .m-jump { animation: mq-land .32s ease-out; }
.mascot.m-drag .m-vf .m-lg.h { transform: scale(1); }
.mascot.m-drag .m-vf .m-arm { opacity: 0; }
.mascot.m-drag .m-lean { animation: mq-sway .5s ease-in-out infinite; }
/* Gestes */
.mascot.m-joyful .m-eyes { display: none; }
.mascot.m-joyful .m-joy, .mascot.m-love .m-blush, .mascot.m-love .m-hearts, .mascot.m-laugh .m-mouth, .mascot.m-yawn .m-mouth, .mascot.m-atchoo .m-mouth, .mascot.m-tada .m-spk, .mascot.m-eureka .m-idea, .mascot.m-phew .m-sweat, .mascot.m-party-on .m-conf, .mascot.m-cheer .m-conf { display: inline; }
.mascot.m-joyful[data-v="R"] .m-eyes, .mascot.m-joyful[data-v="L"] .m-eyes { display: inline; }
.mascot.m-party-on .m-conf rect { animation: mq-conf 1.7s cubic-bezier(.15, .6, .5, 1) both; }
.mascot.m-flip .m-jump { animation: mq-leap .95s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-flip .m-lean { transform-box: view-box; transform-origin: 0 -7.5px; transition: none; animation: mq-flip .62s .15s cubic-bezier(.35, .1, .5, 1) both; }
.mascot.m-flip .m-shd { animation: mq-shadow .95s ease-in-out; }
.mascot.m-flip .m-vf .m-arm.l { transform: rotate(140deg); }
.mascot.m-flip .m-vf .m-arm.r { transform: rotate(-140deg); }
.mascot.m-spin .m-jump { transform: translateY(-1.6px); }
.mascot.m-spin .m-arm { transform: rotate(-70deg); }
.mascot.m-tada .m-vf .m-arm.l { transform: rotate(118deg) scale(1.1); }
.mascot.m-tada .m-vf .m-arm.r { transform: rotate(-118deg) scale(1.1); }
.mascot.m-tada .m-jump { animation: mq-tada 1.5s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-tada .m-spk path { animation: mq-twinkle .75s ease-in-out 2; }
.mascot.m-tada .m-spk g + g path { animation-delay: .18s; }
.mascot.m-tada .m-spk g + g + g path { animation-delay: .36s; }
.mascot.m-love .m-hearts path { animation: mq-heart 1.5s ease-out infinite; }
.mascot.m-love .m-hearts g + g path { animation-delay: .4s; }
.mascot.m-love .m-hearts g + g + g path { animation-delay: .8s; }
.mascot.m-love .m-lean { animation: mq-sway 1.05s ease-in-out infinite; }
.mascot.m-laugh .m-jump { animation: mq-laugh .17s ease-in-out infinite alternate; }
.mascot.m-laugh .m-mouth { animation: mq-ha .17s ease-in-out infinite alternate; }
.mascot.m-laugh .m-vf .m-arm.l { transform: rotate(-48deg) scale(.7); }
.mascot.m-laugh .m-vf .m-arm.r { transform: rotate(48deg) scale(.7); }
.mascot.m-yawn .m-mouth { animation: mq-gape 2s ease-in-out; }
.mascot.m-bow .m-jump { animation: mq-bow 1.4s cubic-bezier(.4, 0, .3, 1); }
.mascot.m-bow .m-eye { animation: mq-squint 1.4s; }
.mascot.m-bow .m-vf .m-arm.r { transform: rotate(62deg) scale(.7); }
.mascot.m-bow .m-vf .m-arm.l { transform: rotate(60deg); }
.mascot.m-salute .m-vf .m-arm.r { animation: mq-salute 1.3s cubic-bezier(.2, 1.4, .4, 1); }
.mascot.m-salute .m-jump { animation: mq-attention 1.3s ease-out; }
.mascot.m-no .m-pull { animation: mq-no .9s ease-in-out; }
.mascot.m-atchoo .m-jump { animation: mq-atchoo 2s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-atchoo .m-eye { animation: mq-squint 2s; }
.mascot.m-atchoo .m-mouth { animation: mq-gape 1.5s ease-in both; }
.mascot.m-shiver .m-pull { animation: mq-shiver .08s linear infinite alternate; }
.mascot.m-shiver .m-vf .m-arm.l { transform: rotate(-60deg) scale(.6); }
.mascot.m-shiver .m-vf .m-arm.r { transform: rotate(60deg) scale(.6); }
.mascot.m-eureka .m-idea { animation: mq-idea 1.7s ease-out; }
.mascot.m-eureka .m-jump { animation: mq-startle .5s cubic-bezier(.2, 0, .3, 1); }
.mascot.m-eureka .m-vf .m-arm.r { transform: rotate(-150deg); }
.mascot.m-eureka .m-eyes { transform: translate(0, -.5px); }
.mascot.m-phew .m-vf .m-arm.r { animation: mq-wipe .75s ease-in-out 2; }
.mascot.m-phew .m-eye { animation: none; transform: scaleY(.35); }
.mascot.m-phew .m-sweat { animation: mq-sweat .75s ease-in 2; }
.mascot.m-phew .m-bob { animation: mq-breathe .75s ease-in-out 2; }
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
.mascot.m-yawn .m-bob { animation: mq-yawn 2s ease-in-out; }
.mascot.m-yawn .m-eye, .mascot.m-stretch .m-eye { animation: mq-squint 2s ease-in-out; }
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
.mascot[data-pose="d-groove"] .m-lean { animation: mq-dance .8s ease-in-out infinite; }
.mascot[data-pose="d-groove"] .m-jump { animation: mq-bounce .4s cubic-bezier(.3, 0, .3, 1) infinite; }
.mascot[data-pose="d-groove"] .m-vf .m-arm.l { animation: mq-wavel .4s ease-in-out infinite alternate; }
.mascot[data-pose="d-groove"] .m-vf .m-arm.r { animation: mq-wave .4s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="d-groove"] .m-vf .m-leg.l { animation: mq-lw .4s ease-in-out infinite alternate; }
.mascot[data-pose="d-groove"] .m-vf .m-leg.r { animation: mq-lw .4s ease-in-out infinite alternate; }
.mascot[data-pose="d-groove"] .m-note.a { animation: mq-note 1.6s ease-out infinite; }
.mascot[data-pose="d-groove"] .m-note.b { animation: mq-note 1.6s .8s ease-out infinite; }
.mascot.m-stomp .m-jump { animation: mq-stomp 1s cubic-bezier(.3, 0, .3, 1); }
.mascot.m-stomp .m-gr { display: inline; }
.mascot.m-stomp .m-gr ellipse { animation: mq-ripple .55s ease-out .5s; }
.mascot.m-stomp .m-gr ellipse + ellipse { animation-delay: .62s; }
.mascot.m-catch .m-it { display: inline; animation: mq-catch .75s cubic-bezier(.5, 0, 1, 1) both; }
.mascot.m-sulk .m-eye { animation: none; transform: scaleY(.45); }
.mascot.m-sulk[data-v="R"] .m-lean { transform: rotate(-6deg); }
.mascot.m-sulk[data-v="L"] .m-lean { transform: rotate(6deg); }
/* Danses : un temps toutes les 0,55 s. */
.mascot[data-pose^="d-"] .m-note.a { animation: mq-note 2.2s ease-out infinite; }
.mascot[data-pose^="d-"] .m-note.b { animation: mq-note 2.2s 1.1s ease-out infinite; }
.mascot[data-pose="d-disco"] .m-vf .m-arm.r { animation: mq-disco 1.1s cubic-bezier(.3, 1.5, .5, 1) infinite; }
.mascot[data-pose="d-disco"] .m-vf .m-arm.l { transform: rotate(52deg) scale(.72); }
.mascot[data-pose="d-disco"] .m-pull { animation: mq-hips 1.1s ease-in-out infinite; }
.mascot[data-pose="d-disco"] .m-vf .m-leg.l { animation: mq-tap .55s ease-in-out infinite; }
.mascot[data-pose="d-disco"] .m-shades { display: inline; }
.mascot[data-pose="d-robot"] .m-pull { animation: mq-robot 2.2s steps(1, end) infinite; }
.mascot[data-pose="d-robot"] .m-vf .m-arm.l { transition: none; animation: mq-robotl 2.2s steps(1, end) infinite; }
.mascot[data-pose="d-robot"] .m-vf .m-arm.r { transition: none; animation: mq-robotr 2.2s steps(1, end) infinite; }
.mascot[data-pose="d-robot"] .m-eyes { transition: none; animation: mq-robote 2.2s steps(1, end) infinite; }
.mascot[data-pose="d-twist"] .m-pull { animation: mq-twist .55s ease-in-out infinite alternate; }
.mascot[data-pose="d-twist"] .m-bob { animation: mq-low 2.2s ease-in-out infinite; }
.mascot[data-pose="d-twist"] .m-vf .m-leg { animation: mq-heel .55s ease-in-out infinite alternate; }
.mascot[data-pose="d-twist"] .m-vf .m-arm.l { animation: mq-elbow .55s ease-in-out infinite alternate; }
.mascot[data-pose="d-twist"] .m-vf .m-arm.r { animation: mq-elbowr .55s ease-in-out infinite alternate; }
.mascot[data-pose="d-rock"] .m-bob { animation: mq-bang .275s cubic-bezier(.5, 0, .5, 1) infinite alternate; }
.mascot[data-pose="d-rock"] .m-lean { animation: mq-dance 2.2s ease-in-out infinite; }
.mascot[data-pose="d-rock"] .m-vf .m-arm.l { transform: rotate(142deg); }
.mascot[data-pose="d-rock"] .m-vf .m-arm.r { animation: mq-strum .275s ease-in-out infinite alternate; }
.mascot[data-pose="d-wave"] .m-lean { animation: mq-dance 2.2s ease-in-out infinite; }
.mascot[data-pose="d-wave"] .m-vf .m-arm.l { animation: mq-olal 1.1s ease-in-out infinite alternate; }
.mascot[data-pose="d-wave"] .m-vf .m-arm.r { animation: mq-olar 1.1s ease-in-out infinite alternate; }
.mascot[data-pose="d-wave"] .m-bob { animation: mq-beat .55s ease-in-out infinite; }
.mascot[data-pose="d-shuffle"] .m-jump, .mascot[data-pose="d-shuffle"] .m-shd { animation: mq-side 2.2s ease-in-out infinite; }
.mascot[data-pose="d-shuffle"] .m-vf .m-leg.l { animation: mq-trot .275s ease-in-out infinite alternate; }
.mascot[data-pose="d-shuffle"] .m-vf .m-leg.r { animation: mq-trot .275s ease-in-out infinite alternate-reverse; }
.mascot[data-pose="d-shuffle"] .m-vf .m-arm.l { animation: mq-pump .275s ease-in-out infinite alternate; }
.mascot[data-pose="d-shuffle"] .m-vf .m-arm.r { animation: mq-pumpr .275s ease-in-out infinite alternate; }
.mascot[data-pose="d-floss"] .m-pull { animation: mq-flossb .55s ease-in-out infinite alternate; }
.mascot[data-pose="d-floss"] .m-vf .m-arm.l { animation: mq-flossl .55s ease-in-out infinite alternate; }
.mascot[data-pose="d-floss"] .m-vf .m-arm.r { animation: mq-flossr .55s ease-in-out infinite alternate; }
.mascot[data-pose="d-top"] .m-lean { transform-box: view-box; transform-origin: 0 -7.5px; transform: rotate(180deg); transition: transform .35s cubic-bezier(.3, 1.3, .5, 1); }
.mascot[data-pose="d-top"] .m-lift { transform: none; }
.mascot[data-pose="d-top"] .m-pull { animation: mq-top .55s linear infinite; }
.mascot[data-pose="d-top"] .m-vf .m-leg.l { transform: rotate(38deg); }
.mascot[data-pose="d-top"] .m-vf .m-leg.r { transform: rotate(-38deg); }
.mascot[data-pose="d-top"] .m-vf .m-arm { opacity: 0; }
.mascot[data-pose="d-top"] .m-note { display: none; }
.mascot[data-pose="d-kick"] .m-bob { animation: mq-squat .55s ease-in-out infinite; }
.mascot[data-pose="d-kick"] .m-vf .m-leg.l { animation: mq-kickl 1.1s ease-in-out infinite; }
.mascot[data-pose="d-kick"] .m-vf .m-leg.r { animation: mq-kickr 1.1s ease-in-out infinite; }
.mascot[data-pose="d-kick"] .m-vf .m-arm.l { transform: rotate(-58deg) scale(.66); }
.mascot[data-pose="d-kick"] .m-vf .m-arm.r { transform: rotate(58deg) scale(.66); }
.mascot[data-pose="d-pogo"] .m-jump { animation: mq-pogo .55s cubic-bezier(.3, 0, .4, 1) infinite; }
.mascot[data-pose="d-pogo"] .m-shd { animation: mq-shadow .55s ease-in-out infinite; }
.mascot[data-pose="d-pogo"] .m-vf .m-arm.l { animation: mq-wavel .275s ease-in-out infinite alternate; }
.mascot[data-pose="d-pogo"] .m-vf .m-arm.r { animation: mq-wave .275s ease-in-out infinite alternate; }
.mascot.m-haul .m-vf .m-lg.h { transition: none; transform: scale(1); }
.mascot.m-haul .m-vf .m-lg.h .m-lgi { transform: scale(1, var(--m-haul, 1)); transition: transform .62s cubic-bezier(.4, .1, .4, 1); }
/* Clignements irréguliers, dont un double. */
@keyframes mq-disco { 0%, 45% { transform: rotate(-146deg) scale(1.15); } 55%, 95% { transform: rotate(46deg) scale(1.05); } 100% { transform: rotate(-146deg) scale(1.15); } }
@keyframes mq-hips { 0%, 45%, 100% { transform: translateX(-.7px) rotate(-4deg); } 55%, 95% { transform: translateX(.7px) rotate(5deg); } }
@keyframes mq-tap { 0%, 55%, 100% { transform: rotate(0); } 28% { transform: rotate(24deg) scaleY(.75); } }
@keyframes mq-robot { 0% { transform: translateX(-.6px) rotate(-5deg); } 25% { transform: translateY(.5px); } 50% { transform: translateX(.6px) rotate(5deg); } 75% { transform: translateY(-.5px); } }
@keyframes mq-robotl { 0% { transform: rotate(92deg); } 25% { transform: rotate(150deg); } 50% { transform: rotate(0); } 75% { transform: rotate(45deg); } }
@keyframes mq-robotr { 0% { transform: rotate(0); } 25% { transform: rotate(-45deg); } 50% { transform: rotate(-92deg); } 75% { transform: rotate(-150deg); } }
@keyframes mq-robote { 0% { transform: translateX(-.6px); } 25%, 75% { transform: none; } 50% { transform: translateX(.6px); } }
@keyframes mq-twist { from { transform: scaleX(.78) translateX(-.5px) rotate(-4deg); } to { transform: scaleX(1) translateX(.5px) rotate(4deg); } }
@keyframes mq-low { 0%, 100% { transform: none; } 50% { transform: scale(1.08, .84); } }
@keyframes mq-heel { from { transform: rotate(22deg); } to { transform: rotate(-22deg); } }
@keyframes mq-elbow { from { transform: rotate(82deg) scale(.75); } to { transform: rotate(20deg) scale(.75); } }
@keyframes mq-elbowr { from { transform: rotate(-20deg) scale(.75); } to { transform: rotate(-82deg) scale(.75); } }
@keyframes mq-bang { from { transform: scale(.97, 1.05); } to { transform: scale(1.1, .82); } }
@keyframes mq-strum { from { transform: rotate(38deg) scale(.75); } to { transform: rotate(74deg) scale(.75); } }
@keyframes mq-olal { from { transform: rotate(168deg); } to { transform: rotate(112deg); } }
@keyframes mq-olar { from { transform: rotate(-112deg); } to { transform: rotate(-168deg); } }
@keyframes mq-side { 0%, 100% { transform: translateX(-3.2px); } 50% { transform: translateX(3.2px); } }
@keyframes mq-flossb { from { transform: translateX(-1px) rotate(-3deg); } to { transform: translateX(1px) rotate(3deg); } }
@keyframes mq-flossl { from { transform: rotate(-52deg); } to { transform: rotate(46deg); } }
@keyframes mq-flossr { from { transform: rotate(-46deg); } to { transform: rotate(52deg); } }
@keyframes mq-top { 0%, 100% { transform: scaleX(1); } 25%, 75% { transform: scaleX(.38); } 50% { transform: scaleX(1); } }
@keyframes mq-squat { 0%, 100% { transform: translateY(-.4px) scale(1.08, .84); } 50% { transform: translateY(-2.6px) scale(.98, .96); } }
@keyframes mq-kickl { 0%, 50%, 100% { transform: translateY(-1px) rotate(0); } 25% { transform: translate(-1px, -2px) rotate(62deg) scaleY(1.8); } }
@keyframes mq-kickr { 0%, 50%, 100% { transform: translateY(-1px) rotate(0); } 75% { transform: translate(1px, -2px) rotate(-62deg) scaleY(1.8); } }
@keyframes mq-pogo { 0%, 100% { transform: scale(1.1, .84); } 45% { transform: translateY(-6px) scale(.96, 1.05); } }
@keyframes mq-blink { 0%, 16%, 17.8%, 47%, 48.6%, 50%, 51.6%, 82%, 83.8%, 100% { transform: scaleY(1); } 16.9%, 47.8%, 50.8%, 82.9% { transform: scaleY(.1); } }
@keyframes mq-flap { 0%, 100% { transform: rotate(-5deg); } 50% { transform: rotate(9deg); } }
@keyframes mq-trot { from { transform: translateY(0); } to { transform: translateY(-1.7px) scaleY(.6); } }
@keyframes mq-pump { from { transform: rotate(-20deg) scale(.8); } to { transform: rotate(62deg) scale(.8); } }
@keyframes mq-pumpr { from { transform: rotate(20deg) scale(.8); } to { transform: rotate(-62deg) scale(.8); } }
@keyframes mq-sweat { 0% { opacity: 0; transform: translate(-.6px, -.6px); } 25% { opacity: 1; } 100% { opacity: 0; transform: translate(1.6px, 3.2px); } }
@keyframes mq-page { 0%, 78% { transform: scaleX(1); } 89% { transform: scaleX(.05) skewY(-14deg); } 100% { transform: scaleX(-1); } }
@keyframes mq-read { 0%, 100% { transform: translate(-.45px, .45px); } 80% { transform: translate(.45px, .45px); } }
@keyframes mq-jug { 0% { transform: translate(-4.6px, -6.4px) rotate(0); animation-timing-function: cubic-bezier(.2, .6, .4, 1); } 25% { transform: translate(-1.4px, -19.6px) rotate(90deg); animation-timing-function: cubic-bezier(.6, 0, .8, .4); } 50% { transform: translate(4.6px, -6.4px) rotate(180deg); animation-timing-function: cubic-bezier(.2, .6, .4, 1); } 75% { transform: translate(1.4px, -17.4px) rotate(270deg); animation-timing-function: cubic-bezier(.6, 0, .8, .4); } 100% { transform: translate(-4.6px, -6.4px) rotate(360deg); } }
@keyframes mq-toss { from { transform: rotate(72deg) scale(.8); } to { transform: rotate(112deg) scale(.8); } }
@keyframes mq-tossr { from { transform: rotate(-72deg) scale(.8); } to { transform: rotate(-112deg) scale(.8); } }
@keyframes mq-follow { from { transform: translate(-.45px, -.5px); } to { transform: translate(.45px, -.5px); } }
@keyframes mq-ropeb { 0% { transform: scaleY(1); opacity: 0; } 25% { transform: scaleY(0); opacity: 1; } 50% { transform: scaleY(-1.9); } 74% { transform: scaleY(0); opacity: 1; } 75%, 100% { transform: scaleY(0); opacity: 0; } }
@keyframes mq-ropef { 0% { transform: scaleY(1); opacity: 1; } 25%, 26% { transform: scaleY(0); opacity: 0; } 74% { transform: scaleY(0); opacity: 0; } 75% { opacity: 1; } 100% { transform: scaleY(1); opacity: 1; } }
@keyframes mq-skip { 0%, 100% { transform: translateY(-2.6px) scale(.98, 1.03); } 40%, 60% { transform: translateY(0) scale(1.05, .93); } }
@keyframes mq-crank { from { transform: rotate(34deg) scale(.85); } to { transform: rotate(48deg) scale(.85); } }
@keyframes mq-crankr { from { transform: rotate(-34deg) scale(.85); } to { transform: rotate(-48deg) scale(.85); } }
@keyframes mq-float { 0%, 100% { transform: translateY(-2.2px); } 50% { transform: translateY(-4px); } }
@keyframes mq-twinkle { 0%, 100% { opacity: 0; transform: scale(.2) rotate(0); } 50% { opacity: 1; transform: scale(1.1) rotate(45deg); } }
@keyframes mq-cover { 50% { transform: scale(1, 1.05); } }
@keyframes mq-rise { from { opacity: 0; transform: translateY(4px); } }
@keyframes mq-hangs { 0%, 100% { transform: rotate(-7deg); } 50% { transform: rotate(7deg); } }
@keyframes mq-beat { 40% { transform: scale(1.03, .95); } }
@keyframes mq-turn { 0% { transform: scaleX(.55); } 100% { transform: scaleX(1); } }
@keyframes mq-flip { from { transform: rotate(0); } to { transform: rotate(var(--m-fd, 360deg)); } }
@keyframes mq-roll { from { transform: rotate(0); } to { transform: rotate(var(--m-rd, 360deg)); } }
@keyframes mq-leap { 12% { transform: scale(1.1, .82); } 48% { transform: translateY(-9px); } 84% { transform: translateY(0) scale(1.12, .84); } }
@keyframes mq-dust { 0% { opacity: .55; transform: translate(0, 0) scale(.3); } 100% { opacity: 0; transform: translate(var(--x), -1.4px) scale(1.5); } }
@keyframes mq-settle { 0% { transform: rotate(9deg); } 45% { transform: rotate(-6deg); } 75% { transform: rotate(3deg); } }
@keyframes mq-wind { 0% { stroke-dashoffset: 0; opacity: .15; } 50% { opacity: .75; } 100% { stroke-dashoffset: 4.4; opacity: .15; } }
@keyframes mq-moon { 0% { transform: rotate(-26deg); } 50% { transform: rotate(26deg); } 60% { transform: rotate(20deg) scaleY(.8); } 90% { transform: rotate(-20deg) scaleY(.8); } 100% { transform: rotate(-26deg); } }
@keyframes mq-tip { 50% { transform: translateY(-1px) scale(.97, 1.04); } }
@keyframes mq-balance { 0%, 100% { transform: rotate(-5deg); } 50% { transform: rotate(6deg); } }
@keyframes mq-conf { 0% { opacity: 0; transform: translate(0, 4px) scale(.3); } 12% { opacity: 1; } 45% { opacity: 1; transform: translate(var(--x), var(--y)) rotate(calc(var(--r) * .5)); } 100% { opacity: 0; transform: translate(calc(var(--x) * 1.35), 12px) rotate(var(--r)); } }
@keyframes mq-tada { 12% { transform: scale(1.08, .86); } 30% { transform: translateY(-1.4px) scale(.95, 1.09); } 45%, 80% { transform: scale(1.02, 1.02); } }
@keyframes mq-heart { 0% { opacity: 0; transform: translateY(1.5px) scale(.3); } 25% { opacity: 1; transform: scale(1.15); } 100% { opacity: 0; transform: translateY(-4.5px) scale(.9) rotate(12deg); } }
@keyframes mq-laugh { from { transform: translateY(0) scale(1.02, .97); } to { transform: translateY(-.7px) scale(.99, 1.02); } }
@keyframes mq-ha { from { transform: scaleY(.55); } to { transform: scaleY(1.1); } }
@keyframes mq-gape { 0%, 100% { transform: scale(.2); } 30%, 65% { transform: scale(1.1, 1.5); } }
@keyframes mq-bow { 30%, 62% { transform: scale(1.12, .74); } 82% { transform: scale(.97, 1.04); } }
@keyframes mq-salute { 0% { transform: rotate(0); } 25%, 80% { transform: rotate(-152deg) scale(.86); } 100% { transform: rotate(0); } }
@keyframes mq-attention { 18% { transform: scale(.94, 1.07); } 30%, 80% { transform: scale(.98, 1.03); } }
@keyframes mq-no { 0%, 100% { transform: translateX(0) scaleX(1); } 18%, 54% { transform: translateX(-.8px) scaleX(.86); } 36%, 72% { transform: translateX(.8px) scaleX(.86); } }
@keyframes mq-atchoo { 0% { transform: none; } 25% { transform: scale(.97, 1.05); } 35% { transform: none; } 65% { transform: scale(.92, 1.12); } 75% { transform: translateY(0) scale(1.28, .68); } 86% { transform: scale(.96, 1.05); } }
@keyframes mq-shiver { from { transform: translateX(-.28px); } to { transform: translateX(.28px); } }
@keyframes mq-idea { 0% { opacity: 0; } 12% { opacity: 1; } 18% { opacity: .3; } 26%, 85% { opacity: 1; } 100% { opacity: 0; } }
@keyframes mq-wipe { 0%, 100% { transform: rotate(-120deg) scale(.7); } 50% { transform: rotate(-168deg) scale(.7); } }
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
@keyframes mq-land { 25% { transform: scale(1.2, .76); } 60% { transform: scale(.95, 1.06); } }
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

  // ------------------------------------------------------------ le tempo
  // Les danses sont écrites sur un temps fixe (0,55 s ; 0,4 s pour « groove »).
  // Quand le tempo de la musique est connu, leurs animations tournent à cette
  // vitesse et retombent pile sur le temps : un petit écart se rattrape en
  // douceur, un grand d'un coup (au début d'une danse).
  let beatNow = null; // { bpm, at : un temps fort, en performance.now() }
  function tempo(v) { beatNow = v && v.bpm > 40 ? { ...v, seen: performance.now() } : null; }
  function beat(b) {
    const p = b.dataset.pose || "";
    if (!b.getAnimations || (p !== "tunes" && !p.startsWith("d-"))) return;
    const base = p === "d-groove" ? 400 : 550, T = beatNow && performance.now() - beatNow.seen < 6000 ? beatNow : null;
    if (!T && !b._rate) return;
    let bpm = T ? T.bpm : 0;
    while (bpm > 0 && bpm < 72) bpm *= 2;
    while (bpm > 158) bpm /= 2;
    const rate = T ? base / (60000 / bpm) : 1;
    b._rate = T ? rate : 0;
    const bar = base * 4, now = performance.now();
    for (const a of b.getAnimations({ subtree: true })) {
      const k = a.effect && a.effect.getComputedTiming && a.effect.getComputedTiming();
      // Seulement les gestes de la danse (un multiple du temps), pas les clins d'œil.
      if (!k || a.playState !== "running" || k.iterations !== Infinity || !k.duration || (bar + 2) % k.duration > 4) continue;
      if (!T) { a.playbackRate = 1; continue; }
      const want = (now - T.at) * rate, have = a.currentTime || 0;
      let gap = (want - have) % base;
      if (gap > base / 2) gap -= base; else if (gap < -base / 2) gap += base;
      if (Math.abs(gap) > base * 0.16) { a.currentTime = Math.max(0, have + gap < 0 ? have + gap + base : have + gap); a.playbackRate = rate; }
      else a.playbackRate = rate * (1 + Math.max(-0.18, Math.min(0.18, gap / 900)));
    }
  }

  // Mouvements de base, pour les balades (à appeler dans Mascot.run).
  const act = { peek, duck, scale, behind, floatTo, gait, turn, dust, on, frame, step, rest, limbs, moveTo, place, jumpTo, walkBy, climbBy, hangOn, hoist, drop, sleep, moves: MOVES };
  window.Mascot = { dances: DANCES, tempo, beat, create, play, walk, climb, hang, scene, mood, pose, wear, outfit, carry, look, size: setSize, run: guard, still, act };
})();
