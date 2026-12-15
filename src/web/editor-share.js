"use strict";
// ------------------------------------------------------------ page Partage
// Façon AirDrop : les appareils du réseau en tuiles. Glisser des fichiers sur
// une tuile (ou cliquer dessus pour les choisir) les envoie ; l'appareil qui
// reçoit accepte après comparaison d'un code.

S.share = S.share || { info: null, tiles: {}, timer: 0, held: [] };

const SHARE_ICONS = { pc: "", laptop: "", phone: "", tablet: "", other: "" };

function shareSize(n) { const u = ["octets", "Ko", "Mo", "Go"]; let i = 0; while (n >= 1024 && i < 3) { n /= 1024; i++; } return (i ? n.toFixed(n < 10 ? 1 : 0) : n) + " " + t(u[i]); }

async function stageFiles(files) {
  const fd = new FormData();
  for (const f of files) fd.append("file", f, f.name);
  const res = await fetch("/api/share/stage", { method: "POST", headers: { "X-Declic-Secret": SECRET }, body: fd });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || t("Fichiers illisibles"));
  return data.id;
}

// Envoi vers un PC Declic, suivi sur la tuile.
async function shareToPeer(p, files) {
  const tile = (S.share.tiles[p.pcId] = { state: "offering", msg: t("Préparation…") });
  renderShareTiles();
  try {
    const id = await stageFiles(files);
    await api("POST", "/api/share/" + id + "/send", { pcId: p.pcId });
    for (;;) {
      await new Promise((r) => setTimeout(r, 500));
      const s = await api("GET", "/api/share/" + id);
      Object.assign(tile, { state: s.state, code: s.code, sent: s.sent, total: s.total, msg: s.msg });
      renderShareTiles();
      if (!["offering", "waiting", "sending"].includes(s.state)) break;
    }
  } catch (e) { Object.assign(tile, { state: "failed", msg: e.message }); }
  renderShareTiles();
  if (tile.state === "done") setTimeout(() => { if (S.share.tiles[p.pcId] === tile) { delete S.share.tiles[p.pcId]; renderShareTiles(); } }, 6000);
}

async function shareToQR(files) {
  try { const id = await stageFiles(files); await api("POST", "/api/share/" + id + "/qr"); }
  catch (e) { toast(e.message, true); }
}

function shareTargets() {
  const info = S.share.info || { peers: [] };
  const out = info.peers.map((p) => ({ key: p.pcId, icon: SHARE_ICONS.pc, name: p.name, sub: p.local || p.ip, send: (f) => shareToPeer(p, f) }));
  const devs = (S.data.config.devices || []);
  if (moduleOn("phone") && devs.length && S.data.bridge && S.data.bridge.running) {
    out.push({ key: "phone", icon: SHARE_ICONS[devs.length === 1 ? devs[0].kind : "phone"] || SHARE_ICONS.phone,
      name: devs.length === 1 ? devs[0].name : t("Téléphones reliés"), sub: t("Dans la télécommande"), send: (f) => uploadToPhone(f) });
  }
  out.push({ key: "qr", icon: SHARE_ICONS.other, name: t("Autre appareil"), sub: t("QR code à scanner"), send: (f) => shareToQR(f) });
  return out;
}

function pickFiles(cb) {
  const inp = h("input", { type: "file", multiple: true, hidden: true });
  inp.addEventListener("change", () => { const f = [...inp.files]; inp.remove(); if (f.length) cb(f); });
  document.body.append(inp);
  inp.click();
}

function shareTile(tg) {
  const st = S.share.tiles[tg.key];
  const busy = st && ["offering", "waiting", "sending"].includes(st.state);
  let status = tg.sub;
  if (st) {
    if (st.state === "waiting") status = t("Accepter sur l'autre PC si ce code s'y affiche :");
    else if (st.state === "sending") status = shareSize(st.sent || 0) + " / " + shareSize(st.total || 0);
    else if (st.state === "done") status = t("Envoyé ✓");
    else if (st.state === "refused") status = t("Refusé");
    else if (st.state === "failed") status = st.msg || t("Envoi impossible");
    else status = st.msg || t("Connexion…");
  }
  const pct = st && st.state === "sending" && st.total ? Math.round((st.sent / st.total) * 100) : st && st.state === "done" ? 100 : 0;
  const send = (files) => {
    if (busy || !files.length) return;
    S.share.held = [];
    renderShareHeld();
    tg.send(files);
  };
  const el = h("button", { class: "share-tile" + (st ? " is-" + st.state : ""), disabled: busy, title: tg.name,
    style: { "--pct": pct + "%" },
    onclick: () => (S.share.held.length ? send(S.share.held) : pickFiles(send)) },
    h("span", { class: "share-av" }, h("span", { class: "ico", "aria-hidden": "true" }, tg.icon)),
    h("strong", { translate: "no" }, tg.name),
    h("small", { class: st && (st.state === "failed" || st.state === "refused") ? "warn" : "" }, status),
    st && st.state === "waiting" ? h("b", { class: "share-code", translate: "no" }, st.code) : null);
  el.addEventListener("dragenter", (e) => { e.preventDefault(); el.classList.add("over"); });
  el.addEventListener("dragover", (e) => { e.preventDefault(); e.stopPropagation(); });
  el.addEventListener("dragleave", () => el.classList.remove("over"));
  el.addEventListener("drop", (e) => { e.preventDefault(); e.stopPropagation(); el.classList.remove("over"); send([...e.dataTransfer.files]); });
  return el;
}

