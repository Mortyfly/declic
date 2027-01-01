/* Declic — les widgets en grand.
   Un clic sur un widget l'ouvre sur presque tout l'écran ; un clic sur le bord,
   Échap ou la poignée le remet à sa place. Même fichier pour l'Accueil du PC et
   pour la télécommande : chacun donne ses moyens (« host ») :

     WidgetBig.open({ kind, card, title, opts, timer }, {
       api: async (méthode, chemin, corps) => objet,
       art: async (id) => adresse d'image,       // la pochette
       clips: async () => [{ id, text, at }], copy: async (c) => {},
       toast: (texte, erreur) => {}, haptic: () => {},
       mascot: () => vrai si la mascotte se montre, touch: vrai sur un téléphone,
     });

   Une page peut aussi n'être qu'un seul widget, posé dans la page au lieu de
   flotter : WidgetBig.mount(place, { kind, title, opts, timer }, host) et
   WidgetBig.unmount(). idle : minutes sans musique avant l'horloge (Média).
   host.menu : le bouton « … » de la page (téléphone). host.locked : vrai quand
   la page se modifie, un widget de connexion ne déclenche alors rien.
   kind « p.<connexion>.<widget> » : un widget de connexion.

   Une vue = une fonction de VIEWS qui remplit le corps et rend { every, tick,
   stop }. Rien ne tourne quand la vue est fermée. */