function renderShareTiles() {
  const box = $("#shareTiles");
  if (box) box.replaceChildren(...shareTargets().map(shareTile));
}

function renderShareHeld() {
  const el = $("#shareHeld");
  if (!el) return;
  const n = S.share.held.length;
  el.hidden = !n;
  el.replaceChildren(
    h("span", {}, n === 1 ? t("« {} » prêt : choisir l'appareil.").replace("{}", S.share.held[0].name) : t("{} fichiers prêts : choisir l'appareil.").replace("{}", n)),
    h("button", { class: "btn small ghost", onclick: () => { S.share.held = []; renderShareHeld(); } }, "Annuler"));
}

async function refreshShare(probe) {
  try { S.share.info = await api("GET", "/api/share-info" + (probe ? "?probe=1" : "")); } catch (_) { return; }
  if (S.tab === "share") { renderShareTiles(); renderShareSide(); }
}

function renderShareSide() {
  const side = $("#shareSide");
  const info = S.share.info;
  if (!side || !info) return;
  side.replaceChildren(...[
    h("h2", {}, "Recevoir"),
    info.receive ? h("div", { class: "share-qr" }, qrImg(info.receive)) : null,
    info.receive ? h("p", { class: "help" }, "Depuis un téléphone ou un PC sans Declic (même réseau) : scanner ce QR code, ou ouvrir cette adresse dans le navigateur, puis choisir les fichiers.") : null,
    info.receive ? h("p", { class: "copyline" }, h("code", {}, info.receive), copyBtn(info.receive)) : null,
    h("p", { class: "help" }, "Les autres PC Declic voient ce PC tout seuls. Rien n'arrive sans « Accepter » ici, après comparaison d'un code."),
    h("p", { class: "help" }, t("Fichiers reçus dans :") + " ", h("code", { translate: "no" }, S.data.config.receiveDir || "")),
  ].filter(Boolean));
}

function renderShare() {
  const view = $("#view-share");
  const info = S.share.info;
  const visible = !info || info.visible;
  // Même enveloppe que les autres pages (titre, explication repliable).
  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" },
    h("div", {},
      h("h1", {}, "Partage"),
      h("p", { class: "lead hideable" }, "Envoyer des fichiers aux appareils du réseau local, sans câble ni compte : glisser les fichiers sur un appareil, ou cliquer dessus pour les choisir.")),
    visible ? null : h("div", { class: "card panel" },
      h("p", { class: "warn" }, "Ce PC est invisible : le partage passe par le pont, coupé pour l'instant."),
      h("div", { class: "toolbar" }, h("button", { class: "btn primary", onclick: async () => { await saveConfig({ bridgeEnabled: true }); S.data = await api("GET", "/api/state"); renderNavStatus(); await refreshShare(true); renderShare(); } }, "Rendre visible"))),
    h("div", { class: "share-layout" },
      h("div", { class: "card panel share-main" },
        h("div", { class: "panel-row", style: { justifyContent: "space-between", alignItems: "center" } },
          h("h2", {}, "À proximité"),
          h("span", { class: "help", translate: "no" }, info ? t("Ce PC :") + " " + info.pc : "")),
        h("div", { class: "share-held", id: "shareHeld", hidden: true }),
        h("div", { class: "share-tiles", id: "shareTiles" }),
        h("p", { class: "help" }, "Un PC manque ? Il doit avoir Declic ouvert, le pont activé, et être sur le même réseau (pare-feu : réseau privé).")),
      h("div", { class: "card panel share-side", id: "shareSide" })))));
  renderShareHeld();
  renderShareTiles();
  renderShareSide();
}

function showShareTab() {
  renderShare();
  clearTimeout(S.share.timer);
  let n = 0;
  const loop = async () => {
    if (S.tab !== "share") return;
    await refreshShare(n++ % 3 === 0); // une recherche active de temps en temps
    if (n === 1) renderShare();
    S.share.timer = setTimeout(loop, 3000);
  };
  loop();
}

// Fichiers lâchés ailleurs que sur une tuile : gardés, puis un clic sur l'appareil.
function holdShareFiles(files) {
  S.share.held = files;
  renderShareHeld();
}