(function () {
  "use strict";
  const t = (s) => (window.t ? window.t(s) : s);
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text !== undefined) e.textContent = text; return e; };
  const own = (e) => { e.setAttribute("translate", "no"); return e; }; // contenu de l'utilisateur
  const still = () => (window.Mascot ? Mascot.still() : false) || matchMedia("(prefers-reduced-motion: reduce)").matches;

  // Icônes au trait, dessinées ici : le PC et le téléphone n'ont pas les mêmes.
  const P = {
    play: '<path d="M8 5.5v13l11-6.5z" fill="currentColor" stroke-linejoin="round"/>',
    pause: '<path d="M8.5 5.5v13M15.5 5.5v13" stroke-width="3.4"/>',
    prev: '<path d="M18 6v12l-9-6z" fill="currentColor" stroke-linejoin="round"/><path d="M6 6v12"/>',
    next: '<path d="M6 6v12l9-6z" fill="currentColor" stroke-linejoin="round"/><path d="M18 6v12"/>',
    shuffle: '<path d="M4 7h3.5c4.5 0 4.5 10 9 10H20M4 17h3.500c1.5 0 2.5-1.1 3.3-2.500M13.2 9.500C14 8.1 15 7 16.5 7H20M17.5 4.5 20 7l-2.5 2.500M17.5 14.5 20 17l-2.5 2.5"/>',
    repeat: '<path d="M5 11V9.500A2.5 2.5 0 0 1 7.5 7H19M16.5 4.5 19 7l-2.5 2.500M19 13v1.500a2.5 2.5 0 0 1-2.5 2.500H5M7.5 14.5 5 17l2.5 2.5"/>',
    back10: '<path d="M11 6 5 12l6 6M19 6l-6 6 6 6"/>', fwd10: '<path d="m13 6 6 6-6 6M5 6l6 6-6 6"/>',
    vol: '<path d="M4 10v4h3.500L12 18V6L7.5 10z" fill="currentColor" stroke-linejoin="round"/><path d="M15.5 9a4.2 4.2 0 0 1 0 6M18 6.500a8 8 0 0 1 0 11"/>',
    mute: '<path d="M4 10v4h3.500L12 18V6L7.5 10z" fill="currentColor" stroke-linejoin="round"/><path d="m16 9.5 5 5M21 9.500l-5 5"/>',
    x: '<path d="m7 7 10 10M17 7 7 17"/>', up: '<path d="M12 19V6M6.5 11.5 12 6l5.5 5.5"/>', down: '<path d="m6 9.5 6 6 6-6"/>',
    eq: '<path d="M5 14v5M9.700 9v10M14.300 5v14M19 11v8" stroke-width="2.4"/>',
    copy: '<rect x="8.5" y="8.5" width="11" height="11" rx="2"/><path d="M15.5 8.500V6.500a2 2 0 0 0-2-2h-7a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2"/>',
    drop: '<path d="M12 4.500c3 3.7 5 6.3 5 9a5 5 0 0 1-10 0c0-2.7 2-5.3 5-9z"/>', bolt: '<path d="M13 3.5 6 13.500h5L10.5 20.5 18 10h-5.500z" fill="currentColor" stroke-linejoin="round"/>',
    sync: '<path d="M19 12a7 7 0 1 1-2-5M19 4.500V8h-3.5"/>', note: '<path d="M9 17.500V6l10-2v11.5"/><circle cx="6.5" cy="17.5" r="2.5"/><circle cx="16.5" cy="15.5" r="2.5"/>',
  };
  function ico(n) { const s = el("span", "wb-i"); s.setAttribute("aria-hidden", "true"); s.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">' + P[n] + "</svg>"; return s; }
  function btn(cls, icon, label, run, text) {
    const b = el("button", "wb-b " + (cls || "")); b.type = "button";
    if (icon) b.append(ico(icon));
    if (text) b.append(el("span", "", text));
    if (label) { b.title = t(label); b.setAttribute("aria-label", t(label)); }
    b.addEventListener("click", (e) => { e.stopPropagation(); if (host.haptic) host.haptic(); run(b); });
    return b;
  }
  const setIco = (b, n) => { const o = b.querySelector(".wb-i"); if (o.dataset.n === n) return; const i = ico(n); i.dataset.n = n; o.replaceWith(i); };
  const clock = (ms) => { const s = Math.max(0, Math.floor(ms / 1000)), h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), ss = String(s % 60).padStart(2, "0"); return h ? h + ":" + String(m).padStart(2, "0") + ":" + ss : m + ":" + ss; };
  const loc = () => (window.I18N ? I18N.locale : document.documentElement.lang || "fr-FR");
  const num = (v, d) => v.toLocaleString(loc(), { maximumFractionDigits: d || 0 });
  const wmo = (c) => (c === 0 ? "☀️" : c <= 2 ? "⛅" : c === 3 ? "☁️" : c <= 48 ? "🌫️" : c <= 67 || (c >= 80 && c <= 82) ? "🌧️" : c <= 77 || c === 85 || c === 86 ? "❄️" : "⛈️");

  let host = null, cur = null, backs = 0; // backs : retours demandés par nous, à ne pas prendre pour le bouton Retour
  const tell = (e) => host.toast(e.message || String(e), true);
  // Une commande : l'erreur s'affiche, la vue se relit juste après.
  async function send(path, body, wait) { try { await host.api("POST", path, body || {}); } catch (e) { tell(e); } if (cur && cur.view.tick) { const c = cur; setTimeout(() => c === cur && run(c), wait || 250); } }

  // ------------------------------------------------------------ curseur
  // Le seul curseur des widgets, ici, sur l'Accueil et sur le téléphone.
  //   slider({ label, min, max, step, cls, send: async (v) => {}, show: (v) => {},
  //            fail: (e) => {}, after: () => {}, may: () => vrai si on peut régler })
  // .set(v) donne la position lue (null : inconnue, curseur inactif) ; .busy :
  // tenu, ou valeur pas encore confirmée.
  // La valeur part pendant le glissement, une demande à la fois, la dernière
  // l'emporte. Une lecture ne le déplace ni sous le doigt, ni avant que l'appli
  // ait confirmé (2 s au plus) ; ensuite il la suit.
  // Au doigt, rien ne bouge avant un geste horizontal ou un toucher net : faire
  // défiler la page par-dessus un curseur ne règle rien.
  const places = (v) => (String(v).split(".")[1] || "").length;
  function slider(o) {
    const lo = o.min ?? 0, hi = o.max ?? 100, step = o.step || 1, dec = Math.max(places(lo), places(step)), EVERY = 110, WAIT = 2000;
    const box = el("span", "sl " + (o.cls || "")), r = el("input", "sl-r");
    r.type = "range"; r.min = lo; r.max = hi; r.step = step; r.setAttribute("aria-label", o.label); r.setAttribute("translate", "no"); box.append(r);
    const last = Math.floor((hi - lo) / step + 1e-9);
    const snap = (v) => Number((lo + Math.max(0, Math.min(last, Math.round((v - lo) / step))) * step).toFixed(dec));
    const fail = o.fail || tell;
    let real = lo, now = lo, grip = null, dead = false, pend = null, sent = null, flying = false, timer = 0, lastAt = 0, until = 0;
    const waiting = () => flying || pend !== null || (sent !== null && Date.now() < until);
    const paint = () => {
      const at = (v) => (100 * (Math.max(lo, Math.min(hi, v)) - lo)) / (hi - lo), off = now === null, p = off ? 0 : at(now), z = lo < 0 && hi > 0 ? at(0) : 0;
      if (!off) r.value = now;
      r.disabled = off; box.classList.toggle("nil", off);
      box.style.setProperty("--a", (off ? 0 : Math.min(p, z)) + "%"); box.style.setProperty("--b", (off ? 0 : Math.max(p, z)) + "%"); box.style.setProperty("--f", p / 100);
      if (o.show) o.show(now);
    };
    const go = async () => {
      timer = 0; if (flying || pend === null) return;
      const v = pend; pend = null; sent = v; flying = true; lastAt = Date.now();
      try { await o.send(v); real = v; flying = false; }
      catch (e) { // un message, et retour à la vraie valeur ; le reste du geste ne compte plus
        flying = false; pend = sent = null; clearTimeout(timer); timer = 0; dead = !!(grip && grip.on); now = real; paint(); fail(e);
      }
      until = Date.now() + WAIT;
      if (pend !== null) pump(); else if (o.after) o.after();
    };
    const pump = () => { if (!flying && !timer) timer = setTimeout(go, Math.max(0, EVERY - (Date.now() - lastAt))); };
    const choose = (v) => {
      v = snap(v); if (dead || now === null) { paint(); return; }
      const same = v === now; now = v; paint();
      if (same && (v === sent || sent === null && pend === null)) return;
      pend = v; until = Date.now() + WAIT; pump();
    };
    const valueAt = (x) => { const q = box.getBoundingClientRect(), th = parseFloat(getComputedStyle(box).getPropertyValue("--sl-t")) || 16; return lo + (hi - lo) * Math.max(0, Math.min(1, (x - q.left - th / 2) / Math.max(1, q.width - th))); };
    const can = () => now !== null && (!o.may || o.may());
    const begin = (x) => { grip.on = true; dead = false; if (!flying && pend === null) sent = null; box.classList.add("held"); choose(valueAt(x)); };
    const end = () => {
      if (!grip) return; const on = grip.on; grip = null; dead = false; box.classList.remove("held");
      if (!on) return;
      if (sent === null && pend === null && !flying) { now = real; paint(); } else until = Date.now() + WAIT;
    };
    box.addEventListener("pointerdown", (e) => {
      if (grip || e.button > 0 || !can()) return;
      const touch = e.pointerType === "touch";
      grip = { id: e.pointerId, x: e.clientX, y: e.clientY, at: Date.now(), on: false };
      try { box.setPointerCapture(e.pointerId); } catch (_) {}
      if (!touch) { e.preventDefault(); r.focus({ preventScroll: true, focusVisible: false }); begin(e.clientX); }
    });
    box.addEventListener("pointermove", (e) => {
      if (!grip || e.pointerId !== grip.id) return;
      if (!grip.on) {
        const dx = Math.abs(e.clientX - grip.x), dy = Math.abs(e.clientY - grip.y);
        if (Math.max(dx, dy) < 8) return;
        if (dy >= dx) { grip = null; return; } // la page défile
        if (!can()) { grip = null; return; }
        begin(e.clientX); return;
      }
      choose(valueAt(e.clientX));
    });
    box.addEventListener("pointerup", (e) => {
      if (!grip || e.pointerId !== grip.id) return;
      if (!grip.on && Date.now() - grip.at < 500 && can()) { begin(e.clientX); if (host && host.haptic) host.haptic(); }
      end();
    });
    for (const ev of ["pointercancel", "lostpointercapture"]) box.addEventListener(ev, (e) => { if (grip && e.pointerId === grip.id) end(); });
    box.addEventListener("touchmove", (e) => { if (grip && grip.on && e.cancelable) e.preventDefault(); }, { passive: false });
    box.addEventListener("click", (e) => e.stopPropagation());
    box.addEventListener("contextmenu", (e) => { if (grip) e.preventDefault(); });
    // Clavier et lecteurs d'écran : le champ lui-même (flèches, Début, Fin).
    r.addEventListener("input", () => { if (!can()) { paint(); return; } if (!waiting()) sent = null; choose(Number(r.value)); });
    box.set = (v) => {
      real = v;
      if (grip && grip.on) return;
      if (v !== null && waiting()) { if (flying || pend !== null || Math.abs(v - sent) > step / 2 + 1e-9) return; }
      else if (v === null) { pend = null; clearTimeout(timer); timer = 0; }
      sent = null; if (v !== now || v === null) { now = v; } paint();
    };
    box.drop = () => { pend = sent = null; clearTimeout(timer); timer = 0; };
    box.say = (s) => { if (r.getAttribute("aria-valuetext") !== s) r.setAttribute("aria-valuetext", s); };
    box.input = r;
    Object.defineProperty(box, "busy", { get: () => !!(grip && grip.on) || waiting() });
    paint();
    return box;
  }

  // ------------------------------------------------------------ mesures à régler
  // Les lignes d'un widget de connexion qui a des curseurs : nom, onde, curseur
  // (ou jauge d'une mesure simple), valeur, bouton muet. Mêmes lignes en petit et
  // en grand, mises à jour en place.
  //   lines(boîte, mesures, { call: async (corps) => {}, may, fail, after, big })
  const SND = { on: "vol", off: "mute" };
  function line(v, i, o) {
    const row = el("div", "pl"), name = own(el("span", "pl-n")), live = own(el("span", "pl-l")), val = own(el("b", "pl-v")), bar = el("span", "pl-bar");
    live.setAttribute("aria-hidden", "true"); bar.append(el("i"));
    const fail = o.fail || tell, s = v.slider;
    let raw = v;
    const text = (x, unit) => { val.replaceChildren(x || "—", unit && x && x !== "—" ? el("small", "", unit) : ""); val.title = x ? x + (unit ? " " + unit : "") : ""; };
    // Pendant le geste : le nombre choisi, écrit comme l'appli l'écrit.
    const write = (n) => { const d = Math.max(places(s.step), places(s.min)), q = d ? n.toFixed(d) : String(n); return /\d,\d/.test(raw.value || "") ? q.replace(".", ",") : q; };
    let sl = null;
    if (s) sl = slider({ label: v.label, min: s.min, max: s.max, step: s.step, may: o.may, fail, after: o.after, send: (n) => o.call({ slider: i, value: n }),
      show: (n) => { if (!sl || !sl.busy || n === null) return; const q = write(n); text(q, s.own ? v.unit : ""); sl.say(q + (s.own && v.unit ? " " + v.unit : "")); } });
    row.append(name, live, sl || bar, val);
    let mute = null, wait = false;
    if (v.mute) {
      mute = el("button", "pl-m"); mute.type = "button"; mute.append(ico(SND.on));
      mute.setAttribute("translate", "no"); mute.setAttribute("aria-label", t("Couper ou rétablir le son") + " : " + v.label); mute.title = t("Couper ou rétablir le son");
      mute.addEventListener("click", async (e) => {
        e.stopPropagation(); if (wait || (o.may && !o.may())) return;
        wait = true; mute.classList.add("wait");
        try { await o.call({ mute: i }); } catch (err) { fail(err); }
        wait = false; mute.classList.remove("wait"); if (o.after) o.after();
      });
      row.append(mute);
    }
    Object.defineProperty(row, "busy", { get: () => !!(sl && sl.busy) });
    row.draw = (d) => {
      raw = d; name.textContent = name.title = d.label; row.classList.toggle("long", d.label.length > 16); live.textContent = d.live || "";
      if (sl) { sl.set(d.slider.pos); if (!sl.busy) { const q = d.slider.pos === null ? "" : d.value; text(q, d.unit); sl.say(q ? q + (d.unit ? " " + d.unit : "") : t("Indisponible")); } }
      else { text(d.value, d.unit); bar.classList.toggle("none", !(d.pct >= 0)); bar.firstChild.style.width = Math.max(0, d.pct) + "%"; }
      row.classList.toggle("hot", !!d.hot);
      if (mute) { const on = !!d.mute.on; setIco(mute, on ? SND.off : SND.on); mute.classList.toggle("on", on); mute.setAttribute("aria-pressed", String(on)); mute.disabled = !!d.mute.off; row.classList.toggle("cut", on); }
    };
    return row;
  }
  const isLines = (values) => values.some((v) => v.slider || v.mute || v.live);
  function lines(box, values, o) {
    const key = (v) => JSON.stringify([v.label, v.slider && [v.slider.min, v.slider.max, v.slider.step, v.slider.own], !!v.mute]);
    if (!box._lines) { box.replaceChildren(); box._lines = true; box.classList.add("pls"); box.classList.toggle("big", !!o.big); }
    while (box.children.length > values.length && !box.lastChild.busy) box.lastChild.remove();
    values.forEach((v, i) => {
      const k = key(v); let row = box.children[i];
      if (!row || (row._key !== k && !row.busy)) { const n = line(v, i, o); n._key = k; if (row) row.replaceWith(n); else box.append(n); row = n; }
      if (row._key === k) row.draw(v);
    });
    box.classList.toggle("muted", values.some((v) => v.mute));
    // Même largeur de valeur sur toutes les lignes : les curseurs s'alignent.
    const w = Math.max(3, ...values.map((v) => Math.max((v.value || "").length, v.slider ? Math.max(...[v.slider.min, v.slider.max].map((x) => x.toFixed(places(v.slider.step)).length)) : 0) + (v.unit ? v.unit.length * 0.7 + 0.5 : 0)));
    box.style.setProperty("--pl-c", Math.min(13, w).toFixed(1));
    fitLines(box);
    // Même place pour l'onde partout ; elle ne rétrécit pas, sinon les curseurs bougeraient.
    const lw = Math.max(0, ...[...box.children].map((x) => x.children[1].offsetWidth));
    if (lw > (box._lw || 0)) { box._lw = lw; box.style.setProperty("--pl-l", lw + "px"); }
    if (!box._ro && window.ResizeObserver) { box._ro = new ResizeObserver(() => fitLines(box)); box._ro.observe(box); }
  }
  function plainStats(box) { if (box._lines) { box._lines = false; box.classList.remove("pls", "big", "tier", "nolive", "muted"); box._lw = 0; box.removeAttribute("style"); box.replaceChildren(); } }
  function fitLines(box) {
    const W = box.clientWidth, n = box.children.length, big = box.classList.contains("big"); if (!W || !n || !box._lines) return;
    const most = Math.max(1, Math.floor((W + 24) / (big ? 364 : 314)));
    let cols = Math.min(most, n), h = 0;
    if (big) { // assez de colonnes pour que tout se voie, pas davantage
      // Mesurée avec les lignes au plus court : sinon la boîte garderait sa hauteur d'avant.
      box.style.setProperty("--cols", Math.min(most, n)); box.style.setProperty("--h", "62px");
      const H = box.clientHeight; cols = 1;
      while (cols < most && cols < n && H / Math.ceil(n / cols) < 72) cols++;
      h = Math.max(62, Math.min(190, H / Math.ceil(n / cols) - 8));
    }
    const w = (W - (cols - 1) * 24) / cols, c = parseFloat(box.style.getPropertyValue("--pl-c")) || 4;
    // En petit, le curseur passe sous le nom dès qu'il lui resterait moins de 80 px.
    const tier = big ? w < 560 : w * 0.7 - c * 9.7 - (box.classList.contains("muted") ? 72 : 30) < 80;
    box.style.setProperty("--cols", cols); if (big) box.style.setProperty("--h", Math.round(h) + "px");
    box.classList.toggle("tier", tier); box.classList.toggle("slim", big && w < 420); box.classList.toggle("nolive", tier ? w < 190 : w < 340);
  }

  // ------------------------------------------------------------ courbes
  // Une seule mesure par dessin : une ligne, une aire légère, et la valeur sous
  // le doigt ou la souris.
  function chart(box, o) {
    const c = el("canvas", "wb-chart"), tip = el("div", "wb-tip"); tip.hidden = true;
    box.append(c, tip);
    let rows = [], hover = -1;
    const pt = (i, w, h) => {
      const t0 = o.span ? Date.now() - o.span : rows[0][0], t1 = o.span ? Date.now() : rows[rows.length - 1][0];
      const [lo, hi] = o.range(rows);
      return [((rows[i][0] - t0) / Math.max(1, t1 - t0)) * w, h - 3 - ((rows[i][1] - lo) / Math.max(1e-9, hi - lo)) * (h - 8)];
    };
    const draw = () => {
      const w = c.clientWidth, h = c.clientHeight, k = devicePixelRatio || 1;
      if (!w || !h) return;
      if (c.width !== Math.round(w * k) || c.height !== Math.round(h * k)) { c.width = Math.round(w * k); c.height = Math.round(h * k); }
      const g = c.getContext("2d"), cs = getComputedStyle(c), ink = cs.getPropertyValue("--wb-mark").trim() || cs.color;
      g.setTransform(k, 0, 0, k, 0, 0); g.clearRect(0, 0, w, h);
      g.strokeStyle = cs.getPropertyValue("--wb-line").trim() || "#8884"; g.lineWidth = 1;
      for (const y of [0.5, h - 2.5]) { g.beginPath(); g.moveTo(0, y); g.lineTo(w, y); g.stroke(); }
      const live = rows.map((r, i) => (r[1] >= 0 || o.signed ? i : -1)).filter((i) => i >= 0);
      if (live.length < 2) return;
      // Un trou dans les relevés (personne ne regardait) coupe la ligne.
      const parts = [[]];
      live.forEach((i, n) => { if (n && o.gap && rows[i][0] - rows[live[n - 1]][0] > o.gap) parts.push([]); parts[parts.length - 1].push(pt(i, w, h)); });
      g.lineJoin = g.lineCap = "round";
      for (const p of parts) {
        if (p.length < 2) continue;
        g.beginPath(); p.forEach((q, i) => (i ? g.lineTo(q[0], q[1]) : g.moveTo(q[0], q[1])));
        g.strokeStyle = ink; g.lineWidth = 2; g.stroke();
        g.lineTo(p[p.length - 1][0], h - 2); g.lineTo(p[0][0], h - 2); g.closePath();
        g.globalAlpha = 0.14; g.fillStyle = ink; g.fill(); g.globalAlpha = 1;
      }
      if (hover >= 0 && rows[hover]) {
        const [x, y] = pt(hover, w, h);
        g.strokeStyle = ink; g.lineWidth = 1; g.globalAlpha = 0.5; g.beginPath(); g.moveTo(x, 0); g.lineTo(x, h); g.stroke(); g.globalAlpha = 1;
        g.fillStyle = ink; g.beginPath(); g.arc(x, y, 4, 0, 7); g.fill();
        tip.hidden = false; tip.textContent = o.tip(rows[hover]);
        tip.style.left = Math.max(0, Math.min(w - tip.offsetWidth, x - tip.offsetWidth / 2)) + "px";
      } else tip.hidden = true;
    };
    c.addEventListener("pointermove", (e) => {
      const r = c.getBoundingClientRect(), x = e.clientX - r.left; let best = 1e9; hover = -1;
      rows.forEach((v, i) => { if (v[1] < 0 && !o.signed) return; const d = Math.abs(pt(i, r.width, r.height)[0] - x); if (d < best) { best = d; hover = i; } });
      if (best > 60) hover = -1;
      draw();
    });
    c.addEventListener("pointerleave", () => { hover = -1; draw(); });
    return { set(list) { rows = list; if (hover >= rows.length) hover = -1; if (rows.length) draw(); }, draw };
  }
  const pct = () => [0, 100];

  // ------------------------------------------------------------ les vues
  const VIEWS = {};

  // La forme d'onde vient du PC, qui la note même widget fermé (media_wave.go).
  const WAVE = 150;
  const keep = (k, v) => { try { if (v === undefined) return localStorage.getItem(k) || ""; localStorage.setItem(k, v); } catch (_) {} return ""; };

  VIEWS.media = (body, w) => {
    body.classList.add("wb-media");
    const bg = el("div", "wb-bg"), art = el("div", "wb-art"), pic = el("div", "wb-pic"), bars = el("canvas", "wb-bars");
    pic.append(ico("note")); art.append(pic, bars);
    const title = own(el("div", "wb-title", "…")), artist = own(el("p", "wb-artist", "")), album = own(el("p", "wb-album", ""));
    const wave = el("canvas", "wb-wave"); wave.tabIndex = 0; wave.setAttribute("role", "slider"); wave.setAttribute("aria-label", t("Position dans le morceau"));
    const now = own(el("span", "", "0:00")), end = own(el("span", "", "0:00")), times = el("div", "wb-times"); times.append(now, end);
    const op = (o) => send("/api/media/" + o, {}, 350);
    let m = {}, artId = null, artURL = "", key = "", st = { pos: 0, dur: 0, on: false, at: 0 }, drag = -1, queueAt = 0, want = "", lastQ = null, sig = "";
    const set = (b) => send("/api/media/set", b, 350);
    const shuffle = btn("", "shuffle", "Lecture aléatoire", () => set({ shuffle: !m.shuffle }));
    const repeat = btn("", "repeat", "Répétition", () => set({ repeat: { off: "all", all: "one" }[m.repeat] || (m.repeat === "one" ? "off" : "all") }));
    const one = el("small", "wb-one", "1"); repeat.append(one);
    const seekTo = (ms) => { ms = Math.max(0, Math.min(st.dur - 500, ms)); st = { ...st, pos: ms, at: performance.now() }; hold = Date.now() + 2200; paint(); set({ seek: Math.round(ms) }); };
    const pos = () => (st.dur ? Math.min(st.dur, st.pos + (st.on ? performance.now() - st.at : 0)) : 0);
    const b10 = btn("", "back10", "Reculer de 10 secondes", () => seekTo(pos() - 10000)), f10 = btn("", "fwd10", "Avancer de 10 secondes", () => seekTo(pos() + 10000));
    const play = btn("wb-main", "play", "Lecture ou pause", () => { op("playpause"); });
    const ctl = el("div", "wb-ctl"); ctl.append(shuffle, b10, btn("", "prev", "Précédent", () => op("prev")), play, btn("", "next", "Suivant", () => op("next")), f10, repeat);
    // Le volume du lecteur lui-même ; celui du PC reste à un toucher.
    let player = "", wantPC = keep("declic.wbVol") === "pc", hold = 0, heights = [];
    const volPath = () => (player && !wantPC ? "/api/media/volume" : "/api/volume");
    const mute = btn("", "vol", "Couper ou rétablir le son", () => send(volPath(), { muted: !mute._on }));
    const volN = own(el("b", "", "–")), vol = slider({ label: t("Volume"), send: (level) => host.api("POST", volPath(), { level }), show: (v) => { volN.textContent = v; } });
    const vApp = own(el("button", "wb-tab")), vPC = el("button", "wb-tab", t("Volume du PC")), vRow = el("div", "wb-tabs wb-vsrc"); vRow.append(vApp, vPC);
    for (const [b, pc] of [[vApp, false], [vPC, true]]) { b.type = "button"; b.addEventListener("click", () => { wantPC = pc; keep("declic.wbVol", pc ? "pc" : "app"); vol.drop(); if (cur === w.ctx) run(cur); }); }
    const volRow = el("div", "wb-vol"); volRow.append(mute, vol, volN);
    const info = el("div", "wb-info"); info.append(title, artist, album, wave, times, ctl, volRow, vRow);
    // La pochette prend la hauteur que les commandes laissent (titre sur deux
    // lignes, choix du volume…) : elle n'est jamais coupée.
    const sizeRO = window.ResizeObserver ? new ResizeObserver(() => body.style.setProperty("--ih", info.offsetHeight + "px")) : null;
    if (sizeRO) sizeRO.observe(info);
    const list = el("div", "wb-list"), tabs = el("div", "wb-tabs"), side = el("div", "wb-side"); side.append(tabs, list);
    body.append(bg, art, info, side);

    // La mascotte, debout sur la pochette, danse sur le tempo.
    let clic = null, dance = "", danceAt = 0;
    // Sur une page entière, c'est celle qui se promène qui vient y danser.
    if (window.Mascot && !w.ctx.page && host.mascot && host.mascot()) { clic = Mascot.create({ size: 62, className: "wb-clic" }); clic._room = () => (art.getBoundingClientRect().top - body.getBoundingClientRect().top) / 62; art.append(clic); }
    const moves = () => {
      art.dataset.track = key; art.classList.toggle("music", !!(m.playing && m.music));
      if (!clic) return;
      const on = m.playing && m.music;
      if (!on) { if (dance) { dance = ""; Mascot.pose(clic, null); clic.classList.remove("m-on"); } return; }
      if (dance && Date.now() < danceAt) return;
      const l = Mascot.dances.filter((d) => d !== dance);
      dance = l[Math.floor(Math.random() * l.length)]; danceAt = Date.now() + 7000 + Math.random() * 6000;
      Mascot.pose(clic, "d-" + dance);
    };

    // -- le son en direct
    let seq = 0, queue = [], frame = new Float32Array(24), fps = 31, next = 0, sound = false, busy = false;
    let showBars = keep("declic.wbBars") !== "off", heardAt = 0;
    const eq = btn("wb-eq", "eq", "Afficher ou masquer les ondes sur la pochette", () => { showBars = !showBars; keep("declic.wbBars", showBars ? "on" : "off"); eqShow(); });
    const eqShow = () => { bars.hidden = !showBars; eq.classList.toggle("on", showBars); eq.setAttribute("aria-pressed", String(showBars)); queue = []; };
    art.append(eq); eqShow();
    const listen = async () => {
      // Sans les ondes, il ne reste que le tempo de la danse : une écoute toutes les deux secondes suffit.
      if (!showBars && (!clic || Date.now() - heardAt < 2000)) return;
      heardAt = Date.now();
      if (busy || document.hidden || w.ctx.off || (rest && !rest.hidden) || !m.playing) return;
      busy = true;
      try {
        const r0 = performance.now(), a = await host.api("GET", "/api/audio/live?since=" + seq), r1 = performance.now();
        if (showBars && seq && a.seq > seq && a.frames) queue.push(...a.frames.slice(-(a.seq - seq)));
        seq = a.seq; fps = a.fps || fps; sound = a.sound;
        if (queue.length > 14) queue.splice(0, queue.length - 6);
        if (window.Mascot && Mascot.tempo) Mascot.tempo(a.bpm ? { bpm: a.bpm, at: r1 - a.beatAgo - (r1 - r0) / 2 } : null);
      } catch (_) { sound = false; }
      busy = false;
    };
    const canvas = (c) => {
      const k = Math.min(2, devicePixelRatio || 1), w0 = c.clientWidth, h0 = c.clientHeight;
      if (c.width !== Math.round(w0 * k) || c.height !== Math.round(h0 * k)) { c.width = Math.round(w0 * k); c.height = Math.round(h0 * k); }
      const g = c.getContext("2d"); g.setTransform(k, 0, 0, k, 0, 0); g.clearRect(0, 0, w0, h0);
      return [g, w0, h0];
    };
    const round = (g, x, y, w1, h1, r) => { if (w1 <= 0 || h1 <= 0) return; g.beginPath(); if (g.roundRect) g.roundRect(x, y, w1, h1, Math.min(r, w1 / 2, h1 / 2)); else g.rect(x, y, w1, h1); g.fill(); };
    const paint = () => {
      const p = drag >= 0 ? drag * st.dur : pos();
      now.textContent = clock(p); end.textContent = st.dur ? clock(st.dur) : "–:––";
      times.hidden = wave.hidden = !st.dur;
      if (!st.dur) return;
      wave.setAttribute("aria-valuemin", 0); wave.setAttribute("aria-valuemax", Math.round(st.dur / 1000)); wave.setAttribute("aria-valuenow", Math.round(p / 1000)); wave.setAttribute("aria-valuetext", clock(p));
      const [g, W, H] = canvas(wave), n = Math.max(30, Math.min(WAVE, Math.floor(W / 5))), data = heights, step = W / n, at = (p / st.dur) * n;
      for (let i = 0; i < n; i++) {
        let v = 0; for (let j = Math.floor((i * WAVE) / n); j < Math.max(Math.floor(((i + 1) * WAVE) / n), Math.floor((i * WAVE) / n) + 1); j++) v = Math.max(v, data[j] || 0);
        const h1 = v ? 5 + (v / 100) * (H - 8) : 4;
        g.globalAlpha = i <= at ? 1 : v ? 0.42 : 0.26; g.fillStyle = "#fff";
        round(g, i * step, (H - h1) / 2, step - 2, h1, 2);
      }
      g.globalAlpha = 1; round(g, Math.max(0, Math.min(W - 3, (p / st.dur) * W - 1.5)), 0, 3, H, 1.5);
    };
    const beat = (ts) => { // une image
      if (cur !== w.ctx) return;
      w.raf = requestAnimationFrame(beat);
      if (document.hidden || w.ctx.off) return;
      if (ts >= next) {
        next = Math.max(next + 1000 / fps, ts - 60);
        const f = queue.shift(); let sum = 0;
        for (let i = 0; i < 24; i++) { const v = f ? f[i] : sound && m.playing ? frame[i] * 0.9 : 0; frame[i] = v > frame[i] ? v : Math.max(v, frame[i] - 7); sum += frame[i]; }
        if (showBars) { const [g, W, H] = canvas(bars), s = W / 24;
        if (sum > 4) for (let i = 0; i < 24; i++) { const h1 = Math.max(3, (frame[i] / 100) * H); g.fillStyle = "rgba(255,255,255,.88)"; round(g, i * s + 1.5, H - h1, s - 3, h1 + 6, 3); } }
      }
      if (clic && dance && Mascot.beat && ts - (w.b1 || 0) > 15) { w.b1 = ts; Mascot.beat(clic); } // écran à 240 Hz : 60 suffisent
      if (!w.p2 || ts - w.p2 > 200) { w.p2 = ts; if (drag < 0) paint(); }
    };
    const at = (e) => { const r = wave.getBoundingClientRect(); return Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)); };
    wave.addEventListener("pointerdown", (e) => { if (!m.seek) { host.toast(t("Ce lecteur ne laisse pas avancer dans le morceau.")); return; } wave.setPointerCapture(e.pointerId); drag = at(e); paint(); });
    wave.addEventListener("pointermove", (e) => { if (drag >= 0) { drag = at(e); paint(); } });
    wave.addEventListener("pointerup", () => { if (drag >= 0) { const d = drag; drag = -1; seekTo(d * st.dur); } });
    wave.addEventListener("pointercancel", () => { drag = -1; });
    wave.addEventListener("keydown", (e) => { const d = { ArrowLeft: -5000, ArrowRight: 5000 }[e.key]; if (d && m.seek) { e.preventDefault(); seekTo(pos() + d); } });

    // -- la suite
    const row = (x, i, isQ) => {
      const li = el("div", "wb-row" + (x.current ? " on" : ""));
      const go = el(isQ && !x.current ? "button" : "div", "wb-pick"), th = el("span", "wb-th"), tx = own(el("span", "wb-tx"));
      th.append(ico("note"));
      if (x.art) { const im = el("img"); im.alt = ""; im.loading = "lazy"; im.referrerPolicy = "no-referrer"; im.src = x.art; im.onerror = () => im.remove(); th.append(im); }
      tx.append(el("strong", "", x.title), el("small", "", x.artist || ""));
      go.append(th, tx, own(el("em", "", isQ ? (x.ms ? clock(x.ms) : "") : new Date(x.at).toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" }))));
      li.append(go);
      if (isQ && !x.current) {
        go.title = t("Écouter maintenant");
        const act = async (o) => { try { await host.api("POST", "/api/media/queue", { op: o, id: x.id, at: i }); if (o === "next") host.toast(t("Joué juste après.")); } catch (e) { tell(e); } queueAt = 0; setTimeout(() => cur === w.ctx && run(cur), 400); };
        go.addEventListener("click", () => { if (host.haptic) host.haptic(); act("play"); });
        const ops = (lastQ && lastQ.ops) || ["play", "next", "remove"]; // chaque site a ses limites
        if (!ops.includes("play")) go.disabled = true;
        if (ops.includes("next")) li.append(btn("mini", "up", "Jouer juste après", () => act("next")));
        if (ops.includes("remove")) li.append(btn("mini", "x", "Retirer de la liste", () => act("remove")));
      }
      return li;
    };
    const drawList = () => {
      const q = lastQ || {}, has = !!(q.queue && q.queue.length);
      const tab = has && want !== "heard" ? "queue" : "heard"; // le choix tient, même si la liste s'absente
      const s = tab + "|" + JSON.stringify(has && tab === "queue" ? q.queue.map((x) => [x.id, x.current]) : (q.heard || []).map((x) => x.at)) + (q.why || "");
      if (s === sig) return;
      const top = sig.split("|")[0] === tab ? list.scrollTop : 0; sig = s;
      tabs.replaceChildren(...(has ? [["queue", "À suivre"], ["heard", "Écoutés"]] : [["heard", "Écoutés"]]).map(([k, l]) => { const b = el("button", "wb-tab", t(l)); b.setAttribute("aria-pressed", String(tab === k)); b.addEventListener("click", () => { want = k; drawList(); }); return b; }));
      const src = tab === "queue" ? q.queue : q.heard || [];
      list.replaceChildren(...src.map((x, i) => row(x, i, tab === "queue")));
      if (!has) list.append(el("p", "wb-note", q.why || (m.title && !/cider/i.test(m.app || "") ? t("Ce lecteur ne donne pas sa liste d'attente à Windows. Les morceaux entendus s'ajoutent ici.") : t("Les morceaux entendus s'ajoutent ici."))));
      list.scrollTop = top;
    };
    // Un lecteur qui démarre ou change de morceau donne sa liste en retard (rien,
    // ou l'ancienne) : elle est relue chaque seconde jusqu'à ce que le morceau
    // en cours soit le bon, sans jamais retenir le reste du widget.
    let songAt = 0, reading = 0;
    const plain = (x) => String(x || "").toLowerCase().replace(/[^\p{L}\p{N}]/gu, "");
    const settled = () => { const c = ((lastQ && lastQ.queue) || []).find((x) => x.current); return !!c && plain(c.title) === plain(m.title); };
    const readQueue = async () => {
      if (Date.now() - reading < 8000 || Date.now() - queueAt < (!settled() && Date.now() - songAt < 20000 ? 900 : 4000)) return;
      queueAt = reading = Date.now();
      try { const q = await host.api("GET", "/api/media/queue"); if (cur === w.ctx) { lastQ = q; drawList(); } } catch (_) {}
      reading = 0;
    };
    // Mode veille d'une page : l'horloge quand plus rien ne joue. Elle vit sans
    // le PC (éteint, en veille) ; un toucher rend le lecteur pour un moment.
    let heardOK = Date.now(), quiet = Date.now(), rest = null, restIv = 0;
    if (w.ctx.page && w.idle > 0) {
      rest = el("button", "wb-rest"); rest.type = "button"; rest.hidden = true; rest.setAttribute("aria-label", t("Revenir au lecteur"));
      const hm = own(el("span", "wb-time xl")), dd = own(el("span", "wb-artist")), was = own(el("span", "wb-album")), in_ = el("span", "wb-restin"); in_.append(hm, dd, was); rest.append(in_); w.ctx.box.append(rest);
      rest.addEventListener("click", () => { quiet = Date.now(); look(); });
      const look = () => {
        if (m.playing && Date.now() - heardOK < 15000) quiet = Date.now();
        const on = Date.now() - quiet >= w.idle * 60000;
        if (rest.hidden === on) { rest.hidden = !on; w.ctx.box.classList.toggle("resting", on); }
        if (!on) return;
        const d = new Date();
        hm.textContent = d.toLocaleTimeString(loc(), { hour: "2-digit", minute: "2-digit" }); dd.textContent = d.toLocaleDateString(loc(), { weekday: "long", day: "numeric", month: "long" });
        was.textContent = m.title ? [m.title, m.artist].filter(Boolean).join(" · ") : "";
        // Jamais tout à fait au même endroit : l'écran ne marque pas.
        const k = Math.floor(d / 60000); in_.style.transform = `translate(${Math.sin(k * 1.7) * 18}px, ${Math.cos(k * 1.1) * 14}px)`;
      };
      for (const ev of ["pointerdown", "keydown"]) body.addEventListener(ev, () => { quiet = Date.now(); });
      restIv = setInterval(look, 1000);
    }
    const live = setInterval(listen, 120);
    w.raf = requestAnimationFrame(beat);
    return {
      every: 1000,
      async tick() {
        const [x, vs, wv] = await Promise.all([host.api("GET", "/api/media"), host.api("GET", "/api/media/volume"), host.api("GET", "/api/media/wave")]);
        m = x; heardOK = Date.now(); heights = wv.key === (m.title || "") + "|" + (m.artist || "") ? wv.wave : [];
        player = vs.player.app || ""; vRow.hidden = !player; vApp.textContent = player;
        const v = player && !wantPC ? vs.player : vs.pc;
        vApp.setAttribute("aria-pressed", String(!wantPC)); vPC.setAttribute("aria-pressed", String(wantPC));
        mute._on = v.muted; setIco(mute, v.muted ? "mute" : "vol"); mute.classList.toggle("on", v.muted); vol.set(v.level);
        const k = (m.title || "") + "|" + (m.artist || "");
        if (k !== key) { key = k; queueAt = 0; hold = 0; songAt = Date.now(); }
        title.textContent = m.title || t(m.error ? "Rien en lecture" : "Lecture en cours"); artist.textContent = m.artist || ""; album.textContent = [m.album, m.app].filter(Boolean).join(" · ");
        setIco(play, m.playing ? "pause" : "play"); body.classList.toggle("playing", !!m.playing);
        // Juste après un saut, Windows annonce encore l'ancienne position.
        if (drag < 0 && !(Date.now() < hold && Math.abs((m.positionMs || 0) - pos()) > 2500)) st = { pos: m.positionMs || 0, dur: m.durationMs || 0, on: !!m.playing, at: performance.now() };
        wave.classList.toggle("fixed", !m.seek);
        shuffle.hidden = !m.canShuffle; shuffle.classList.toggle("on", !!m.shuffle); shuffle.setAttribute("aria-pressed", String(!!m.shuffle));
        repeat.hidden = !m.canRepeat; repeat.classList.toggle("on", !!m.repeat && m.repeat !== "off"); one.hidden = m.repeat !== "one";
        b10.hidden = f10.hidden = !m.seek || (!!m.music && m.site !== "YouTube");
        moves(); paint();
        if ((m.art || "") !== artId) {
          artId = m.art || "";
          let u = ""; if (artId) { try { u = await host.art(artId); } catch (_) { artId = null; } } // sans réponse : redemandée au relevé suivant
          if (artURL) URL.revokeObjectURL(artURL);
          artURL = u; pic.style.backgroundImage = bg.style.backgroundImage = u ? `url(${u})` : ""; pic.classList.toggle("has", !!u);
          // Miniature d'une vidéo : petite et large (150 points de large au mieux
          // dans un navigateur), montrée en entier plutôt qu'agrandie et coupée.
          const im = new Image(), id = artId; im.onload = () => { if (id !== artId) return; art.classList.toggle("wide", im.naturalWidth > im.naturalHeight * 1.3); art.style.setProperty("--w", Math.max(220, im.naturalWidth * 1.8) + "px"); }; im.onerror = () => art.classList.remove("wide");
          if (u) im.src = u; else art.classList.remove("wide");
        }
        readQueue();
      },
      stop() { if (sizeRO) sizeRO.disconnect(); clearInterval(live); clearInterval(restIv); cancelAnimationFrame(w.raf); if (artURL) URL.revokeObjectURL(artURL); },
    };
  };

  // -- performances
  VIEWS.perf = (body) => {
    const grid = el("div", "wb-tiles"), G = {};
    const span = 5 * 60000, unit = (v) => (v < 0 ? "–" : Math.round(v) + " %");
    [["cpu", "Processeur"], ["gpu", "Carte graphique"], ["ram", "Mémoire"]].forEach(([k, l], i) => {
      const c = el("div", "wb-tile"), v = own(el("b", "wb-num", "–")), s = own(el("small", "", "")), box = el("div", "wb-plot"), h = el("div", "wb-th2");
      h.append(el("span", "", t(l)), v); c.append(h, box, s); grid.append(c);
      G[k] = { v, s, i, chart: chart(box, { span, gap: 15000, range: pct, tip: (r) => new Date(r[0]).toLocaleTimeString("fr-FR") + " · " + unit(r[1]) }) };
    });
    const apps = el("div", "wb-tile wide"), rows = own(el("div", "wb-table"));
    apps.append(el("span", "wb-h", t("Applis qui demandent le plus")), rows);
    const foot = own(el("p", "wb-foot", "")), sub = el("p", "wb-note", t("Les 5 dernières minutes. Les mesures se font seulement quand un widget est affiché."));
    grid.append(apps); body.append(grid, foot, sub);
    return { every: 1500, async tick() {
      const d = await host.api("GET", "/api/perf?more=1"), p = d.now, go = t("Go");
      for (const k of ["cpu", "gpu", "ram"]) { const g = G[k]; g.v.textContent = unit(p[k]); g.v.classList.toggle("hot", p[k] >= 90); g.chart.set((d.past || []).map((r) => [r.at, r.v[g.i]])); }
      G.ram.s.textContent = p.ramTotal ? num(p.ramUsed, 1) + " / " + num(p.ramTotal, 0) + " " + go : "";
      const top = Math.max(1, ...(d.apps || []).map((a) => a.mb));
      rows.replaceChildren(...(d.apps || []).map((a) => { const r = el("div", "wb-tr"), bar = el("i", "wb-mini"), f = el("i"); f.style.width = (100 * a.mb) / top + "%"; bar.append(f); r.append(el("span", "", a.name), bar, el("em", "", a.mb >= 1024 ? num(a.mb / 1024, 1) + " " + go : a.mb + " " + t("Mo")), el("em", "", num(a.cpu, 1) + " %")); return r; }));
      foot.textContent = [p.diskTotal ? t("Disque") + " : " + num(p.diskFree) + " " + go + " " + t("libres") + " / " + num(p.diskTotal) + " " + go : "", p.uptime ? t("Allumé depuis") + " " + p.uptime : "", p.battery >= 0 ? t("Batterie") + " : " + p.battery + " %" : ""].filter(Boolean).join("   ·   ");
    } };
  };

  VIEWS.net = (body) => {
    const rate = (b) => (b < 0 ? "–" : b >= 1e6 ? num(b / 1e6, 1) + " " + t("Mo/s") : Math.round(b / 1e3) + " " + t("ko/s"));
    const grid = el("div", "wb-tiles two"), G = [["Réception", "down"], ["Envoi", "up"]].map(([l]) => {
      const c = el("div", "wb-tile"), v = own(el("b", "wb-num", "–")), box = el("div", "wb-plot tall"), h = el("div", "wb-th2"), s = own(el("small", ""));
      h.append(el("span", "", t(l)), v); c.append(h, box, s); grid.append(c);
      return { v, s, chart: chart(box, { span: 5 * 60000, gap: 15000, range: (rows) => [0, Math.max(5e4, ...rows.map((r) => r[1])) * 1.1], tip: (r) => new Date(r[0]).toLocaleTimeString("fr-FR") + " · " + rate(r[1]) }) };
    });
    const foot = own(el("p", "wb-foot", "")); body.append(grid, foot);
    return { every: 1500, async tick() {
      const d = await host.api("GET", "/api/net?more=1"), n = d.now;
      [n.down, n.up].forEach((v, i) => { const l = (d.past || []).map((r) => [r.at, r.v[i]]); G[i].v.textContent = rate(v); G[i].chart.set(l); G[i].s.textContent = t("Au plus haut") + " : " + rate(Math.max(0, ...l.map((r) => r[1]))); });
      foot.textContent = [n.ssid ? "Wi-Fi " + n.ssid : "", n.ip].filter(Boolean).join("   ·   ");
    } };
  };

  // -- météo
  VIEWS.weather = (body, w) => {
    const head = el("div", "wb-wx"), hours = el("div", "wb-tile wide"), days = el("div", "wb-days"), box = el("div", "wb-plot tall"), strip = own(el("div", "wb-hours"));
    hours.append(el("span", "wb-h", t("Les 24 prochaines heures")), box, strip); body.append(head, hours, days);
    const deg = (v) => Math.round(v) + "°";
    const line = chart(box, { signed: true, range: (r) => { const v = r.map((x) => x[1]); return [Math.min(...v) - 1.5, Math.max(...v) + 1.5]; }, tip: (r) => r[2] + " · " + deg(r[1]) + " · " + t("pluie") + " " + Math.round(r[3]) + " %" });
    const hh = (s) => { const d = new Date(s); return d.toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" }); };
    return { every: 600000, async tick() {
      const city = (w.opts && w.opts.city) || "";
      if (!city) { head.replaceChildren(el("p", "wb-note", t("Ville à choisir dans les réglages du widget."))); hours.hidden = true; return; }
      const f = await host.api("GET", "/api/weather/days?city=" + encodeURIComponent(city)), d0 = f.days[0] || {};
      const big = own(el("b", "wb-huge", deg(f.temp))), txt = el("div", ""), facts = own(el("div", "wb-facts"));
      txt.append(own(el("div", "wb-title", f.city)), own(el("p", "wb-artist", f.cond)));
      const fact = (l, v) => { const c = el("span", ""); c.append(el("small", "", l), el("b", "", v)); return c; };
      facts.append(fact(t("Ressenti"), deg(f.feels)), fact(t("Humidité"), Math.round(f.humidity) + " %"), fact(t("Vent"), Math.round(f.wind) + " km/h"), ...(d0.sunrise ? [fact(t("Soleil"), hh(d0.sunrise) + " – " + hh(d0.sunset))] : []));
      head.replaceChildren(own(el("span", "wb-sky", wmo(f.code))), big, txt, facts);
      line.set(f.hours.map((h) => [new Date(h.time).getTime(), h.temp, hh(h.time), h.rain]));
      strip.replaceChildren(...f.hours.filter((_, i) => i % 3 === 0).map((h) => { const c = el("span", ""); c.append(el("small", "", hh(h.time)), el("b", "", wmo(h.code)), el("em", "", Math.round(h.rain) + " %")); return c; }));
      const lo = Math.min(...f.days.map((d) => d.min)), hi = Math.max(...f.days.map((d) => d.max));
      days.replaceChildren(...f.days.map((d, i) => {
        const r = own(el("div", "wb-day")), bar = el("i", "wb-temp"), s = el("i"), rain = el("em", "");
        s.style.left = (100 * (d.min - lo)) / Math.max(1, hi - lo) + "%"; s.style.right = (100 * (hi - d.max)) / Math.max(1, hi - lo) + "%"; bar.append(s);
        rain.append(ico("drop"), document.createTextNode(Math.round(d.rain) + " %"));
        const nm = new Date(d.date + "T12:00").toLocaleDateString("fr-FR", { weekday: "long" });
        const ic = el("b", "", wmo(d.code)); ic.title = d.cond;
        r.append(el("span", "", i ? nm[0].toUpperCase() + nm.slice(1) : t("Aujourd'hui")), ic, rain, el("small", "", deg(d.min)), bar, el("small", "", deg(d.max)));
        return r;
      }));
    } };
  };

  // -- son
  VIEWS.mixer = VIEWS.volume = (body) => {
    const mk = (name, app) => {
      const r = el("div", "wb-mix"), n = own(el("span", "wb-mixn", name)), v = own(el("b", "", ""));
      const s = slider({ label: name, send: (level) => host.api("POST", "/api/volume", app ? { app, level } : { level }), show: (level) => { v.textContent = level; } });
      const b = btn("", "vol", "Couper ou rétablir le son", () => send("/api/volume", app ? { app, muted: !b._on } : { muted: !b._on }));
      r.append(n, b, s, v);
      r.set = (level, muted) => { s.set(level); b._on = muted; setIco(b, muted ? "mute" : "vol"); b.classList.toggle("on", muted); r.classList.toggle("off", muted); };
      return r;
    };
    const master = mk(t("Volume du PC")), list = el("div", "wb-mixes"), rows = new Map(), none = el("p", "wb-note", t("Aucune appli ne joue de son."));
    master.classList.add("master"); body.append(master, el("span", "wb-h", t("Applis")), list);
    return { every: 1500, async tick() {
      const d = await host.api("GET", "/api/volume?apps=1"); master.set(d.level, !!d.muted);
      const seen = new Set();
      for (const a of d.apps || []) { seen.add(a.name); if (!rows.has(a.name)) { const r = mk(a.name, a.name); rows.set(a.name, r); list.append(r); } rows.get(a.name).set(a.level, !!a.muted); }
      for (const [k, r] of rows) if (!seen.has(k) && !r.contains(document.activeElement) && !r.querySelector(".sl").busy) { r.remove(); rows.delete(k); }
      if (!rows.size) list.append(none); else none.remove();
    } };
  };

  // -- batteries
  VIEWS.batteries = (body) => {
    const grid = el("div", "wb-tiles auto"), foot = el("div", "wb-foot");
    foot.append(btn("text", "sync", "", async (b) => { b.disabled = true; try { draw(await host.api("POST", "/api/batteries/refresh", {})); } catch (e) { tell(e); } b.disabled = false; }, t("Relire maintenant")));
    body.append(grid, foot);
    const draw = (r) => {
      const low = r.low || 15, l = r.devices || [];
      grid.replaceChildren(...(l.length ? l.map((d) => {
        const c = el("div", "wb-tile wb-bat" + (d.connected ? "" : " off") + (d.level >= 0 && d.level <= low && !d.charging ? " low" : "")), cell = el("div", "wb-cell"), f = el("i"), n = own(el("b", "wb-num", d.level < 0 ? "–" : (d.approx ? "≈ " : "") + d.level + " %"));
        f.style.width = Math.max(0, d.level) + "%"; cell.append(f); if (d.charging && d.connected) cell.append(ico("bolt"));
        c.append(own(el("span", "wb-h", d.name)), cell, n, el("small", "", t(!d.connected ? "Hors ligne : dernier niveau connu" : d.full ? "Chargé" : d.charging ? "En charge" : d.level >= 0 && d.level <= low ? "À recharger" : "Sur batterie")));
        return c;
      }) : [el("p", "wb-note", t("Aucun appareil sans fil trouvé sur le PC."))]));
    };
    return { every: 20000, async tick() { draw(await host.api("GET", "/api/batteries")); } };
  };

  // -- OBS
  VIEWS.obs = (body) => {
    const state = el("div", "wb-live"), scenes = el("div", "wb-scenes"), acts = el("div", "wb-acts"), msg = el("p", "wb-note", "");
    const a = (op, l) => { const b = btn("text", "", "", () => send("/api/obs/" + op, {}, 400), t(l)); acts.append(b); return b; };
    const rec = a("record", "Enregistrer"), pause = a("pause", "Pause"), stream = a("stream", "Direct"), rep = a("replay", "Garder les derniers instants");
    body.append(state, acts, el("span", "wb-h", t("Scènes")), scenes, msg);
    return { every: 1500, async tick() {
      const o = await host.api("GET", "/api/obs?scenes=1"), ok = o.connected && !o.off;
      acts.hidden = scenes.hidden = !ok; msg.textContent = o.off ? t("Connexion OBS à activer sur le PC (page Connexions).") : ok ? "" : t("OBS est fermé.");
      state.replaceChildren(...[o.recording && [o.paused ? "Enregistrement en pause" : "Enregistrement", "rec"], o.streaming && ["En direct", "air"]].filter(Boolean).map(([l, c]) => el("span", "wb-pill " + c, t(l))));
      if (!ok) return;
      rec.classList.toggle("on", !!o.recording); rec.lastChild.textContent = t(o.recording ? "Arrêter l'enregistrement" : "Enregistrer");
      pause.hidden = !o.recording; pause.classList.toggle("on", !!o.paused); stream.classList.toggle("on", !!o.streaming); stream.lastChild.textContent = t(o.streaming ? "Arrêter le direct" : "Passer en direct"); rep.hidden = false;
      const s = JSON.stringify([o.scenes, o.scene]); if (scenes._s === s) return; scenes._s = s;
      scenes.replaceChildren(...(o.scenes || []).map((n) => { const b = own(el("button", "wb-scene" + (n === o.scene ? " on" : ""), n)); b.setAttribute("aria-pressed", String(n === o.scene)); b.addEventListener("click", () => { if (host.haptic) host.haptic(); send("/api/obs/scene", { scene: n }, 300); }); return b; }));
    } };
  };

  // -- presse-papier
  VIEWS.clip = (body) => {
    const q = el("input", "wb-search"); q.type = "search"; q.placeholder = t("Chercher dans le presse-papier"); q.setAttribute("aria-label", q.placeholder);
    const list = el("div", "wb-clips"); body.append(q, list);
    let all = [], sig = "";
    const draw = () => {
      const s = q.value.trim().toLowerCase(), l = all.filter((c) => !s || c.text.toLowerCase().includes(s));
      list.replaceChildren(...(l.length ? l.map((c) => {
        const b = el("button", "wb-clip"), tx = own(el("span", "", c.text.slice(0, 600)));
        b.append(tx, ico("copy")); if (c.at) b.append(own(el("small", "", new Date(c.at).toLocaleString("fr-FR", { weekday: "short", hour: "2-digit", minute: "2-digit" }))));
        b.addEventListener("click", async () => { if (host.haptic) host.haptic(); try { await host.copy(c); } catch (e) { tell(e); } });
        return b;
      }) : [el("p", "wb-note", t(all.length ? "Rien trouvé." : "Rien de copié pour l'instant."))]));
    };
    q.addEventListener("input", draw);
    return { every: 3000, async tick() { all = await host.clips(); const s = all.map((c) => c.id).join("|"); if (s !== sig || !list.firstChild) { sig = s; draw(); } } };
  };

  // -- minuteur : le même que celui du widget, en grand
  VIEWS.timer = (body, w) => {
    const T = w.timer, disp = own(el("div", "wb-time", "")), ring = el("div", "wb-ring"), go = btn("wb-main", "play", "Démarrer ou mettre en pause", () => { T.toggle(); draw(); });
    ring.append(disp); const row = el("div", "wb-ctl"); row.append(btn("", "sync", "Remettre à zéro", () => { T.reset(); draw(); }), go, btn("text", "", "", () => { T.add(60); draw(); }, "+ 1 min"));
    const pre = el("div", "wb-acts"); [1, 3, 5, 10, 15, 25, 45, 60].forEach((n) => pre.append(btn("text", "", "", () => { T.set(n * 60); draw(); }, n + " min")));
    body.classList.add("wb-center"); body.append(ring, row, pre);
    const draw = () => { const s = T.get(), left = s.end ? Math.max(0, (s.end - Date.now()) / 1000) : s.left; disp.textContent = clock(Math.ceil(left) * 1000); ring.style.setProperty("--p", s.total ? (100 * left) / s.total + "%" : "0%"); setIco(go, s.end ? "pause" : "play"); ring.classList.toggle("over", !s.end && left <= 0); };
    return { every: 200, async tick() { draw(); } };
  };

  // -- heure et date
  const zone = (o) => { const z = ((o && o.tz) || "").trim(); try { new Intl.DateTimeFormat("fr-FR", { timeZone: z || undefined }); return z || undefined; } catch (_) { return undefined; } };
  VIEWS.clock = VIEWS.date = (body, w) => {
    const tz = zone(w.opts), time = own(el("div", "wb-time xl", "")), day = own(el("p", "wb-artist", "")), cal = own(el("div", "wb-cal"));
    body.classList.add("wb-center"); body.append(time, day, cal);
    let shown = "";
    return { every: 500, async tick() {
      const d = new Date(), f = (o) => new Intl.DateTimeFormat(loc(), { ...o, timeZone: tz }).format(d);
      time.textContent = f({ hour: "2-digit", minute: "2-digit", second: "2-digit" });
      const full = f({ weekday: "long", day: "numeric", month: "long", year: "numeric" }); if (full === shown) return;
      shown = day.textContent = full;
      const [y, mo, dd] = new Intl.DateTimeFormat("en-CA", { timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit" }).format(d).split("-").map(Number);
      const first = (new Date(y, mo - 1, 1).getDay() + 6) % 7, n = new Date(y, mo, 0).getDate(), cells = [];
      for (let i = 0; i < 7; i++) cells.push(el("small", "", new Date(2024, 0, 1 + i).toLocaleDateString("fr-FR", { weekday: "short" }).slice(0, 2)));
      for (let i = 0; i < first; i++) cells.push(el("span", ""));
      for (let i = 1; i <= n; i++) cells.push(el("span", i === dd ? "on" : (first + i - 1) % 7 > 4 ? "we" : "", String(i)));
      cal.replaceChildren(...cells);
    } };
  };

  // -- un widget de connexion (« p.ma-lampe.salon ») : w.kind dit lequel
  VIEWS.plugin = (body, w) => {
    const id = w.kind.slice(2), head = own(el("span", "wb-h wb-pname")), note = el("p", "wb-note wb-pnote"), main = el("div", "wb-plug");
    note.hidden = true; body.append(head, note, main);
    const post = (b) => host.api("POST", "/api/pwidget", { id, ...b }), may = () => !(host.locked && host.locked());
    const again = (ms) => setTimeout(() => { if (cur === w.ctx) run(cur); }, ms);
    const act = async (b) => { if (!may()) return; try { await post(b); } catch (e) { tell(e); } again(300); };
    const opt = { big: true, call: post, may, after: () => { again(350); again(1100); } };
    const say = (d) => {
      const name = d.plugin || id.split(".")[0];
      if (d.gone) return t(d.installed ? "Ce widget n'existe plus dans la connexion « {} ». La page garde son réglage et revient avec lui." : "La connexion « {} » n'est plus installée. La page garde son réglage et revient avec elle.").replace("{}", name);
      if (d.off) return t("La connexion « {} » est désactivée. L'activer sur le PC (page Connexions) fait revenir la page.").replace("{}", name);
      return d.trouble || "";
    };
    let sig = "", draw = null;
    const KINDS = {
      stats() {
        const box = el("div", "wb-plines"); main.append(box);
        return (d) => {
          const l = d.values || [];
          if (isLines(l)) { box.className = "wb-plines pls big" + ["tier", "nolive", "muted"].filter((c) => box.classList.contains(c)).map((c) => " " + c).join(""); lines(box, l, opt); return; }
          plainStats(box); box.className = "wb-pstats";
          while (box.children.length > l.length) box.lastChild.remove();
          while (box.children.length < l.length) { const c = el("div", "wb-tile"), b = el("i", "wb-mini"); b.append(el("i")); c.append(own(el("span", "wb-h")), own(el("b", "wb-num")), b); box.append(c); }
          l.forEach((v, i) => { const [n, b, g] = box.children[i].children; n.textContent = v.label; b.textContent = v.value ? v.value + (v.unit ? " " + v.unit : "") : "—"; b.classList.toggle("hot", !!v.hot); g.hidden = !(v.pct >= 0); g.firstChild.style.width = Math.max(0, v.pct) + "%"; });
        };
      },
      value() {
        const b = own(el("b", "wb-time xl wb-pval")), g = el("i", "wb-mini wb-pgauge"); g.append(el("i")); main.append(b, g); main.classList.add("mid");
        return (d) => { b.textContent = d.value ? d.value + (d.unit ? " " + d.unit : "") : "—"; b.classList.toggle("long", b.textContent.length > 9); b.classList.toggle("hot", !!d.hot); g.hidden = !(d.pct >= 0); g.firstChild.style.width = Math.max(0, d.pct) + "%"; };
      },
      toggle() {
        const b = el("button", "wb-ptoggle"), s = el("span", ""); b.type = "button"; b.append(s); b.addEventListener("click", () => { if (host.haptic) host.haptic(); act({ toggle: true }); }); main.append(b); main.classList.add("mid");
        return (d) => { s.textContent = t(d.on ? "Allumé" : "Éteint"); b.classList.toggle("on", !!d.on); b.setAttribute("aria-pressed", String(!!d.on)); b.setAttribute("aria-label", d.name); };
      },
      buttons(d0) {
        const all = d0.buttons || [], q = el("input", "wb-search"), grid = el("div", "wb-scenes wb-pgrid"), pins = el("div", "wb-scenes wb-ppins");
        q.type = "search"; q.placeholder = t("Filtrer…"); q.setAttribute("aria-label", t("Filtrer")); q.hidden = all.length <= 16;
        const mk = (l, button) => { const b = own(el("button", "wb-scene", l)); b.type = "button"; b.dataset.i = button; b.addEventListener("click", () => { if (host.haptic) host.haptic(); act({ button }); }); return b; };
        all.forEach((l, i) => ((d0.pin || [])[i] && all.length > 6 ? pins : grid).append(mk(l, i)));
        q.addEventListener("input", () => { const s = q.value.trim().toLowerCase(); for (const b of grid.children) b.hidden = !!s && !b.textContent.toLowerCase().includes(s); });
        main.append(q, grid, pins); pins.hidden = !pins.children.length;
        return (d) => { for (const b of [...grid.children, ...pins.children]) { const i = +b.dataset.i, on = !!(d.active || [])[i]; b.classList.toggle("on", on); b.classList.toggle("alert", on && !!(d.alert || [])[i]); b.setAttribute("aria-pressed", String(on)); } };
      },
    };
    const view = { every: 1000, async tick() {
      const d = await host.api("GET", "/api/pwidget?page=1&id=" + encodeURIComponent(id));
      if (cur !== w.ctx) return;
      // Le rythme de la connexion, sans dépasser 5 s : la lecture se fait dans la mémoire du PC.
      view.every = Math.max(1, Math.min(5, d.every || 5)) * 1000;
      const msg = say(d), out = !!(d.gone || d.off);
      if (note.textContent !== msg) note.textContent = msg; note.hidden = !msg; body.classList.toggle("wb-pout", out);
      main.hidden = out; head.textContent = out ? "" : d.name; if (out) return;
      const s = JSON.stringify([d.kind, d.buttons, d.pin]);
      if (s !== sig) { sig = s; main.replaceChildren(); main.className = "wb-plug k-" + d.kind; draw = KINDS[d.kind] ? KINDS[d.kind](d) : () => {}; }
      draw(d);
    } };
    return view;
  };
  // « p.<connexion>.<widget> » : une seule vue pour tous les widgets de connexion.
  const isPlugin = (kind) => String(kind).startsWith("p.");
  const viewOf = (kind) => (isPlugin(kind) ? VIEWS.plugin : kind === "plugin" ? undefined : VIEWS[kind]);

  // ------------------------------------------------------------ ouvrir, fermer
  // Relit au rythme de la vue, qui peut changer (connexion).
  function pace(c) {
    if (c.rate === c.view.every) return;
    clearInterval(c.iv); c.rate = c.view.every;
    c.iv = setInterval(() => { if (!document.hidden && !c.off) run(c); }, c.rate);
  }
  async function run(c) {
    if (c.busy) return; c.busy = true;
    try { await c.view.tick(); if (c.failed) { c.failed = false; c.err.hidden = true; } }
    catch (e) { if (cur === c && !c.failed) { c.failed = true; c.err.hidden = false; c.err.textContent = e.message || t("Le PC ne répond pas."); } }
    c.busy = false; if (cur === c) pace(c);
  }
  function flip(box, from, back) {
    if (!from || still() || !box.animate || !from.width) return Promise.resolve();
    const to = box.getBoundingClientRect();
    const a = { transform: `translate(${from.left - to.left}px, ${from.top - to.top}px) scale(${from.width / to.width}, ${from.height / to.height})`, opacity: back ? 0 : 0.35 };
    const k = [a, { transform: "none", opacity: 1 }];
    return box.animate(back ? k.reverse() : k, { duration: back ? 230 : 340, easing: back ? "cubic-bezier(.4,0,.8,.4)" : "cubic-bezier(.2,.9,.25,1)", fill: back ? "forwards" : "none" }).finished.catch(() => {});
  }
  function close(fromBack) {
    const c = cur; if (!c) return Promise.resolve();
    cur = null; clearInterval(c.iv); if (c.view.stop) c.view.stop();
    document.removeEventListener("keydown", c.key, true); window.removeEventListener("resize", c.size);
    document.documentElement.classList.remove("wb-on");
    // L'entrée d'historique s'enlève un peu après : une réouverture immédiate la reprend.
    if (c.pushed && !fromBack) setTimeout(() => { if (!cur && !backs && history.state && history.state.wb) { backs++; history.back(); } }, 500);
    c.veil.classList.add("bye");
    const r = c.card && c.card.isConnected ? c.card.getBoundingClientRect() : null;
    return flip(c.box, r, true).then(() => { c.veil.remove(); const f = c.card && c.card.querySelector(".wb-open"); if (f && c.byKey) f.focus({ preventScroll: true }); });
  }
  // Une page entière pour un seul widget. Redessiner la page garde la vue en
  // place ; elle s'arrête quand sa page n'est plus à l'écran.
  function mount(slot, w, h) {
    if (!viewOf(w.kind) || (w.kind === "timer" && !w.timer)) return false;
    const sig = JSON.stringify([w.kind, w.opts || {}, w.idle || 0]);
    slot.classList.add("wb-slot");
    if (cur && cur.page === sig) {
      if (cur.box.parentNode !== slot) slot.replaceChildren(cur.box);
      cur.fit(); run(cur); return true;
    }
    if (cur) { if (cur.page) unmount(); else close(); }
    host = h; style();
    const box = el("section", "wb-box wb-page"), body = el("div", "wb-body"), err = el("p", "wb-err"); err.hidden = true;
    box.setAttribute("aria-label", t(w.title || "")); box.dataset.kind = isPlugin(w.kind) ? "plugin" : w.kind; box.append(err, body);
    if (h.menu) { const b = el("button", "wb-grab wb-more", "…"); b.type = "button"; b.title = t("Page…"); b.setAttribute("aria-label", t("Page…")); b.addEventListener("click", () => h.menu()); box.append(b); }
    const c = { box, err, page: sig, off: false };
    // Du haut de la place jusqu'au bas de l'écran.
    c.fit = () => {
      const p = box.parentNode; if (!p) return;
      let top = p.getBoundingClientRect().top; // page remise en haut, où qu'elle ait défilé
      for (let e = p.parentNode; e && e.nodeType === 1; e = e.parentNode) top += e.scrollTop;
      const v = Math.max(200, Math.floor(innerHeight - top - (h.below ? h.below() : 32))) + "px";
      if (p.style.height !== v) p.style.height = v;
    };
    w.ctx = c; cur = c;
    c.view = viewOf(w.kind)(body, w);
    slot.replaceChildren(box); c.fit();
    c.size = () => { c.fit(); run(c); }; window.addEventListener("resize", c.size);
    run(c); pace(c);
    c.watch = setInterval(() => {
      if (!box.isConnected) { if (cur === c) unmount(); return; }
      const off = !box.offsetParent; if (!off) c.fit();
      if (c.off && !off) { c.off = off; run(c); } c.off = off;
    }, 1000);
    return true;
  }
  function unmount() {
    const c = cur; if (!c || !c.page) return;
    cur = null; clearInterval(c.iv); clearInterval(c.watch); if (c.view.stop) c.view.stop();
    window.removeEventListener("resize", c.size); c.box.remove();
  }
  function open(w, h) {
    if (cur && cur.page && !cur.box.offsetParent) unmount();
    if (cur || !viewOf(w.kind) || (w.kind === "timer" && !w.timer)) return false;
    host = h; style();
    const veil = el("div", "wb-veil"), box = el("div", "wb-box"), top = el("div", "wb-top"), body = el("div", "wb-body"), err = el("p", "wb-err"); err.hidden = true;
    box.setAttribute("role", "dialog"); box.setAttribute("aria-modal", "true"); box.setAttribute("aria-label", t(w.title || "")); box.tabIndex = -1; box.dataset.kind = isPlugin(w.kind) ? "plugin" : w.kind;
    const grab = el("button", "wb-grab"); grab.type = "button"; grab.title = t("Réduire"); grab.setAttribute("aria-label", t("Réduire")); grab.append(ico("down"));
    grab.addEventListener("click", () => close());
    top.append(el("span", "wb-name", t(w.title || "")), grab); box.append(top, err, body); veil.append(box);
    const c = { veil, box, card: w.card, err, byKey: !!w.byKey };
    w.ctx = c; cur = c;
    c.view = viewOf(w.kind)(body, w);
    document.body.append(veil); document.documentElement.classList.add("wb-on");
    // Un clic sur le bord : le widget reprend sa place.
    veil.addEventListener("click", (e) => { if (e.target === veil) close(); });
    // Glisser l'en-tête vers le bas aussi.
    let y0 = 0, dy = 0, held = false;
    top.addEventListener("pointerdown", (e) => { if (e.target.closest("button")) return; held = true; y0 = e.clientY; dy = 0; top.setPointerCapture(e.pointerId); });
    top.addEventListener("pointermove", (e) => { if (!held) return; dy = Math.max(0, e.clientY - y0); box.style.transform = dy ? `translateY(${dy}px)` : ""; });
    const drop = () => { if (!held) return; held = false; if (dy > 90) close(); else if (dy) { box.style.transition = "transform .2s"; box.style.transform = ""; setTimeout(() => { box.style.transition = ""; }, 220); } };
    top.addEventListener("pointerup", drop); top.addEventListener("pointercancel", drop);
    c.key = (e) => {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); return; }
      if (e.key !== "Tab") return;
      const f = [...box.querySelectorAll("button, input, [tabindex='0']")].filter((x) => x.offsetParent && !x.disabled); if (!f.length) return;
      const i = f.indexOf(document.activeElement);
      if (i < 0 || (e.shiftKey && i === 0) || (!e.shiftKey && i === f.length - 1)) { e.preventDefault(); f[e.shiftKey ? f.length - 1 : 0].focus(); }
    };
    document.addEventListener("keydown", c.key, true);
    c.size = () => run(c); window.addEventListener("resize", c.size);
    // Téléphone : le bouton Retour réduit le widget au lieu de quitter la page.
    if (h.touch) { try { if (!(history.state && history.state.wb) || backs) history.pushState({ wb: 1 }, ""); c.pushed = true; } catch (_) {} }
    flip(box, w.card && w.card.getBoundingClientRect(), false);
    box.focus({ preventScroll: true });
    run(c); pace(c);
    return true;
  }
  // Rend un widget cliquable : toute la carte, sauf ses boutons et ses curseurs,
  // plus un petit bouton pour le clavier et les lecteurs d'écran.
  function attach(card, make, may) {
    const w0 = make(); if (!viewOf(w0.kind)) return;
    const go = (byKey) => { if (may && !may()) return; open({ ...make(), card, byKey }, w0.host); };
    card.classList.add("wb-can");
    const b = el("button", "wb-open"); b.type = "button"; b.setAttribute("aria-label", t("Ouvrir en grand")); b.title = t("Ouvrir en grand");
    b.innerHTML = '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9.5 3H13v3.500M13 3 9 7M6.5 13H3V9.500M3 13l4-4"/></svg>';
    b.addEventListener("click", (e) => { e.stopPropagation(); go(e.detail === 0); });
    card.append(b);
    card.addEventListener("click", (e) => { if (e.defaultPrevented || e.target.closest("button, input, select, textarea, a, label, .sl")) return; go(false); });
  }

  window.addEventListener("popstate", () => { if (backs > 0) backs--; else if (cur && cur.pushed) close(true); });

  const CSS = `
html.wb-on { overflow: hidden; } html.wb-on .toast { z-index: 90; }
.wb-can { cursor: pointer; position: relative; }
.wb-open { position: absolute; top: 7px; right: 7px; z-index: 3; width: 26px; height: 26px; padding: 5px; border: 0; border-radius: 8px; background: transparent; color: inherit; opacity: 0; cursor: pointer; box-shadow: none; transition: opacity .15s; }
.wb-open svg { width: 100%; height: 100%; display: block; }
.wb-can:hover .wb-open { opacity: .6; } .wb-open:hover, .wb-open:focus-visible { opacity: 1 !important; }
@media (hover: none) { .wb-open { opacity: .38; } }
.editing .wb-open { display: none; }
.wb-veil { --wb-mark: var(--accent); --wb-line: var(--line); position: fixed; inset: 0; z-index: 80; display: grid; place-items: center; padding: max(26px, env(safe-area-inset-top)) 26px max(26px, env(safe-area-inset-bottom)); background: rgba(8,8,8,.55); -webkit-backdrop-filter: blur(10px); backdrop-filter: blur(10px); animation: wb-in .22s ease-out; cursor: zoom-out; }
.wb-veil.bye { background: transparent; -webkit-backdrop-filter: none; backdrop-filter: none; pointer-events: none; transition: background .2s; }
@keyframes wb-in { from { opacity: 0; } }
.wb-box { position: relative; width: min(1120px, 100%); max-height: min(760px, 100%); min-height: min(500px, 100%); box-sizing: border-box; display: flex; flex-direction: column; overflow: hidden; border-radius: 24px; background: var(--bg); color: var(--ink); box-shadow: 0 30px 80px rgba(0,0,0,.45), 0 0 0 1px color-mix(in srgb, var(--ink) 10%, transparent); transform-origin: 0 0; outline: 0; cursor: default; }
.wb-box *, .wb-box *::before { box-sizing: border-box; }
.wb-box [hidden] { display: none !important; }
.wb-top { position: relative; z-index: 2; flex: none; display: flex; align-items: center; justify-content: space-between; padding: 14px 16px 6px 24px; touch-action: none; }
.wb-name { font-size: 14px; font-weight: 650; color: var(--muted); }
.wb-grab { width: 44px; height: 36px; border: 0; border-radius: 12px; background: color-mix(in srgb, var(--ink) 9%, transparent); color: inherit; display: grid; place-items: center; cursor: pointer; box-shadow: none; padding: 0; }
.wb-body { position: relative; flex: 1; min-height: 0; overflow: auto; overscroll-behavior: contain; padding: 8px 24px 24px; display: flex; flex-direction: column; gap: 16px; }
.wb-i { display: inline-grid; } .wb-i svg { width: 24px; height: 24px; display: block; }
.wb-err { margin: 0 24px; padding: 8px 12px; border-radius: 10px; background: color-mix(in srgb, var(--danger) 16%, transparent); position: relative; z-index: 2; }
.wb-b { border: 0; min-width: 46px; height: 46px; padding: 0 10px; border-radius: 23px; background: transparent; color: inherit; display: inline-flex; align-items: center; justify-content: center; gap: 8px; position: relative; cursor: pointer; font: 600 15px/1 inherit; font-family: inherit; box-shadow: none; }
.wb-b:hover, .wb-grab:hover { background: color-mix(in srgb, currentColor 14%, transparent); }
.wb-b:active { transform: scale(.94); }
.wb-b.on { color: var(--accent); }
.wb-b.wb-main { flex: none; width: 66px; padding: 0; height: 66px; border-radius: 50%; background: var(--ink); color: var(--bg); } .wb-b.wb-main .wb-i svg { width: 32px; height: 32px; }
.wb-b.text { background: color-mix(in srgb, var(--ink) 9%, transparent); padding: 0 18px; } .wb-b.text.on { background: var(--accent); color: var(--accent-ink, #fff); }
.wb-b.mini { min-width: 38px; height: 38px; padding: 0; opacity: .6; } .wb-b.mini .wb-i svg { width: 19px; height: 19px; }
.wb-box button:focus-visible, .wb-box input:focus-visible, .wb-box canvas:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.wb-title { margin: 0; text-transform: none; letter-spacing: 0; color: inherit; font-size: clamp(22px, 3.1vw, 34px); line-height: 1.15; font-weight: 750; overflow-wrap: anywhere; }
.wb-artist { margin: 4px 0 0; font-size: clamp(16px, 1.8vw, 20px); opacity: .82; } .wb-album { margin: 4px 0 0; font-size: 14px; opacity: .6; }
.wb-h { font-size: 14px; font-weight: 650; color: var(--muted); }
.wb-note { margin: 0; color: var(--muted); font-size: 14.5px; } .wb-foot { margin: 0; color: var(--muted); }
.wb-box[data-kind="media"], .wb-box[data-kind="timer"], .wb-box[data-kind="clock"], .wb-box[data-kind="date"], .wb-box[data-kind="weather"] { height: min(760px, 100%); }
/* Média : une salle sombre, éclairée par la pochette. */
.wb-box[data-kind="media"] { background: #121214; color: #fff; --ink: #fff; --bg: #121214; --muted: rgba(255,255,255,.64); }
.wb-media { display: grid; grid-template: "art info" auto "side side" minmax(0, 1fr) / minmax(0, 38%) minmax(0, 1fr); gap: 20px 32px; overflow: hidden; }
.wb-bg { position: absolute; inset: -80px; background: center / cover; filter: blur(60px) brightness(.42) saturate(1.4); transform: scale(1.1); pointer-events: none; transition: background-image .6s; }
.wb-box[data-kind="media"] .wb-body, .wb-box[data-kind="media"] { isolation: isolate; } .wb-media { position: static; } .wb-media > :not(.wb-bg) { position: relative; } .wb-bg { z-index: -1; }
.wb-art { grid-area: art; align-self: end; justify-self: center; width: min(100%, 38vh, 320px); aspect-ratio: 1; margin-top: 88px; }
.wb-art.wide { aspect-ratio: 16 / 9; width: min(100%, 60vh, 420px, var(--w, 420px)); }
.wb-pic { position: absolute; inset: 0; border-radius: 16px; background: rgba(255,255,255,.1) center / cover; display: grid; place-items: center; box-shadow: 0 18px 50px rgba(0,0,0,.5); } .wb-pic .wb-i svg { width: 80px; height: 80px; opacity: .4; } .wb-pic.has .wb-i { display: none; }
.wb-bars { position: absolute; left: 0; bottom: 0; width: 100%; height: 34%; border-radius: 0 0 16px 16px; background: linear-gradient(transparent, rgba(0,0,0,.5)); padding: 0 8px; }
.wb-bars[hidden] { display: none; } .wb-b.wb-eq { position: absolute; right: 8px; top: 8px; width: 40px; height: 40px; min-width: 0; background: rgba(0,0,0,.42); color: #fff; opacity: .6; } .wb-b.wb-eq.on, .wb-b.wb-eq:hover { background: rgba(0,0,0,.55); opacity: 1; }
.wb-vsrc { justify-content: center; } .wb-vsrc[hidden] { display: none; } .wb-vsrc .wb-tab { font-size: 13px; padding: 7px 13px; }
.wb-clic { position: absolute !important; right: 12%; bottom: calc(100% - 2px); pointer-events: none; z-index: 2; }
.wb-info { grid-area: info; align-self: end; min-width: 0; }
.wb-wave { display: block; width: 100%; height: 64px; margin-top: 18px; cursor: pointer; touch-action: none; border-radius: 6px; } .wb-wave.fixed { cursor: default; }
.wb-times { display: flex; justify-content: space-between; font-size: 13px; opacity: .75; font-variant-numeric: tabular-nums; margin-top: 4px; }
.wb-ctl { display: flex; align-items: center; justify-content: center; gap: clamp(4px, 1.4vw, 16px); margin-top: 8px; }
.wb-one { position: absolute; right: 8px; top: 7px; font-size: 10px; font-weight: 800; }
.wb-vol { display: flex; align-items: center; gap: 10px; margin-top: 6px; } .wb-vol b { width: 2.2em; text-align: right; font-variant-numeric: tabular-nums; }
.wb-side { grid-area: side; min-height: 0; display: flex; flex-direction: column; gap: 8px; }
.wb-tabs { display: flex; gap: 6px; } .wb-tab { border: 0; border-radius: 16px; padding: 8px 15px; background: transparent; color: inherit; opacity: .65; font: 650 14px/1 inherit; font-family: inherit; cursor: pointer; box-shadow: none; } .wb-tab[aria-pressed="true"] { background: rgba(255,255,255,.16); opacity: 1; }
.wb-list { overflow: auto; overscroll-behavior: contain; min-height: 0; flex: 1; display: grid; align-content: start; grid-template-columns: repeat(auto-fill, minmax(min(100%, 420px), 1fr)); column-gap: 18px; }
.wb-row { display: flex; align-items: center; border-radius: 12px; min-width: 0; } .wb-row:hover { background: rgba(255,255,255,.08); } .wb-row.on { background: rgba(255,255,255,.13); }
.wb-pick { flex: 1; min-width: 0; display: flex; align-items: center; gap: 12px; padding: 7px 8px; border: 0; background: transparent; color: inherit; font: inherit; text-align: left; box-shadow: none; } button.wb-pick { cursor: pointer; }
.wb-pick em { font-style: normal; font-size: 13px; opacity: .6; font-variant-numeric: tabular-nums; } .wb-th { position: relative; width: 42px; height: 42px; flex: none; border-radius: 8px; overflow: hidden; background: rgba(255,255,255,.1); display: grid; place-items: center; } .wb-th img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.wb-tx { flex: 1; min-width: 0; } .wb-tx strong, .wb-tx small { display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; } .wb-tx strong { font-size: 15px; font-weight: 600; } .wb-tx small { font-size: 13px; opacity: .65; margin-top: 2px; }
.wb-list .wb-note { padding: 10px 8px; grid-column: 1 / -1; }
.wb-media .wb-b.on { color: #fff; background: rgba(255,255,255,.2); }
.wb-body, .wb-list { scrollbar-width: thin; scrollbar-color: color-mix(in srgb, var(--ink) 30%, transparent) transparent; }
/* Mesures */
.wb-tiles { display: grid; gap: 14px; grid-template-columns: repeat(3, minmax(0, 1fr)); } .wb-tiles.two { grid-template-columns: repeat(2, minmax(0, 1fr)); } .wb-tiles.auto { grid-template-columns: repeat(auto-fill, minmax(min(100%, 230px), 1fr)); }
.wb-tile { background: var(--surface); border-radius: 18px; padding: 16px; display: grid; gap: 10px; align-content: start; min-width: 0; } .wb-tile.wide { grid-column: 1 / -1; } .wb-tile small { color: var(--muted); font-size: 13px; }
.wb-th2 { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; } .wb-th2 span { font-weight: 600; font-size: 15px; } .wb-num { font-size: 28px; font-weight: 700; } .wb-num.hot { color: var(--danger); }
.wb-plot { position: relative; height: 96px; } .wb-plot.tall { height: 150px; } .wb-chart { width: 100%; height: 100%; display: block; touch-action: pan-y; }
.wb-tip { position: absolute; top: -8px; background: var(--ink); color: var(--bg); padding: 4px 8px; border-radius: 7px; font-size: 12.5px; white-space: nowrap; pointer-events: none; }
.wb-table { display: grid; gap: 2px; } .wb-tr { display: grid; grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) 72px 58px; gap: 14px; align-items: center; padding: 6px 0; } .wb-tr span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .wb-tr em { font-style: normal; text-align: right; font-variant-numeric: tabular-nums; }
.wb-mini { display: block; height: 6px; } .wb-mini i { display: block; height: 100%; border-radius: 0 4px 4px 0; background: var(--accent); }
/* Météo */
.wb-wx { display: flex; align-items: center; gap: 18px; flex-wrap: wrap; } .wb-sky { font-size: 64px; line-height: 1; } .wb-huge { font-size: 68px; line-height: 1; font-weight: 700; } .wb-facts { margin-left: auto; display: flex; gap: 22px; flex-wrap: wrap; } .wb-facts small { display: block; color: var(--muted); font-size: 13px; }
.wb-hours { display: flex; justify-content: space-between; text-align: center; } .wb-hours small, .wb-hours em { display: block; font-size: 12.5px; color: var(--muted); font-style: normal; } .wb-hours b { font-size: 20px; }
.wb-days { background: var(--surface); border-radius: 18px; padding: 6px 16px; } .wb-day { display: grid; grid-template-columns: minmax(90px, 1.2fr) 34px 74px 38px minmax(60px, 3fr) 38px; gap: 10px; align-items: center; padding: 9px 0; } .wb-day + .wb-day { border-top: 1px solid color-mix(in srgb, var(--ink) 9%, transparent); } .wb-day b { font-size: 20px; } .wb-day em { font-style: normal; font-size: 13px; color: var(--muted); display: flex; align-items: center; gap: 2px; } .wb-day em svg { width: 16px; height: 16px; } .wb-day small { font-size: 15px; font-variant-numeric: tabular-nums; }
.wb-temp { position: relative; display: block; height: 6px; border-radius: 3px; background: color-mix(in srgb, var(--ink) 10%, transparent); } .wb-temp i { position: absolute; top: 0; bottom: 0; border-radius: 3px; background: var(--accent); min-width: 6px; }
/* Son */
.wb-mix { display: grid; grid-template-columns: minmax(90px, 190px) 46px minmax(0, 1fr) 2.4em; gap: 12px; align-items: center; background: var(--surface); border-radius: 16px; padding: 10px 16px; } .wb-mix b { text-align: right; font-variant-numeric: tabular-nums; } .wb-mix.off .sl { opacity: .4; }
.wb-mixn { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .wb-mixes { display: grid; gap: 10px; } .wb-mix.master { padding: 18px 16px; }
/* Curseur (partout) : --sl-t le bouton, --sl-h la piste, --a à --b la partie remplie. */
.sl { --sl-t: 22px; --sl-h: 8px; --sl-on: currentColor; --sl-off: color-mix(in srgb, currentColor 22%, transparent); flex: 1; min-width: 0; display: flex; align-items: center; height: 34px; cursor: pointer; touch-action: pan-y; -webkit-user-select: none; user-select: none; -webkit-touch-callout: none; -webkit-tap-highlight-color: transparent; }
.sl.sl > input.sl-r[type=range] { -webkit-appearance: none; appearance: none; pointer-events: none; flex: 1; min-width: 0; width: 100%; height: var(--sl-t); margin: 0; padding: 0; border: 0; background: transparent; box-shadow: none; outline: 0; color: inherit; }
.sl.sl > input.sl-r[type=range]::-webkit-slider-runnable-track { height: var(--sl-h); border-radius: 99px; box-shadow: none; background: linear-gradient(90deg, var(--sl-off) var(--a, 0%), var(--sl-on) var(--a, 0%) var(--b, 0%), var(--sl-off) var(--b, 0%)); }
.sl.sl > input.sl-r[type=range]::-moz-range-track { height: var(--sl-h); border-radius: 99px; background: linear-gradient(90deg, var(--sl-off) var(--a, 0%), var(--sl-on) var(--a, 0%) var(--b, 0%), var(--sl-off) var(--b, 0%)); }
.sl.sl > input.sl-r[type=range]::-webkit-slider-thumb { -webkit-appearance: none; width: var(--sl-t); height: var(--sl-t); margin-top: calc((var(--sl-h) - var(--sl-t)) / 2); border: 0; border-radius: 50%; background: var(--sl-on); box-shadow: var(--sl-glow, 0 1px 4px rgba(0,0,0,.4)); }
.sl.sl > input.sl-r[type=range]::-moz-range-thumb { width: var(--sl-t); height: var(--sl-t); border: 0; border-radius: 50%; background: var(--sl-on); }
.sl.sl > input.sl-r[type=range]:focus-visible::-webkit-slider-thumb { box-shadow: 0 0 0 4px color-mix(in srgb, var(--sl-on) 35%, transparent); }
.sl.nil { opacity: .4; cursor: default; } .sl.sl.nil > input.sl-r[type=range]::-webkit-slider-thumb { visibility: hidden; }
.wcell.lcd .sl { --sl-t: 14px; --sl-h: 4px; --sl-on: var(--lcd-ink); --sl-off: var(--lcd-deep); --sl-glow: 0 0 8px color-mix(in srgb, var(--lcd-ink) 50%, transparent); height: 30px; }
/* Mesures à régler : mêmes lignes en petit et en grand. */
.pls.pls { --pl-v: calc(var(--pl-c, 4) * 9.7px); display: grid; grid-template-columns: repeat(var(--cols, 1), minmax(0, 1fr)); gap: 2px 24px; align-content: start; } .pls[hidden] { display: none; }
.pl { display: grid; grid-template-columns: minmax(0, 30%) var(--pl-l, auto) minmax(0, 1fr) var(--pl-v); align-items: center; column-gap: 10px; min-width: 0; }
.pls.muted .pl { grid-template-columns: minmax(0, 30%) var(--pl-l, auto) minmax(0, 1fr) var(--pl-v) 32px; }
.pl-n { grid-column: 1; font: 600 12.5px/1.2 var(--font-label, var(--label)); text-transform: uppercase; letter-spacing: .04em; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.pls.nolive { --pl-l: 0px !important; } .pl-l { grid-column: 2; justify-self: start; font-size: 11px; line-height: 1; opacity: .7; white-space: nowrap; max-width: 9em; overflow: hidden; } .pls.nolive .pl-l { display: none; }
.pl > .sl, .pl-bar { grid-column: 3; } .pl-v { grid-column: 4; font: 700 15px/1.1 var(--font-lcd, var(--lcd-font)); font-variant-numeric: tabular-nums; text-align: right; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.pls .pl-v small { font: 600 .7em var(--font-label, var(--label)); margin-left: 2px; opacity: .7; }
.pl-bar { height: 4px; border-radius: 2px; overflow: hidden; background: color-mix(in srgb, currentColor 14%, transparent); margin: 13px 0; } .pl-bar.none { visibility: hidden; } .pl-bar i { display: block; height: 100%; background: currentColor; transition: width .4s; }
.pl.hot .pl-v, .pl.hot .pl-bar { color: var(--pl-hot, var(--danger)); } .wcell.lcd .pls { --pl-hot: var(--lcd-hot); }
.pl-m { grid-column: 5; width: 32px; height: 30px; padding: 0; border: 0; border-radius: 8px; background: transparent; box-shadow: none; color: inherit; display: grid; place-items: center; cursor: pointer; } .pl-m .wb-i svg { width: 19px; height: 19px; }
.pl-m.on { color: #fff; background: var(--danger); } .wcell.lcd .pl-m.on { color: var(--lcd-bg); background: var(--lcd-hot); } .pl-m:disabled { opacity: .35; cursor: default; } .pl-m.wait { opacity: .55; } .pl.cut .sl { opacity: .45; }
.pl-m:focus-visible { outline: 2px solid currentColor; outline-offset: 1px; }
/* Ligne étroite : le nom et la valeur au-dessus, le curseur dessous. */
.pls.tier .pl, .pls.tier.muted .pl { grid-template-columns: minmax(0, 1fr) auto auto; row-gap: 0; } .pls.tier.muted .pl { grid-template-columns: minmax(0, 1fr) auto auto 32px; }
.pls.tier .pl-v { grid-column: 3; } .pls.tier .pl > .sl, .pls.tier .pl-bar { grid-column: 1 / 4; grid-row: 2; } .pls.tier .pl-m { grid-column: 4; grid-row: 1 / 3; }
/* En grand : les lignes se partagent la hauteur (--h). */
.pls.pls.big { --pl-v: calc(var(--pl-c, 4) * .6 * clamp(18px, var(--h, 62px) * .24, 34px)); flex: 1 0 auto; gap: 8px 24px; grid-auto-rows: auto; align-content: stretch; color: var(--ink); }
.pls.big .pl { min-height: 62px; column-gap: 16px; padding: 4px 14px; border-radius: 16px; background: var(--surface); }
.pls.big:not(.tier) .pl { grid-template-columns: minmax(0, 24%) var(--pl-l, auto) minmax(0, 1fr) var(--pl-v); } .pls.big.muted:not(.tier) .pl { grid-template-columns: minmax(0, 24%) var(--pl-l, auto) minmax(0, 1fr) var(--pl-v) clamp(46px, var(--h, 62px) * .5, 72px); } .pls.big:not(.tier):not(.muted) .pl { grid-template-columns: minmax(0, 24%) var(--pl-l, auto) minmax(0, 1fr) var(--pl-v); }
.pls.big .pl-n { font: inherit; font-weight: 650; font-size: clamp(15px, var(--h, 62px) * .17, 24px); line-height: 1.2; text-transform: none; letter-spacing: 0; white-space: normal; overflow: visible; overflow-wrap: anywhere; }
.pls.big .pl-l { font-size: clamp(13px, var(--h, 62px) * .16, 22px); } .pls.big .pl-v { font: inherit; font-weight: 700; font-size: clamp(18px, var(--h, 62px) * .24, 34px); line-height: 1.1; font-variant-numeric: tabular-nums; } .pls.slim .pl.long .pl-l { display: none; }
.pls.big .sl { --sl-t: clamp(28px, var(--h, 62px) * .32, 48px); --sl-h: clamp(10px, var(--h, 62px) * .13, 20px); --sl-on: var(--accent); --sl-off: color-mix(in srgb, var(--ink) 16%, transparent); height: 100%; min-height: 44px; } .pls.big .pl-bar { height: clamp(8px, var(--h, 62px) * .1, 14px); border-radius: 99px; color: var(--accent); }
.pls.big .pl-m { width: 100%; height: clamp(46px, var(--h, 62px) * .5, 72px); border-radius: 14px; background: color-mix(in srgb, var(--ink) 9%, transparent); } .pls.big .pl-m.on { background: var(--danger); } .pls.big .pl-m .wb-i svg { width: 26px; height: 26px; }
.pls.big.tier .pl { align-content: center; padding: 8px 12px; } .pls.big.tier.muted .pl { grid-template-columns: minmax(0, 1fr) auto auto 48px; } .pls.big.tier .sl { height: auto; }
.wb-plug { flex: 1 0 auto; display: flex; flex-direction: column; gap: 14px; min-width: 0; } .wb-plug.mid { align-items: center; justify-content: center; } .wb-plug.k-stats { min-height: min(100%, 100px); }
.wb-pname:empty { display: none; } .wb-page .wb-pname { min-height: 22px; padding-right: 50px; } .wb-veil .wb-pname { display: none; } .wb-pnote { padding: 10px 14px; border-radius: 12px; background: color-mix(in srgb, var(--ink) 8%, transparent); color: var(--ink); }
.wb-pout { justify-content: center; align-items: center; text-align: center; } .wb-pout .wb-pnote { max-width: 520px; font-size: 17px; line-height: 1.45; background: none; }
.wb-pstats { flex: 1; display: grid; gap: 14px; grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), 1fr)); } .wb-pstats .wb-tile { align-content: center; } .wb-pstats .wb-num { font-size: clamp(26px, 4vw, 44px); overflow-wrap: anywhere; } .wb-plug .wb-mini { border-radius: 4px; overflow: hidden; background: color-mix(in srgb, var(--ink) 12%, transparent); height: 8px; }
.wb-pval { max-width: 100%; overflow-wrap: anywhere; text-align: center; } .wb-pval.long { font-size: clamp(34px, 7vw, 90px); } .wb-pval.hot { color: var(--danger); } .wb-plug .wb-pgauge { width: min(100%, 620px); height: 14px; }
.wb-ptoggle { width: min(70vw, 42vh, 300px); min-width: 150px; aspect-ratio: 1; border: 0; border-radius: 50%; background: var(--surface); color: var(--ink); font: inherit; font-weight: 700; font-size: 26px; line-height: 1.2; cursor: pointer; box-shadow: inset 0 0 0 6px color-mix(in srgb, var(--ink) 14%, transparent); } .wb-ptoggle.on { background: var(--accent); color: var(--accent-ink, #fff); box-shadow: none; }
.wb-pgrid.wb-pgrid { flex: 1; grid-template-columns: repeat(auto-fit, minmax(min(100%, 150px), 1fr)); grid-auto-rows: minmax(72px, 1fr); } .wb-pgrid .wb-scene { font-size: clamp(16px, 2.2vw, 24px); font-weight: 650; } .wb-pgrid .wb-scene, .wb-ppins .wb-scene { min-height: 72px; } .wb-plug .wb-scene.alert { background: var(--danger); color: #fff; } .wb-ppins { position: sticky; bottom: 0; }
/* Batteries */
.wb-cell { position: relative; height: 40px; border-radius: 10px; background: color-mix(in srgb, var(--ink) 10%, transparent); overflow: hidden; display: grid; place-items: center; } .wb-cell > i { position: absolute; left: 0; top: 0; bottom: 0; background: var(--ok); border-radius: 0 4px 4px 0; } .wb-cell .wb-i { position: relative; } .wb-bat.low .wb-cell > i { background: var(--danger); } .wb-bat.off { opacity: .55; }
/* OBS, presse-papier */
.wb-acts { display: flex; flex-wrap: wrap; gap: 10px; } .wb-live { display: flex; gap: 8px; } .wb-live:empty { display: none; } .wb-pill { padding: 6px 12px; border-radius: 14px; font-weight: 650; font-size: 14px; background: var(--danger); color: #fff; } .wb-pill::before { content: "● "; }
.wb-scenes { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 190px), 1fr)); gap: 12px; } .wb-scene { min-height: 92px; border: 0; border-radius: 16px; background: var(--surface); color: inherit; font: 650 17px/1.2 inherit; font-family: inherit; cursor: pointer; padding: 12px; overflow-wrap: anywhere; } .wb-scene.on { background: var(--accent); color: var(--accent-ink, #fff); }
.wb-search { font: inherit; font-size: 17px; padding: 12px 16px; border-radius: 14px; border: 1px solid var(--line); background: var(--surface); color: inherit; } .wb-clips { display: grid; gap: 10px; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); }
.wb-clip { position: relative; text-align: left; border: 0; border-radius: 14px; background: var(--surface); color: inherit; padding: 14px 42px 14px 16px; font: inherit; cursor: pointer; display: grid; gap: 8px; align-content: space-between; } .wb-clip > span:first-child { white-space: pre-wrap; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 6; -webkit-box-orient: vertical; overflow: hidden; } .wb-clip .wb-i { position: absolute; right: 12px; top: 12px; opacity: .5; } .wb-clip .wb-i svg { width: 19px; height: 19px; } .wb-clip small { color: var(--muted); }
/* Minuteur, horloge */
.wb-center { align-items: center; justify-content: safe center; text-align: center; } .wb-center .wb-acts { justify-content: center; }
.wb-ring { --p: 100%; width: min(46vh, 74vw, 380px); aspect-ratio: 1; border-radius: 50%; display: grid; place-items: center; background: radial-gradient(closest-side, var(--bg) 91%, transparent 92%), conic-gradient(var(--accent) var(--p), color-mix(in srgb, var(--ink) 11%, transparent) 0); } .wb-ring.over { animation: wb-over 1s ease-in-out infinite alternate; } @keyframes wb-over { to { opacity: .45; } }
.wb-time { font-size: clamp(48px, 10vh, 92px); font-weight: 700; font-variant-numeric: tabular-nums; line-height: 1; } .wb-time.xl { font-size: clamp(56px, 15vw, 190px); }
.wb-cal { display: grid; grid-template-columns: repeat(7, minmax(36px, 52px)); gap: 4px; margin-top: 12px; } .wb-cal > * { height: 38px; display: grid; place-items: center; border-radius: 19px; } .wb-cal small, .wb-cal .we { color: var(--muted); } .wb-cal .on { background: var(--accent); color: var(--accent-ink, #fff); font-weight: 700; }
/* Une page entière pour un seul widget. */
.wb-slot { grid-column: 1 / -1; min-width: 0; }
@container wbpage (max-height: 340px) { .wb-page .wb-pname { display: none; } .wb-page[data-kind="plugin"] .wb-body { padding: 10px 54px 10px 12px; } }
.wb-box.wb-page { --wb-mark: var(--accent); --wb-line: var(--line); width: 100%; height: 100%; min-height: 0; max-height: none; border-radius: 20px; box-shadow: 0 0 0 1px color-mix(in srgb, var(--ink) 10%, transparent); container: wbpage / size; }
.wb-page .wb-body { padding-top: 20px; }
.wb-more { position: absolute; right: 10px; top: 10px; z-index: 3; font-size: 20px; font-weight: 700; line-height: 1; }
.wb-page .wb-art { margin-top: 44px; }
/* Petite place : pochette en haut, et la liste se fait défiler avec le reste. */
@container wbpage (min-width: 600px) and (max-height: 600px) {
  .wb-media { overflow: auto; grid-template-rows: auto minmax(200px, 1fr); } .wb-media .wb-art { align-self: start; } .wb-media .wb-list { overflow: visible; }
}
/* Téléphone couché : tout le lecteur tient sans défiler. */
@container wbpage (min-width: 480px) and (max-height: 340px) {
  .wb-page .wb-media { padding: 10px 16px 12px; gap: 10px 22px; grid-template-columns: minmax(0, 32%) minmax(0, 1fr); grid-template-rows: calc(100cqh - 22px) minmax(180px, auto); }
  .wb-page .wb-media .wb-art { align-self: center; margin-top: 26px; width: min(100%, 100cqh - 60px); } .wb-page .wb-media .wb-art.wide { width: 100%; }
  .wb-media .wb-info { align-self: center; } .wb-media .wb-title { font-size: 20px; padding-right: 50px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; } .wb-media .wb-artist { font-size: 14px; margin-top: 1px; padding-right: 50px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .wb-media .wb-album, .wb-media .wb-vsrc { display: none; } .wb-media .wb-wave { height: 28px; margin-top: 6px; } .wb-media .wb-times { margin-top: 0; font-size: 12px; }
  .wb-media .wb-ctl { margin-top: 0; } .wb-media .wb-ctl .wb-b { height: 40px; } .wb-media .wb-b.wb-main { width: 46px; height: 46px; } .wb-media .wb-b.wb-main .wb-i svg { width: 24px; height: 24px; }
  .wb-media .wb-vol { margin-top: 0; } .wb-media .wb-vol .wb-b { height: 34px; }
}
/* Performances et réseau : les courbes prennent la hauteur libre. */
@container wbpage (min-width: 761px) and (min-height: 520px) {
  .wb-page[data-kind="perf"] .wb-body, .wb-page[data-kind="net"] .wb-body { display: flex; }
  [data-kind="perf"] .wb-body > .wb-tiles, [data-kind="net"] .wb-body > .wb-tiles { flex: 1 0 auto; grid-template-rows: minmax(200px, 1fr) auto; }
  [data-kind="net"] .wb-body > .wb-tiles { grid-template-rows: minmax(200px, 1fr); }
  .wb-tiles > .wb-tile:not(.wide) { grid-template-rows: auto minmax(96px, 1fr) auto; align-content: stretch; }
  .wb-tiles > .wb-tile:not(.wide) .wb-plot { height: auto; } .wb-tiles > .wb-tile:not(.wide) .wb-chart { position: absolute; inset: 0; }
}
.wb-rest { position: absolute; inset: 0; z-index: 5; width: 100%; padding: 0; border: 0; border-radius: inherit; background: #050505; color: #d8d8d8; font: inherit; font-family: inherit; display: grid; place-items: center; text-align: center; cursor: pointer; box-shadow: none; animation: wb-in 1.2s ease-out; }
.wb-restin { display: grid; gap: 10px; justify-items: center; max-width: 88%; transition: transform 2s; } .wb-rest .wb-artist::first-letter { text-transform: uppercase; } .wb-rest .wb-time.xl { font-size: min(30cqw, 46cqh, 260px); } .wb-rest .wb-artist { font-size: clamp(16px, 3cqw, 28px); } .wb-page.resting .wb-err { display: none; }
@container wbpage (min-width: 1000px) and (min-height: 470px) {
  .wb-media { grid-template: "art side" minmax(0, 1fr) "info side" auto / minmax(0, 1.15fr) minmax(330px, 1fr); gap: 22px 40px; }
  .wb-media .wb-art { width: min(100%, var(--free), 560px); min-width: 0; --free: max(90px, 100cqh - var(--ih, 310px) - 112px); } .wb-media .wb-art.wide { width: min(100%, var(--free) * 1.777, 760px, var(--w, 420px) * 1.5); }
  .wb-page .wb-media .wb-title { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; font-size: clamp(22px, min(3.4cqw, 4.6cqh), 34px); }
  .wb-media .wb-info { width: 100%; max-width: 760px; justify-self: center; text-align: center; } .wb-media .wb-list { grid-template-columns: minmax(0, 1fr); overflow: auto; } .wb-media { overflow: hidden; } .wb-media .wb-art { align-self: end; }
}
@media (max-width: 760px) {
  .wb-veil .wb-box { height: 100%; }
  .wb-veil { padding: max(14px, env(safe-area-inset-top)) 12px max(14px, env(safe-area-inset-bottom)); }
  .wb-body { padding: 6px 16px 18px; } .wb-top { padding: 10px 10px 4px 18px; }
  .wb-media { display: flex; overflow: auto; gap: 14px; } .wb-media > * { flex: none; } .wb-art { align-self: center; width: min(62vw, 34vh); margin-top: 84px; } .wb-art.wide { width: min(74vw, 420px, var(--w, 420px)); } .wb-info { width: 100%; align-self: auto; }
  .wb-side { width: 100%; } .wb-list { overflow: visible; }
  .wb-tiles, .wb-tiles.two { grid-template-columns: 1fr; } .wb-plot.tall { height: 120px; } .wb-facts { margin-left: 0; width: 100%; justify-content: space-between; gap: 10px; }
  .wb-tr { grid-template-columns: minmax(0, 1fr) 66px 54px; } .wb-tr .wb-mini { display: none; }
  .wb-mix { grid-template-columns: 46px minmax(0, 1fr) 2.4em; } .wb-mix .wb-mixn { grid-column: 1 / -1; }
  .wb-day { grid-template-columns: minmax(80px, 1.4fr) 28px 62px 30px minmax(30px, 1.4fr) 30px; gap: 6px; }
}
@media (max-height: 560px) and (min-width: 761px) { .wb-veil { padding: 12px 20px; } .wb-media { overflow: auto; grid-template-rows: auto auto; } .wb-list { overflow: visible; } }
@media (prefers-reduced-motion: reduce) { .wb-veil, .wb-ring { animation: none !important; } }`;
  function style() { if (document.getElementById("wb-css")) return; const s = el("style"); s.id = "wb-css"; s.textContent = CSS; document.head.append(s); }
  style();
  window.WidgetBig = { open, close, attach, mount, unmount, has: (k) => !!viewOf(k), slider, lines, isLines, plainStats, get on() { return !!cur; } };
})();
