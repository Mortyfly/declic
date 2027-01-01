"use strict";
/* Declic 0.3 — page iPhone, galerie, assistant de démarrage, navigation. */

const NTFY_APP = "https://apps.apple.com/app/ntfy/id1625396347";

function fmtSize(n) {
  if (n < 1024) return n + " o";
  if (n < 1024 * 1024) return (n / 1024).toFixed(0) + " Ko";
  if (n < 1024 * 1024 * 1024) return (n / 1024 / 1024).toFixed(1).replace(".", ",") + " Mo";
  return (n / 1024 / 1024 / 1024).toFixed(2).replace(".", ",") + " Go";
}

function bridgeBase() {
  const ip = S.data.lan[0];
  return ip ? `http://${ip}:${S.data.config.bridgePort}` : null;
}

// Lien discret vers la page de don (vide à la compilation ou édition Store :
// rien n'est affiché). Pas de rappel, pas de fenêtre : une ligne en bas.
function renderNavCoffee() {
  const el = $("#navCoffee");
  if (!el || !S.data) return;
  const url = S.data.supportUrl;
  el.hidden = !url;
  el.onclick = url ? () => api("POST", "/api/open-url", { url }).catch((err) => toast(err.message, true)) : null;
}

function renderNavStatus() {
  renderNavCoffee();
  const el = $("#navStatus");
  if (!el || !S.data) return;
  const on = !!(S.data.bridge && S.data.bridge.running);
  el.replaceChildren(h("span", { class: "status-dot" + (on ? " on" : "") }), h("span", {}, on ? "Téléphone : pont actif" : "Téléphone : pont coupé"));
}

// ------------------------------------------------------------ envoi vers l'iPhone

async function uploadToPhone(files) {
  files = [...files].filter((f) => f.size > 0 || f.type);
  if (!files.length) return;
  const fd = new FormData();
  for (const f of files) fd.append("file", f, f.name);
  toast(files.length > 1 ? `Envoi de ${files.length} fichiers…` : `Envoi de ${files[0].name}…`);
  try {
    const res = await fetch("/api/outbox", { method: "POST", headers: { "X-Declic-Secret": SECRET }, body: fd });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || "Envoi impossible");
    toast("Envoyé : disponible dans la télécommande du téléphone.");
    if (window.MascotRoam) MascotRoam.event("send");
    if (S.tab === "bridge") loadOutbox();
  } catch (e) { toast(e.message, true); }
}

async function sendClipboardToPhone() {
  try {
    const r = await api("POST", "/api/outbox", { what: "clipboard" });
    if (window.MascotRoam) MascotRoam.event("clip");
    toast(`Envoyé : ${r.result.split("\n")[0]}`);
    if (S.tab === "bridge") loadOutbox();
  } catch (e) { toast(e.message, true); }
}

async function loadOutbox() {
  const ul = $("#outbox");
  if (!ul) return;
  let items = [];
  try { items = await api("GET", "/api/outbox"); } catch (_) { return; }
  const clr = $("#outboxClear"); if (clr) clr.hidden = !items.length;
  ul.replaceChildren(...(items.length ? items.slice(0, 20).map((it) => {
    const isImg = it.kind === "file" && /^image\/(png|jpeg|gif|webp)/.test(it.mime);
    const thumb = isImg
      ? h("img", { class: "thumb", src: `/api/outbox/${it.id}?s=${encodeURIComponent(SECRET)}`, alt: "" })
      : h("span", { class: "thumb", "aria-hidden": "true" }, it.kind === "text" ? "" : "");
    return h("li", {}, thumb,
      h("div", { class: "meta" }, h("strong", { translate: "no" }, it.kind === "text" ? `« ${it.name} »` : it.name), h("span", {}, `${ago(it.at)}${it.kind === "file" ? " — " + fmtSize(it.size) : ""}`)),
      h("button", { class: "icon-btn danger", title: "Retirer", "aria-label": "Retirer de la télécommande", onclick: async () => { await api("DELETE", "/api/outbox/" + it.id); loadOutbox(); } }, ""));
  }) : [h("li", { class: "help", style: { background: "none" } }, "Rien pour l'instant. Les envois restent disponibles une semaine.")]));
}

// Zone d'échange PC ↔ téléphone, mise en avant sur le Lanceur et l'onglet iPhone.
function transferCard(compact) {
  const picker = h("input", { type: "file", multiple: true, hidden: true, onchange: (e) => { uploadToPhone(e.target.files); e.target.value = ""; } });
  const drop = h("div", { class: "dropzone" + (compact ? " compact" : ""), tabindex: "0", role: "button", "aria-label": "Envoyer des fichiers au téléphone",
    onclick: () => picker.click(),
    onkeydown: (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); picker.click(); } },
    ondragenter: (e) => { if (hasFiles(e)) drop.classList.add("over"); },
    ondragleave: () => drop.classList.remove("over"),
    ondrop: () => drop.classList.remove("over") },
    h("span", { class: "ico", "aria-hidden": "true" }, "\uE8EA"),
    h("span", { class: "dz-text" },
      h("strong", {}, "Glisser des photos ou des fichiers ici pour les envoyer au téléphone"),
      h("span", {}, compact || S.data.store ? "ou clic pour les choisir. Ça marche aussi n'importe où dans la fenêtre." : "ou clic pour les choisir. Ils peuvent aussi être glissés n'importe où dans Declic, ou envoyés par clic droit › Envoyer vers › Téléphone (Declic) dans l'Explorateur.")));
  const fromPhone = h("div", { class: "transfer-side" },
    h("button", { class: "btn", onclick: sendClipboardToPhone, title: "Texte, image ou fichiers copiés" }, h("span", { class: "ico" }, "\uE77F"), "Envoyer le presse-papier"),
    h("button", { class: "btn ghost", onclick: () => api("POST", "/api/open-folder", { which: "receive" }), title: S.data.config.receiveDir || "" }, h("span", { class: "ico" }, "\uE8B7"), "Reçus du téléphone"));
  return h("div", { class: "transfer" + (compact ? " compact" : "") }, drop, picker, fromPhone);
}

// Commandes du téléphone dans la barre de l'Accueil : envoyer des fichiers
// (ou les glisser n'importe où dans la fenêtre), le presse-papier, ouvrir les reçus.
function phoneTools() {
  const picker = h("input", { type: "file", multiple: true, hidden: true, onchange: (e) => { uploadToPhone(e.target.files); e.target.value = ""; } });
  return h("div", { class: "phone-tools", role: "group", "aria-label": "Téléphone" }, picker,
    h("button", { class: "btn", title: "Envoyer des fichiers au téléphone. Ils peuvent aussi être glissés n'importe où dans la fenêtre.", onclick: () => picker.click() },
      h("span", { class: "ico", "aria-hidden": "true" }, "\uE898"), "Vers le téléphone"),
    h("button", { class: "icon-btn", title: "Envoyer le presse-papier au téléphone", "aria-label": "Envoyer le presse-papier au téléphone", onclick: sendClipboardToPhone }, "\uE77F"),
    h("button", { class: "icon-btn", title: "Fichiers reçus du téléphone", "aria-label": "Fichiers reçus du téléphone", onclick: () => api("POST", "/api/open-folder", { which: "receive" }) }, "\uE8B7"));
}

// Dossier où arrivent les fichiers envoyés par le téléphone.
function receiveDirField(cfg) {
  const input = h("input", { type: "text", value: cfg.receiveDir || "", spellcheck: "false", "aria-label": "Dossier des fichiers reçus", translate: "no" });
  const save = async (v) => {
    v = (v || "").trim();
    if (v === (S.data.config.receiveDir || "")) return;
    if (await saveConfig({ receiveDir: v })) { input.value = S.data.config.receiveDir; toast("Les fichiers du téléphone arriveront dans « " + S.data.config.receiveDir + " »."); }
    else input.value = S.data.config.receiveDir || "";
  };
  input.addEventListener("change", () => save(input.value));
  input.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); input.blur(); } });
  return h("label", { class: "field" }, h("span", {}, "Dossier des fichiers reçus du téléphone"),
    h("div", { class: "pick-wrap" }, input,
      h("button", { type: "button", class: "btn small pick-btn", onclick: (e) => { e.preventDefault(); openPicker("folder", (v) => { input.value = v; save(v); }); } },
        h("span", { class: "ico", "aria-hidden": "true" }, "\uE8B7"), "Choisir…"),
      window.declicPickPath ? h("button", { type: "button", class: "btn small pick-btn", onclick: async (e) => { e.preventDefault(); let v = ""; try { v = await window.declicPickPath("folder"); } catch (_) {} if (v) { input.value = v; save(v); } } }, "Parcourir…") : null,
      h("button", { type: "button", class: "btn small ghost", title: "Revenir à Téléchargements › Depuis le téléphone", onclick: (e) => { e.preventDefault(); input.value = ""; save(""); } }, "Par défaut")),
    h("p", { class: "help" }, "Chemin complet, par exemple D:\\Photos\\Téléphone. Le dossier est créé s'il n'existe pas."));
}

// ------------------------------------------------------------ page iPhone

function renderBridge() {
  const view = $("#view-bridge");
  const cfg = S.data.config;
  const br = S.data.bridge || {};
  const running = !!br.running;
  const base = bridgeBase();
  const remoteURL = S.data.remoteURL;
  const inner = h("div", { class: "page-inner" });

  inner.append(h("div", {},
    h("h1", {}, "Téléphone"),
    h("p", { class: "lead" }, "L'iPhone ou le téléphone Android et le PC se parlent sur le Wi-Fi de la maison : télécommande, presse-papier partagé, photos et fichiers dans les deux sens. Rien ne passe par un serveur, sauf les notifications ntfy si elles sont activées.")));

  // Connexion
  const conn = h("div", { class: "card panel" });
  if (!cfg.bridgeEnabled || !running || !remoteURL) {
    conn.append(...[
      h("div", { class: "panel-row", style: { justifyContent: "space-between", alignItems: "center" } },
        h("h2", {}, "Connexion"),
        toggle("Pont activé", cfg.bridgeEnabled, async (v) => { await saveConfig({ bridgeEnabled: v }); S.data = await api("GET", "/api/state"); renderBridge(); renderNavStatus(); })),
      br.error ? h("p", { class: "warn" }, br.error) : null,
      !S.data.lan.length ? h("p", { class: "warn" }, "Aucun réseau détecté : connecter le PC au Wi-Fi ou au câble.") : null,
      !cfg.bridgeEnabled ? h("p", { class: "help" }, "Le pont est coupé : le téléphone ne peut pas joindre ce PC.") : null,
    ].filter(Boolean)); // append() natif écrirait « null » en toutes lettres
  } else {
    conn.append(h("div", { class: "hero-phone" },
      h("div", { class: "qr" }, qrImg(remoteURL)),
      h("div", { style: { display: "grid", gap: "14px" } },
        h("div", { class: "panel-row", style: { justifyContent: "space-between", alignItems: "center" } },
          h("h2", {}, "Ajouter la télécommande au téléphone"),
          toggle("Pont activé", true, async (v) => { await saveConfig({ bridgeEnabled: v }); S.data = await api("GET", "/api/state"); renderBridge(); renderNavStatus(); })),
        h("ol", { class: "steps-list" },
          h("li", {}, h("span", {}, "Scanner ce code avec l'appareil photo du téléphone (même Wi-Fi que le PC).")),
          h("li", {}, h("span", {}, "iPhone : dans Safari, Partager puis « Sur l'écran d'accueil ». Android : dans Chrome, ⋮ puis « Ajouter à l'écran d'accueil ».")),
          h("li", {}, h("span", {}, "Le téléphone demande l'accès au réseau local : accepter. Sur le PC, autoriser Declic dans le pare-feu pour les réseaux privés."))),
        h("p", { class: "help" }, "Si Safari affiche une erreur de connexion sécurisée, l'adresse doit commencer par http:// (sans s)."),
        h("p", { class: "help" }, "En partage de connexion (le PC sur le téléphone), le pont marche aussi : dans Windows, passer ce réseau en « privé » pour que le pare-feu laisse passer le téléphone."),
        h("p", { class: "help" }, "Un VPN actif sur le PC peut bloquer le téléphone : activer son option « réseau local » (LAN, partage local). Declic ne passe pas par le VPN et ne le ralentit pas."),
        pcIdentity(cfg),
        h("details", {}, h("summary", { class: "help", style: { cursor: "pointer" } }, "Adresse et jeton (pour l'appli Raccourcis)"),
          h("dl", { class: "kv", style: { marginTop: "10px" } },
            h("dt", {}, "Adresse"), h("dd", { class: "copyline" }, h("code", {}, base), copyBtn(base)),
            h("dt", {}, "Jeton"), h("dd", { class: "copyline" }, h("code", {}, cfg.token), copyBtn(cfg.token),
              h("button", { class: "btn small", onclick: async () => {
                if (!confirm("Générer un nouveau jeton ? Il faudra le remplacer dans les raccourcis de l'iPhone et rescanner le code.")) return;
                const r = await api("POST", "/api/token"); S.data.config.token = r.token; S.data = await api("GET", "/api/state"); renderBridge(); toast("Nouveau jeton généré.");
              } }, "Changer")))))));
  }
  inner.append(h("div", { class: "card panel" },
    h("h2", {}, "Échanger avec le téléphone"),
    transferCard(false),
    h("p", { class: "help" }, "Sur le téléphone, les envois apparaissent dans la télécommande, rubrique « Reçu du PC » (et en notification si les notifications sont activées plus bas). Dans l'autre sens, le gros bouton « Envoyer au PC » de la télécommande dépose les fichiers dans « Reçus du téléphone »."),
    receiveDirField(cfg),
    S.data.store ? null : toggle("Ajouter « Téléphone (Declic) » au menu Envoyer vers de l'Explorateur (clic droit sur un fichier)", cfg.sendTo, async (v) => {
      if (!(await saveConfig({ sendTo: v }))) return;
      await new Promise((r) => setTimeout(r, 1500)); // le temps de créer le raccourci
      S.data = await api("GET", "/api/state");
      if (v && !S.data.sendToOK) toast("L'entrée « Envoyer vers » n'a pas pu être créée : « Réparer » ci-dessous.", true);
      else toast(v ? "Ajouté au menu Envoyer vers." : "Retiré du menu Envoyer vers.");
      renderBridge();
    }),
    !S.data.store && cfg.sendTo && S.data.sendToOK === false ? h("div", { class: "toolbar" },
      h("span", { class: "warn" }, "L'entrée « Téléphone (Declic) » manque dans le menu Envoyer vers."),
      h("button", { class: "btn small", onclick: async () => {
        try { await api("POST", "/api/sendto/repair"); S.data = await api("GET", "/api/state"); toast("Entrée « Envoyer vers » recréée."); renderBridge(); }
        catch (e) { toast(e.message, true); }
      } }, "Réparer")) : null,
    h("div", { style: { display: "flex", alignItems: "center", gap: "12px" } },
      h("h3", { class: "sub", style: { marginRight: "auto" } }, "Derniers envois"),
      h("button", { class: "btn small ghost", id: "outboxClear", hidden: true, onclick: async () => {
        if (!confirm("Retirer tous les envois de la télécommande ? Les fichiers d'origine restent sur le PC.")) return;
        try { await api("DELETE", "/api/outbox"); toast("Envois retirés."); } catch (e) { toast(e.message, true); }
        loadOutbox();
      } }, "Tout effacer")),
    h("ul", { class: "outbox", id: "outbox" })));
  inner.append(conn);
  if ((cfg.devices || []).length) inner.append(devicesCard(cfg));

  // Pavé tactile : sa propre carte, juste sous les échanges.
  inner.append(h("div", { class: "card panel", id: "phone-pad" },
    h("h2", {}, "Pavé tactile"),
    toggle("Autoriser la souris et le clavier du PC depuis le téléphone", !!cfg.phonePad, async (v) => { await saveConfig({ phonePad: v }); renderBridge(); }),
    h("p", { class: "help" }, cfg.phonePad ? "Sur le téléphone : Accueil › Pavé tactile, ou le bouton souris en haut de la page Raccourcis." : "Une fois autorisé, il s'ouvre sur le téléphone depuis Accueil › Pavé tactile."),
    h("p", { class: "help" }, "À n'autoriser que si tous les téléphones reliés sont de confiance : avec le pavé, on fait tout ce qu'on peut faire devant le PC.")));

  // Alimentation à distance
  const w = S.data.wol || {};
  inner.append(h("div", { class: "card panel" },
    h("h2", {}, "Allumer et éteindre à distance"),
    toggle("Boutons Éteindre, Redémarrer, Veille et Verrouiller sur la télécommande (bouton ⏻ en haut)", !cfg.noPowerButtons, async (v) => { await saveConfig({ noPowerButtons: !v }); }),
    h("p", { class: "help" }, "Pour l'allumer, il faut le réveil réseau (Wake-on-LAN) : un PC éteint ne fait plus tourner Declic, c'est donc une appli du téléphone, la box ou un autre PC qui envoie le signal à sa carte réseau. Valeurs à y renseigner :"),
    w.mac ? h("dl", { class: "kv" },
      h("dt", {}, "Adresse MAC"), h("dd", { class: "copyline" }, h("code", {}, w.mac), copyBtn(w.mac)),
      h("dt", {}, "Adresse IP"), h("dd", {}, h("code", {}, w.ip)),
      h("dt", {}, "Diffusion"), h("dd", {}, h("code", {}, w.broadcast + " (port 9)")),
      h("dt", {}, "Carte réseau"), h("dd", {}, w.iface)) : h("p", { class: "warn" }, "Carte réseau introuvable."),
    w.mac && !w.wired ? h("p", { class: "warn" }, "Le PC passe par le Wi-Fi : le réveil réseau ne fonctionne en général qu'en Ethernet (câble), ou seulement depuis la veille.") : null,
    h("p", { class: "help" }, "À activer une fois sur le PC : le réveil réseau dans le BIOS, « Autoriser ce périphérique à sortir l'ordinateur du mode veille » et « Wake on Magic Packet » dans le Gestionnaire de périphériques (carte réseau), et désactiver le démarrage rapide de Windows.")));


  // ntfy
  const topic = h("input", { type: "text", value: cfg.ntfyTopic || "", spellcheck: "false", "aria-label": "Sujet ntfy" });
  let topicTimer;
  const saveTopic = () => { clearTimeout(topicTimer); return saveConfig({ ntfyTopic: topic.value.trim() }); };
  // Un sujet facile à deviner (un prénom…) laisse n'importe qui lire les notifications sur ntfy.sh.
  const topicWarn = h("p", { class: "warn", style: { margin: 0 } }, "Sujet trop facile à deviner : en générer un au hasard.");
  const checkTopic = () => { const v = topic.value.trim(); topicWarn.hidden = !v || (v.length >= 16 && /\d/.test(v)); };
  const genTopic = h("button", { class: "btn", type: "button", onclick: () => {
    const b = crypto.getRandomValues(new Uint8Array(10));
    topic.value = "declic-" + Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
    checkTopic(); saveTopic();
  } }, "Générer");
  checkTopic();
  topic.addEventListener("input", () => { checkTopic(); clearTimeout(topicTimer); topicTimer = setTimeout(saveTopic, 500); });
  const server = h("input", { type: "text", value: cfg.ntfyServer || "https://ntfy.sh" });
  server.addEventListener("change", () => saveConfig({ ntfyServer: server.value.trim() }));
  const result = h("p", { class: "help", "aria-live": "polite" });
  const testBtn = h("button", { class: "btn phone" }, "Envoyer une notification de test");
  testBtn.addEventListener("click", async () => {
    testBtn.disabled = true;
    result.style.color = "";
    result.textContent = "Envoi…";
    try {
      await saveTopic();
      const r = await api("POST", "/api/ntfy-test");
      result.style.color = "var(--ok)";
      result.textContent = `Envoyé à ${r.server.replace("https://", "")}/${r.topic}. Rien sur le téléphone ? Vérifier que l'appli ntfy est abonnée exactement à ce sujet, et que ses notifications sont autorisées (Réglages > Notifications > ntfy).`;
    } catch (e) { result.style.color = "var(--danger)"; result.textContent = e.message; }
    testBtn.disabled = false;
  });
  // Notifications web (par défaut) : activées depuis la télécommande.
  const pushList = h("ul", { class: "help", style: { margin: "6px 0", paddingLeft: "18px" } });
  const pushResult = h("p", { class: "help", "aria-live": "polite" });
  const pushTest = h("button", { class: "btn phone", hidden: true }, "Envoyer une notification de test");
  pushTest.addEventListener("click", async () => {
    pushTest.disabled = true;
    try { await api("POST", "/api/push/test"); pushResult.style.color = "var(--ok)"; pushResult.textContent = "Envoyée."; }
    catch (e) { pushResult.style.color = "var(--danger)"; pushResult.textContent = e.message; }
    pushTest.disabled = false;
  });
  const loadPush = async () => {
    let st;
    try { st = await api("GET", "/api/push"); } catch (_) { return; }
    pushList.replaceChildren(...st.subs.map((d) => h("li", {}, h("span", { translate: "no" }, d.name || t("Appareil")), " ",
      h("button", { class: "btn small", onclick: async () => { try { await api("DELETE", "/api/push/" + d.id); } catch (e) { toast(e.message, true); } loadPush(); } }, "Retirer"))));
    pushList.hidden = !st.subs.length;
    pushTest.hidden = !st.subs.length;
  };
  loadPush();
  inner.append(h("div", { class: "card panel" },
    h("h2", {}, "Notifications sur le téléphone"),
    h("p", { class: "help", style: { fontSize: "13.5px" } }, "Le PC peut prévenir le téléphone, même loin de la maison : rappels, fichiers prêts, questions. Les notifications partent directement du PC, chiffrées de bout en bout, sans compte ni appli à installer."),
    h("p", { class: "help", style: { fontSize: "13.5px" } }, "Pour les activer : sur le téléphone, télécommande › Réglages › Notifications › « Activer sur ce téléphone »."),
    pushList, h("div", { style: { display: "grid", gap: "8px", justifyItems: "start" } }, pushTest, pushResult),
    h("details", {}, h("summary", { class: "help", style: { cursor: "pointer" } }, "Autre possibilité : l'appli ntfy"),
    h("p", { class: "help", style: { fontSize: "13.5px" } }, "Avec l'appli gratuite ntfy, les photos et fichiers arrivent aussi en pièce jointe. Elle sert seulement si aucun téléphone n'a activé les notifications ci-dessus."),
    h("ol", { class: "steps-list" },
      h("li", {}, h("span", {}, "Installer ", h("a", { href: NTFY_APP }, "ntfy depuis l'App Store"), " sur le téléphone.")),
      h("li", {}, h("div", { style: { display: "grid", gap: "8px" } }, h("span", {}, "Dans ntfy, toucher + et s'abonner à ce sujet (à garder secret : quiconque le connaît peut lire les notifications) :"), h("div", { class: "copyline" }, topic, h("button", { class: "btn small", onclick: async () => {
        try { await navigator.clipboard.writeText(topic.value.trim()); toast("Sujet copié."); } catch (_) { topic.select(); }
      } }, "Copier"), genTopic), topicWarn)),
      h("li", {}, h("div", { style: { display: "grid", gap: "8px", justifyItems: "start" } }, testBtn, result))),
    h("details", {}, h("summary", { class: "help", style: { cursor: "pointer" } }, "Serveur ntfy personnalisé"), h("label", { class: "field", style: { marginTop: "8px" } }, h("span", {}, "Adresse du serveur"), server)))));

  // Raccourcis iOS
  if (base) inner.append(recipesPanel(base, cfg.token));

  // Activité
  inner.append(h("div", { class: "card panel" }, h("h2", {}, "Activité récente"), h("ul", { class: "activity", id: "activity" }, h("li", { class: "help" }, "Chargement…"))));
  view.replaceChildren(h("div", { class: "page" }, inner));
  loadOutbox();
  pollActivity();
}

function recipe(icon, title, intro, steps, extra) {
  return h("details", { class: "recipe" }, h("summary", {}, h("span", { class: "ico", "aria-hidden": "true" }, icon), title),
    h("div", { class: "body" }, intro ? h("p", { class: "help", style: { fontSize: "13.5px" } }, intro) : null, h("ol", {}, steps.map((s) => h("li", {}, s))), extra || null));
}

function urlLine(u) { return h("span", { class: "copyline", style: { display: "inline-flex", maxWidth: "100%" } }, h("code", {}, u), copyBtn(u)); }

function recipesPanel(_base, _token) {
  const base = S.data.connectURL;
  const remote = S.data.shortcuts.filter((s) => s.remote);
  const header = () => h("span", {}, "Aucun en-tête à ajouter : l'adresse contient déjà la clé de connexion.");
  const table = remote.length
    ? h("table", { class: "table" }, remote.map((s) => h("tr", {}, h("td", {}, s.name), h("td", {}, urlLine(`${base}/api/run/${s.id}`)))))
    : h("p", { class: "help" }, "Aucun raccourci n'est « Accessible depuis le téléphone ». L'option s'active dans chaque raccourci.");
  return h("div", { class: "card panel" },
    h("h2", {}, "Raccourcis à créer dans l'appli Raccourcis"),
    h("p", { class: "help", style: { fontSize: "13.5px" } }, "Pour aller plus vite qu'avec la télécommande : un geste suffit. Les assigner au « Toucher le dos » (Réglages > Accessibilité > Toucher) ou au bouton Action."),
    h("dl", { class: "kv" }, h("dt", {}, "Adresse de connexion"), h("dd", { class: "copyline" }, h("code", {}, base), copyBtn(base))),
    h("p", { class: "help" }, "Elle contient la clé de connexion : à ne pas partager. Elle est aussi copiable depuis la télécommande du téléphone, rubrique « Configurer le téléphone »."),
    h("div", { class: "recipes" },
      recipe("", "Envoyer au PC (texte ou image)", "Copier sur le téléphone, coller sur le PC.", [
        "Action « Obtenir le presse-papiers ».",
        h("span", {}, "Action « Obtenir le contenu de l'URL » : ", urlLine(base + "/api/clipboard")),
        h("span", {}, "Méthode POST. ", header()),
        "Corps de la requête : Fichier, puis choisir la variable Presse-papiers. Les textes et les images passent tous les deux.",
      ]),
      recipe("", "Coller depuis le PC (texte ou image)", "Copier ou capturer sur le PC, coller sur le téléphone, par exemple dans Messages.", [
        h("span", {}, "Action « Obtenir le contenu de l'URL » : ", urlLine(base + "/api/clipboard")),
        h("span", {}, "Méthode GET. ", header()),
        "Action « Copier dans le presse-papiers ». Si le PC a copié une image, c'est l'image qui arrive.",
      ]),
      recipe("", "Recevoir le dernier envoi du PC", "Récupère la dernière photo ou le dernier fichier envoyé au téléphone.", [
        h("span", {}, "Action « Obtenir le contenu de l'URL » : ", urlLine(base + "/api/outbox/latest")),
        h("span", {}, "Méthode GET. ", header()),
        "Action « Enregistrer dans l'album photo » pour une image, ou « Enregistrer le fichier » pour un document.",
      ]),
      recipe("", "Envoyer au PC depuis Partager", "Une photo, un PDF ou une vidéo du téléphone arrive dans Téléchargements › Depuis le téléphone.", [
        "Dans les réglages du raccourci, activer « Afficher dans la feuille de partage ».",
        h("span", {}, "Action « Obtenir le contenu de l'URL » : ", urlLine(base + "/api/file")),
        h("span", {}, "Méthode POST. ", header()),
        "Corps : Formulaire, ajouter un champ de type Fichier nommé file, valeur Entrée du raccourci.",
      ]),
      recipe("", "Lancer un raccourci du PC", "Un bouton sur le téléphone qui déclenche un raccourci du PC.", [
        "Action « Obtenir le contenu de l'URL » avec l'adresse du raccourci ci-dessous.",
        h("span", {}, "Méthode POST. ", header()),
        "Pour transmettre un texte (dictée, note), corps JSON avec la clé text.",
      ], table)));
}

async function pollActivity() {
  clearTimeout(S.pollTimer);
  if (S.tab !== "bridge") return;
  try {
    const hist = await api("GET", "/api/history");
    const ul = $("#activity");
    if (ul) {
      const labels = { run: "Raccourci lancé", "clipboard-set": "Presse-papier reçu", "clipboard-get": "Presse-papier envoyé", file: "Fichier reçu", notify: "Message affiché", "outbox-get": "Envoi récupéré", remote: "Télécommande ouverte", answer: "Réponse du téléphone", pair: "Demande d'accès d'un téléphone", power: "Alimentation", partage: "Partage par QR code" };
      const items = hist.bridge.slice(0, 10).map((e) => h("li", {},
        h("time", {}, new Date(e.at).toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" })),
        h("span", {}, h("span", {}, labels[e.kind] || e.kind), e.detail ? [" : ", h("span", { translate: e.kind === "clipboard-get" || e.kind === "clipboard-set" ? null : "no" }, e.detail)] : null)));
      ul.replaceChildren(...(items.length ? items : [h("li", { class: "help" }, "Rien pour l'instant.")]));
    }
  } catch (_) {}
  S.pollTimer = setTimeout(pollActivity, 3000);
}

// ------------------------------------------------------------ galerie

let galleryData = null;
let galleryFilter = "all", galleryQuery = "";

async function renderGallery() {
  const view = $("#view-gallery");
  if (!galleryData) {
    try { galleryData = await api("GET", "/api/templates"); } catch (e) { toast(e.message, true); return; }
  }
  const have = new Map(S.data.shortcuts.filter((s) => s.template).map((s) => [s.template, s.id]));
  const filters = [["all", "Tout"], ...galleryData.categories.map((c) => [c, c]), ["phone", "Avec le téléphone"]];
  const chips = h("div", { class: "chips", role: "group", "aria-label": "Filtrer" }, filters.map(([v, l]) =>
    h("button", { "aria-pressed": String(galleryFilter === v), onclick: () => { galleryFilter = v; renderGallery(); } }, l)));
  const fold = (x) => String(x || "").toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "");
  const words = fold(galleryQuery).split(/\s+/).filter(Boolean);
  const text = (x) => fold([x.name, x.description, x.category, window.t ? t(x.name) + " " + t(x.description) + " " + t(x.category) : ""].join(" "));
  const match = (x) => (galleryFilter === "all" || x.category === galleryFilter || (galleryFilter === "phone" && x.phone)) &&
    words.every((w) => text(x).includes(w));
  const autoLabel = { startup: "Au démarrage", time: "À heure fixe", app_start: "Appli ouverte", app_stop: "Appli fermée", usb: "Clé USB", iphone_file: "Fichier du téléphone" };

  const card = (t) => {
    const tr = (t.shortcut.triggers || [])[0];
    const id = have.get(t.key);
    const action = id
      ? [h("span", { class: "added" }, "Ajouté"), h("button", { class: "btn small ghost", onclick: () => { S.selected = id; switchTab("shortcuts"); render(); } }, "Modifier")]
      : [h("button", { class: "btn small", onclick: (e) => addTemplate(t, e.currentTarget) }, h("span", { class: "ico" }, ""), "Ajouter")];
    return h("article", { class: "tpl" },
      h("span", { class: "key", style: { "--c": t.color }, "aria-hidden": "true" }, glyphEl({ glyph: t.glyph, name: t.name })),
      h("div", {},
        h("h3", {}, t.name),
        h("p", { title: window.t ? window.t(t.description) : t.description }, t.description)),
      h("div", { class: "foot" },
        ...action,
        t.phone ? h("span", { class: "tag phone" }, "Téléphone") : null,
        tr ? h("span", { class: "tag auto" }, autoLabel[tr.type] || "Automatique") : null));
  };
  const results = h("div", { class: "gallery-results" });
  const drawSections = () => {
    const sections = galleryData.categories.map((c) => {
      const list = galleryData.templates.filter((t) => t.category === c && match(t));
      return list.length ? h("section", { class: "gallery-section" }, h("h2", {}, c), h("div", { class: "gallery" }, list.map(card))) : null;
    }).filter(Boolean);
    results.replaceChildren(...(sections.length ? sections : [h("p", { class: "help" }, "Aucun modèle ne correspond. D'autres arrivent régulièrement, et tout se crée aussi à la main (Raccourcis › Nouveau).")]));
  };
  const search = h("input", { type: "search", class: "setsearch", value: galleryQuery, placeholder: "Chercher un modèle : pdf, micro, wifi, obs…", "aria-label": "Chercher un modèle" });
  search.addEventListener("input", () => {
    galleryQuery = search.value;
    words.splice(0, words.length, ...fold(galleryQuery).split(/\s+/).filter(Boolean));
    drawSections();
  });
  drawSections();
  const count = galleryData.templates.length;
  view.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner wide" },
    h("div", {}, h("h1", {}, "Galerie"), h("p", { class: "lead" }, `${count} raccourcis prêts à l'emploi : un clic pour les ajouter, puis tout est modifiable.`)),
    search, chips, results)));
  if (galleryQuery) setTimeout(() => { search.focus(); search.setSelectionRange(search.value.length, search.value.length); }, 0);
}

async function addTemplate(t, btn) {
  btn.disabled = true;
  await flushSave();
  try {
    const sc = await api("POST", "/api/templates/" + t.key);
    S.data.shortcuts.push(sc);
    renderLibrary();
    if (t.setup) {
      S.selected = sc.id;
      switchTab("shortcuts");
      render();
      toast(`« ${sc.name} » ajouté. À régler : ${t.setup}`);
    } else {
      toast(`« ${sc.name} » ajouté aux raccourcis.`);
      renderGallery();
    }
  } catch (e) { toast(e.message, true); btn.disabled = false; }
}

// ------------------------------------------------------------ assistant de démarrage

// Assistant de démarrage : on part de ce que la personne veut faire, on
// installe les raccourcis qui vont avec, on relie l'iPhone en direct.
const USES = [
  { key: "iphone", icon: "\uE8EA", color: "#0a7cc4", title: "Relier mon téléphone", text: "Presse-papier partagé, photos et fichiers dans les deux sens, télécommande, scanner des documents.",
    packs: ["clip-phone", "capture-phone", "dictate", "remote-play", "remote-lock", "find-phone", "qr-clip"] },
  { key: "files", icon: "\uE8A5", color: "#d13438", title: "Mes fichiers au clic droit", text: "Images → PDF, assembler des PDF, Word → PDF, convertir en PNG ou JPEG, alléger des photos.",
    packs: ["doc-img-pdf", "doc-merge", "doc-office-pdf", "menu-png", "menu-shrink", "doc-pdf-text", "qr-file"] },
  { key: "work", icon: "\uE945", color: "#ca5010", title: "Gagner du temps au quotidien", text: "Copier le texte d'une capture, nettoyer un texte copié, note rapide, minuteur, image copiée → PNG.",
    packs: ["ocr", "clean", "note", "timer", "clip-png", "screenshot", "search"] },
  { key: "play", icon: "\uE7FC", color: "#5c2d91", title: "Jouer et streamer", text: "Lecture / pause et morceau suivant depuis le téléphone, micro coupé, mode jeu, infos du PC.",
    packs: ["remote-play", "media-next", "mic", "game-on", "game-off", "pc-info"] },
  { key: "auto", icon: "\uE895", color: "#5856d6", title: "Automatiser", text: "Liens copiés sans pistage, son coupé en partant et rétabli au retour, casque connecté… D'autres dans la Galerie.",
    packs: ["auto-cleanlink", "auto-away", "auto-back-sound", "auto-headset-on"] },
];

async function openOnboarding() {
  const box = $("#onboarding");
  if (!galleryData) {
    try { galleryData = await api("GET", "/api/templates"); } catch (_) { return; }
  }
  const choice = { autostart: true, sendTo: true, clipHistory: true, classic: false, winKey: false, abbrev: true };
  let step = 0, waitTimer = null, seenSince = 0, phoneSeen = false, installed = 0, profile = "essential", detail = false;
  const profOf = () => PROFILES.find((p) => p.key === profile);
  const uses = new Set(profOf().uses), on = (mod) => !profOf().off.includes(mod);
  const steps = () => ["hello", "profile", ...(uses.has("iphone") ? ["phone"] : []), "prefs", "done"];
  const stop = () => { if (waitTimer) clearInterval(waitTimer); waitTimer = null; };

  // La scène : une grande mascotte debout sur le bas de l'écran, presque hors
  // de l'appli, qui accompagne chaque étape (fenêtre assez grande seulement ;
  // sinon, les petites mascottes dans le texte comme avant).
  const A = window.Mascot ? Mascot.act : null;
  const stage = h("div", { class: "ob-stage", "aria-hidden": "true" });
  const star = A ? Mascot.create({ size: 220, className: "ob-star" }) : null;
  if (star) stage.append(star);
  const staged = () => !!star && box.classList.contains("staged");
  const fit = () => {
    if (!star) return;
    const size = Math.round(Math.min(innerHeight * 0.46, 330, (innerWidth - 600) / 1.1));
    const ok = size >= 130;
    box.classList.toggle("staged", ok);
    if (!ok) { box.style.paddingLeft = ""; return; }
    Mascot.size(star, size);
    const need = size * 0.8 + 70, free = (innerWidth - Math.min(760, innerWidth - 60)) / 2;
    box.style.paddingLeft = Math.round(30 + 2 * Math.max(0, need - free)) + "px";
  };
  fit();
  addEventListener("resize", fit);
  // Les gestes s'enchaînent dans l'ordre ; un geste dépassé (étape quittée) saute.
  let starTok = 0, starQ = Promise.resolve(), lastName = "", dir = 0, picked = "";
  const act = (fn) => { const tok = ++starTok; starQ = starQ.then(() => (tok === starTok && staged() ? Mascot.run(star, fn) : null)).catch(() => {}); };
  const playStar = (...moves) => act(async () => { for (const mv of moves) { await A.step(star, mv); await A.sleep(150); } });
  // Il s'apprête à se hisser depuis le bas de l'écran.
  if (staged() && !Mascot.still()) A.place(star, 0, star._cell * 15.8 * 1.3);
  // Fin : il saute jusqu'à sa place à côté du logo, en rétrécissant.
  const flyHome = async () => {
    removeEventListener("resize", fit);
    const brand = brandMascot;
    if (!staged() || !brand || Mascot.still()) { box.hidden = true; return; }
    Mascot.pose(star, null);
    // Le geste en cours se termine s'il est court ; les suivants sautent.
    starTok++;
    await Promise.race([starQ, A.sleep(450)]);
    star.getAnimations().forEach((x) => x.cancel());
    const a = star.getBoundingClientRect(), b = brand.getBoundingClientRect();
    const dx = b.left + b.width / 2 - (a.left + a.width / 2), dy = b.bottom - a.bottom, k = b.height / a.height;
    brand.style.visibility = "hidden";
    star.style.transformOrigin = "50% 100%";
    star.classList.add("m-on", "m-air");
    box.classList.add("ob-leaving");
    const base = "translate(" + star._x + "px," + star._y + "px) ";
    const fly = star.animate([
      { transform: base + "translate(0,0) scale(1)" },
      { transform: base + "translate(" + dx * 0.45 + "px," + (Math.min(dy, 0) - 140) + "px) scale(" + (1 + k) / 2 + ")", offset: 0.5 },
      { transform: base + "translate(" + dx + "px," + dy + "px) scale(" + k + ")" },
    ], { duration: 950, easing: "cubic-bezier(.45,0,.55,1)", fill: "forwards" });
    // Fenêtre cachée pendant le saut : l'animation n'avance plus, on n'attend pas.
    await Promise.race([fly.finished.catch(() => {}), A.sleep(1500)]);
    fly.cancel();
    Mascot.pose(star, null); star.classList.remove("m-on", "m-air");
    box.hidden = true;
    box.classList.remove("ob-leaving");
    brand.style.visibility = "";
    Mascot.scene(brand, ["hop", "wave"]);
  };

  const draw = () => {
    stop();
    const list = steps(), name = list[step];
    const dots = h("div", { class: "ob-dots", "aria-hidden": "true" });
    const redot = () => dots.replaceChildren(...steps().map((_, i) => h("span", { class: i === step ? "on" : "" })));
    redot();
    let next = null;
    let body = [], nextLabel = "Continuer", onNext = async () => { step++; draw(); };
    if (name === "hello") {
      // La mascotte se présente à côté de ses touches : saut, coucou, clin d'œil.
      const m = staged() ? null : mascot({ size: 96, greet: ["hop", "wave", "wink"], className: "ob-mascot" });
      body = [
        h("div", { class: "ob-hello" }, m,
          h("div", { class: "ob-keys", "aria-hidden": "true" }, [["#007AFF", "search"], ["#34C759", "phone"], ["#FF9500", "download"], ["#AF52DE", "camera"]].map(([c, g]) => h("span", { class: "key", style: { "--c": c } }, glyphEl({ glyph: g, name: "" }))))),
        h("h1", {}, "Bienvenue dans Declic"),
        h("p", { class: "lead" }, "Des raccourcis qui font le travail : en un clic, une touche, un clic droit, ou tout seuls. Et le téléphone relié au PC."),
        h("p", { class: "help" }, "Une minute pour tout mettre en place. Rien n'est envoyé sur Internet."),
      ];
      nextLabel = "C'est parti";
    } else if (name === "profile") {
      body = [
        h("h1", {}, "Pour quoi faire ?"),
        h("p", { class: "lead" }, "Un choix pour commencer : les raccourcis qui vont avec s'installent, le reste se rajoute à tout moment dans Réglages › Fonctionnalités."),
        profileCards(profile, (p) => { profile = p.key; picked = p.key; uses.clear(); p.uses.forEach((u) => uses.add(u)); draw(); }),
        h("details", { class: "ob-more", open: detail || null, ontoggle: (e) => { detail = e.currentTarget.open; } },
          h("summary", {}, "Choisir en détail ce qui s'installe"),
          h("div", { class: "ob-chips" }, USES.map((u) => {
            const card = h("button", { class: "ob-chip", title: t(u.text), "aria-pressed": String(uses.has(u.key)), onclick: () => {
              uses.has(u.key) ? uses.delete(u.key) : uses.add(u.key);
              card.setAttribute("aria-pressed", String(uses.has(u.key)));
              redot();
              if (staged()) playStar(uses.has(u.key) ? "nod" : "wink");
            } }, h("span", { "aria-hidden": "true" }, u.icon), u.title);
            return card;
          }))),
      ];
    } else if (name === "phone") {
      const url = S.data.remoteURL;
      // La mascotte attend le téléphone, puis se réjouit.
      const waitM = staged() ? null : mascot({ size: 30, mood: phoneSeen ? "idle" : "think" });
      const statusText = h("span", {}, phoneSeen ? "Téléphone relié ! Il reste à ajouter la page à l'écran d'accueil." : "En attente du téléphone…");
      const status = h("p", { class: "ob-wait" + (phoneSeen ? " ok" : "") + (waitM ? " has-mascot" : "") }, waitM, statusText);
      body = [
        h("h1", {}, "Relier le téléphone"),
        h("p", { class: "lead" }, "Le téléphone doit être sur le même Wi-Fi que ce PC."),
        h("div", { class: "ob-card" }, url ? h("div", { class: "hero-phone" },
          h("div", { class: "qr" }, qrImg(url)),
          h("ol", { class: "steps-list" },
            h("li", {}, h("span", {}, "Ouvrir l'appareil photo du téléphone et viser ce code, puis toucher le lien jaune.")),
            h("li", {}, h("span", {}, "Si une autorisation est demandée (réseau local, réseaux privés) : l'accepter.")),
            h("li", {}, h("span", {}, "Sur le téléphone, garder la page comme une appli : Partager › « Sur l'écran d'accueil » (iPhone) ou ⋮ › « Ajouter à l'écran d'accueil » (Android)."))),
          h("details", { class: "ob-more" }, h("summary", {}, "Rien ne se passe ?"),
            h("p", { class: "help" }, "Vérifier que le téléphone est sur le Wi-Fi de ce PC (pas en 4G ou 5G, ni sur un réseau invité). Si Windows a demandé l'accès au réseau, « Réseaux privés » doit être coché."),
            h("p", { class: "help" }, "Si Safari affiche une erreur de connexion sécurisée, l'adresse doit commencer par http:// (sans s)."))) :
          h("p", { class: "warn" }, "Ce PC n'est relié à aucun réseau pour l'instant. Le téléphone pourra être relié plus tard depuis l'onglet Téléphone.")),
        url ? status : null,
      ];
      if (!seenSince) seenSince = Date.now();
      if (url && !phoneSeen) waitTimer = setInterval(async () => {
        try {
          const r = await api("GET", "/api/bridge/seen?since=" + seenSince);
          if (r.seen) {
            phoneSeen = true; stop(); statusText.textContent = t("Téléphone relié ! Il reste à ajouter la page à l'écran d'accueil."); status.classList.add("ok"); if (next) next.textContent = t("Continuer");
            if (waitM) { Mascot.mood(waitM, "idle"); Mascot.scene(waitM, ["happy", "wave"]); }
            if (staged()) { Mascot.pose(star, null); Mascot.mood(star, "idle"); playStar("cheer", "wave"); }
          }
        } catch (_) {}
      }, 1500);
      nextLabel = phoneSeen || !url ? "Continuer" : "Plus tard";
    } else if (name === "prefs") {
      body = [
        h("h1", {}, "Derniers réglages"),
        h("p", { class: "lead" }, "Les réglages conseillés sont déjà cochés : il n'y a rien à changer pour commencer."),
        h("div", { class: "ob-card" },
          S.data.store ? null : toggle("Lancer Declic avec Windows (discret, près de l'horloge)", choice.autostart, (v) => (choice.autostart = v)),
          toggle("Garder un historique de ce qui est copié (les mots de passe copiés sont ignorés)", choice.clipHistory, (v) => (choice.clipHistory = v)),
          uses.has("iphone") && !S.data.store ? toggle("Ajouter « Téléphone » au menu Envoyer vers (clic droit sur un fichier)", choice.sendTo, (v) => (choice.sendTo = v)) : null,
          uses.has("files") && !S.data.classicMenu && !S.data.store ? h("div", {},
            toggle("Afficher les actions Declic directement au clic droit (menu complet de Windows 10)", choice.classic, (v) => (choice.classic = v)),
            h("p", { class: "help" }, "Sinon, sous Windows 11, elles sont dans « Afficher plus d'options ». L'Explorateur redémarre une seconde.")) : null),
      ];
      nextLabel = "Installer";
      onNext = async () => {
        const have = new Set(S.data.shortcuts.map((s) => s.template).filter(Boolean));
        const picks = [...new Set(USES.filter((u) => uses.has(u.key)).flatMap((u) => u.packs))].filter((k) => !have.has(k) && galleryData.templates.some((t) => t.key === k));
        try {
          const r = await api("POST", "/api/onboarding", { autostart: choice.autostart, sendTo: uses.has("iphone") ? choice.sendTo : undefined, clipHistory: choice.clipHistory, templates: picks });
          installed = r.added ?? picks.length;
          if (choice.classic) api("POST", "/api/classic-menu", { on: true }).catch(() => {});
          const prof = profOf();
          await api("PUT", "/api/config", { modulesOff: prof.off, profile: prof.key });
          // « ;date » s'essaie à la page suivante : prête avant d'y arriver.
          const have = S.data.config.abbrevs || [];
          if (on("abbrevs") && !have.some((a) => a.key === ";date")) await saveConfig({ abbrevs: [...have, { key: ";date", text: "{{date}}" }] });
          S.data = await api("GET", "/api/state");
        } catch (e) { toast(e.message, true); return; }
        step++; draw();
      };
    } else {
      const pk = S.data.paletteKey, sk = S.data.selectionKey;
      const gesture = (key, name2, text, ...more) => h("div", { class: "ob-gesture" }, h("div", { class: "ob-gesture-head" }, key ? h("kbd", {}, key) : null, h("strong", {}, name2)), h("p", { class: "help" }, text), ...more);
      // « ;date » se tape ici pour de vrai : l'abréviation marche dans toutes les fenêtres.
      const tryIt = h("input", { type: "text", class: "ob-try", placeholder: t("Taper ;date ici"), "aria-label": t("Taper ;date ici") });
      let typed = false;
      tryIt.addEventListener("input", () => {
        if (tryIt.value.includes(";date")) typed = true;
        if (/\d/.test(tryIt.value) && !tryIt.value.includes(";") && !tryIt._ok) { tryIt._ok = true; tryIt.classList.add("ok"); if (staged()) playStar("cheer"); }
      });
      body = [
        staged() ? null : mascot({ size: 72, greet: ["happy", "wave"], className: "ob-mascot" }),
        h("h1", {}, "C'est prêt 🎉"),
        h("p", { class: "lead" }, installed ? `${installed} raccourci${installed > 1 ? "s" : ""} installé${installed > 1 ? "s" : ""}. À retenir, partout dans Windows :` : "À retenir, partout dans Windows :"),
        h("div", { class: "ob-card ob-gestures" },
          gesture(pk ? prettyKey(pk) : "", "Recherche", "Quelques lettres suffisent : une appli, un fichier, un réglage de Windows, un calcul (12*4,5), un raccourci Declic. Entrée l'ouvre.",
            toggle("L'ouvrir aussi avec la touche Windows seule (à la place du menu Démarrer)", choice.winKey, (v) => (choice.winKey = v))),
          sk ? gesture(prettyKey(sk), "Menu du texte sélectionné", "Sélectionner un texte n'importe où, puis ce raccourci : MAJUSCULES, traduire, chercher, envoyer au téléphone…") : null,
          on("abbrevs") ? gesture(";date", "Abréviations", "Une abréviation tapée est remplacée par le texte complet : adresse, signature, réponse type…", tryIt) : null,
          on("widgets") ? gesture(t("Accueil"), "Widgets en grand", "Musique, performances, météo : un clic sur un widget l'ouvre en grand, un clic à côté le réduit.") : null,
          uses.has("files") ? gesture(t("Clic droit"), "Fichiers", "Sur une image ou un PDF › Declic : Images → PDF, Convertir en PNG…") : null),
      ];
      nextLabel = "Découvrir l'accueil";
      onNext = async () => {
        await saveConfig({ launcherWinKey: choice.winKey, seenVersion: S.data.version });
        S.data = await api("GET", "/api/state");
        switchTab("launcher"); render(); clearInterval(idler); await flyHome();
      };
    }
    next = h("button", { class: "btn primary" }, nextLabel);
    next.addEventListener("click", async () => { next.disabled = true; dir = 1; try { await onNext(); } finally { next.disabled = false; } });
    const back = step > 0 && name !== "done" ? h("button", { class: "btn ghost", onclick: () => { dir = -1; step--; draw(); } }, "Retour") : null;
    const skip = name === "hello" ? h("button", { class: "btn ghost", onclick: async () => {
      try { await api("POST", "/api/onboarding", { autostart: true, clipHistory: true, templates: USES.find((u) => u.key === "work").packs }); await saveConfig({ seenVersion: S.data.version }); S.data = await api("GET", "/api/state"); } catch (_) {}
      removeEventListener("resize", fit);
      clearInterval(idler); box.hidden = true; render();
    } }, "Passer") : null;
    // Aux étapes de réglage, la mascotte arrive en marchant et montre le bouton.
    const walker = !staged() && ["profile", "prefs"].includes(name) ? mascot({ size: 34, x: -90, className: "ob-walker", greet: ["walk:90", "right"] }) : null;
    const slide = dir > 0 && name !== lastName ? " ob-in-r" : dir < 0 && name !== lastName ? " ob-in-l" : "";
    box.replaceChildren(stage, h("div", { class: "ob" + slide }, ...body, h("div", { class: "ob-foot" }, dots, walker, skip, back, next)));
    next.focus({ preventScroll: true });
    if (name !== lastName) box.scrollTop = 0;
    if (staged()) directStar(name);
    lastName = name;
  };
  // Ce que fait la grande mascotte à chaque étape.
  const PROFILE_POSE = { gamer: "pad", office: "type" };
  const directStar = (name) => {
    const fresh = name !== lastName;
    if (fresh) { Mascot.pose(star, null); Mascot.mood(star, "idle"); }
    if (name === "hello") {
      if (!lastName && !Mascot.still()) act(async () => { await A.hoist(star, 0, 0, false); await A.sleep(200); await A.step(star, "wave"); await A.sleep(150); await A.step(star, "wink"); });
      else if (fresh) playStar("wave");
    } else if (name === "profile") {
      if (picked) {
        Mascot.pose(star, PROFILE_POSE[picked] || null);
        if (picked === "all") playStar("dance");
        else if (picked === "essential") playStar("happy");
        else playStar("nod");
        picked = "";
      } else if (fresh) { Mascot.pose(star, PROFILE_POSE[profile] || null); playStar("right"); }
    } else if (name === "phone") {
      if (fresh && !phoneSeen) { Mascot.pose(star, "phone"); Mascot.mood(star, "think"); }
      else if (fresh) playStar("wave");
    } else if (name === "prefs") {
      if (fresh) act(async () => { await A.step(star, "idea"); await A.step(star, "right"); });
    } else if (fresh) playStar("cheer", "salute");
  };
  // Entre deux étapes, il vit : un petit geste de temps en temps. Un clic sur
  // lui le chatouille.
  const idler = setInterval(() => {
    if (box.hidden || document.hidden || !staged() || Mascot.still() || star.dataset.pose || star._busy || Math.random() < 0.35) return;
    playStar(["glance", "wink", "nod", "stretch", "hop", "phew", "yawn", "glance"][Math.floor(Math.random() * 8)]);
  }, 7000);
  if (star) star.addEventListener("click", () => { if (!Mascot.still()) playStar(["laugh", "spin", "flip", "love", "dance"][Math.floor(Math.random() * 5)]); });
  box.hidden = false;
  draw();
}

// ------------------------------------------------------------ glisser-déposer, liens, navigation

let dragDepth = 0;
const hasFiles = (e) => [...(e.dataTransfer?.types || [])].includes("Files");
window.addEventListener("dragenter", (e) => { if (!hasFiles(e) || S.tab === "share") return; dragDepth++; $("#dropveil").hidden = false; document.body.classList.add("dragging"); });
window.addEventListener("dragleave", (e) => { if (!hasFiles(e)) return; dragDepth = Math.max(0, dragDepth - 1); if (!dragDepth) { $("#dropveil").hidden = true; document.body.classList.remove("dragging"); } });
window.addEventListener("dragover", (e) => { if (hasFiles(e)) e.preventDefault(); });
window.addEventListener("drop", async (e) => {
  if (!hasFiles(e)) return;
  e.preventDefault();
  dragDepth = 0;
  $("#dropveil").hidden = true;
  document.body.classList.remove("dragging");
  const files = [...e.dataTransfer.files];
  if (files.length && files.every((f) => f.name.toLowerCase().endsWith(".declic"))) {
    // L'un après l'autre : le suivant attend que la fenêtre du précédent se ferme.
    for (const f of files) { await dialogClosed(); await importText(await f.text()); }
    return;
  }
  if (S.tab === "share") { holdShareFiles(files); return; }
  uploadToPhone(files);
});
$("#importBtn").addEventListener("click", pickImportFile);
{
  const navPick = h("input", { type: "file", multiple: true, hidden: true, onchange: (e) => { uploadToPhone(e.target.files); e.target.value = ""; } });
  document.body.append(navPick);
  $("#navDrop").addEventListener("click", () => navPick.click());
}

document.addEventListener("click", (e) => {
  const a = e.target.closest("a[href^='http']");
  if (!a) return;
  e.preventDefault();
  api("POST", "/api/open-url", { url: a.href }).catch((err) => toast(err.message, true));
});

async function checkNav() {
  try {
    const r = await api("GET", "/api/nav");
    if (r.tab === "import") checkPendingImport();
    else if (r.tab && TABS.includes(splitHash(r.tab)[0])) switchTab(r.tab);
  } catch (_) {}
}
window.addEventListener("focus", checkNav);
window.addEventListener("hashchange", () => {
  const [t, sub] = splitHash(location.hash);
  if (TABS.includes(t) && (t !== S.tab || (t === "settings" && sub !== S.setCat))) switchTab(t, sub);
});

// ------------------------------------------------------------ la mascotte
// Declic, la mascotte (mascot.js) : dans la barre de gauche, elle salue au
// lancement et « clique » quand un raccourci se lance. Elle accompagne aussi
// l'assistant, les pages vides et Quoi de neuf. Réglages › Apparence peut la
// garder immobile ; elle l'est aussi quand Windows réduit les animations.
let brandMascot = null;
const mascot = (opts) => (window.Mascot ? Mascot.create(opts) : null);
function applyMascotStill() { document.documentElement.toggleAttribute("data-mascot-still", !!S.data?.config?.mascotStill); }
function mascotPlay(move) { if (brandMascot) Mascot.play(brandMascot, move); }
function mountBrandMascot() {
  applyMascotStill();
  const img = $(".brand img");
  if (!img || !window.Mascot) return;
  brandMascot = Mascot.create({ size: 30, label: "Declic", greet: ["hop", "wave"] });
  img.replaceWith(brandMascot);
  startRoam();
}

// Les balades (mascot-roam.js) : sur l'Accueil, il marche sur le haut des
// touches et des widgets, fait des tractions sous la barre, grimpe le long de
// la barre de gauche ; ailleurs, il visite le haut des cartes. Réglages ›
// Apparence › Mascotte : Jamais, Parfois, Souvent, Toujours.
function startRoam() {
  if (!window.MascotRoam) return;
  const all = (sel) => [...document.querySelectorAll(sel)];
  const home = () => S.tab === "launcher";
  MascotRoam.start({
    level: () => S.data?.config?.mascotRoam || "some",
    size: () => 34,
    blocked: () => !$("#onboarding").hidden || $("#dialog").open || document.body.classList.contains("dragging") ||
      !!document.querySelector(".launch-grid.editing, .drag-ghost, .wcell.resizing"),
    ledges: () => (home() ? all("#view-launcher .launch-grid > .launch-cell, #view-launcher .wb-page .wb-art") : all("#view-" + S.tab + " .card")),
    walls: () => { const n = $(".nav"); return n ? [{ x: n.getBoundingClientRect().right, side: "L" }] : []; },
    floor: () => innerHeight - 2,
    bars: () => (home() ? all("#view-launcher .home-bar") : []),
    courier: () => $("#navDrop"),
    toast: () => $("#toast"),
    music: () => (home() ? document.querySelector("#view-launcher .hw-media.music, #view-launcher .wb-page .wb-art.music") : null),
    tempo: async () => { // écoute de la sortie audio du PC, seulement pendant qu'il danse
      const r0 = performance.now();
      try { const a = await api("GET", "/api/audio/live"), r1 = performance.now(); Mascot.tempo(a.bpm ? { bpm: a.bpm, at: r1 - a.beatAgo - (r1 - r0) / 2 } : null); } catch (_) {}
    },
    live: () => (home() ? document.querySelector('#view-launcher [data-mascot="live"].on') : null),
    cell: (el) => el.closest(".launch-cell") || el,
    status: () => api("GET", "/api/clic"),
    celebrated: (n) => api("POST", "/api/clic/seen", { n }).catch(() => {}),
    text: (n) => t("{} lancements !").replace("{}", n.toLocaleString(document.documentElement.lang || "fr")),
  });
  if (brandMascot) MascotRoam.watch(brandMascot);
}

// Démarrage une fois tous les scripts lus (editor4 à editor11 compris) :
// sinon une réponse rapide de /api/state peut arriver avant eux.
const whenScriptsReady = document.readyState === "loading" ? new Promise((r) => document.addEventListener("DOMContentLoaded", r, { once: true })) : Promise.resolve();
whenScriptsReady.then(() => load(false)).then(() => {
  mountBrandMascot();
  const [t, sub] = splitHash(location.hash);
  switchTab(TABS.includes(t) ? t : "launcher", sub);
  if (t === "import") checkPendingImport();
  if (!S.data.config.onboarded) openOnboarding();
  else if (S.data.config.seenVersion !== S.data.version) openWhatsNew();
}).catch((e) => {
  document.body.replaceChildren(h("div", { class: "page" }, h("div", { class: "page-inner" }, h("h1", {}, "Declic ne répond pas"), h("p", { class: "lead" }, e.message))));
});

// Nom du PC sur la télécommande, et nom réseau (adresse qui ne change pas).
function pcIdentity(cfg) {
  const name = h("input", { type: "text", value: cfg.pcName || "", placeholder: S.data.pcName, style: { maxWidth: "260px" }, "aria-label": "Nom de ce PC sur la télécommande" });
  name.addEventListener("change", async () => {
    if (await saveConfig({ pcName: name.value.trim() })) { S.data = await api("GET", "/api/state"); toast("Nom du PC enregistré."); }
  });
  return h("div", { style: { display: "grid", gap: "8px" } },
    h("label", { class: "field" }, h("span", {}, "Nom de ce PC sur la télécommande"), name),
    h("p", { class: "help" }, cfg.localOk
      ? `Le téléphone joint ce PC par son nom, ${S.data.localName} : la télécommande continue de marcher même si la box change l'adresse du PC.`
      : `Après le scan, la télécommande passe d'elle-même au nom ${S.data.localName}, qui ne change pas (si le Wi-Fi le permet). Sinon, si la box change l'adresse du PC, Declic prévient qu'il faut rescanner.`));
}

// Appareils reliés : chacun ses pages ; renommer ou oublier.
function devicesCard(cfg) {
  const ago = (sec) => {
    const d = Date.now() / 1000 - sec;
    return d < 120 ? t("à l'instant") : d < 7200 ? t("il y a {} min").replace("{}", Math.round(d / 60)) : d < 172800 ? t("il y a {} h").replace("{}", Math.round(d / 3600)) : new Date(sec * 1000).toLocaleDateString();
  };
  const save = async (list) => { if (await saveConfig({ devices: list })) renderBridge(); };
  return h("div", { class: "card panel", id: "devices" },
    h("h2", {}, "Appareils reliés"),
    h("p", { class: "help" }, "Chaque téléphone ou tablette a ses propres pages, colonnes et tailles de widgets, réglées depuis l'appareil (appui long sur une touche). Une tablette en paysage affiche plus de touches."),
    h("div", { class: "dev-list" }, cfg.devices.map((d) => h("div", { class: "dev-row" },
      h("span", { class: "ico", "aria-hidden": "true" }, d.kind === "tablet" ? "\uE70A" : "\uE8EA"),
      h("span", { class: "tx" }, h("strong", { translate: "no" }, d.name), h("small", {}, (d.kind === "tablet" ? t("Tablette") : t("Téléphone")) + " · " + ago(d.seen))),
      h("button", { class: "btn small", onclick: () => {
        const n = prompt(t("Nom de l'appareil :"), d.name);
        if (n && n.trim()) save(cfg.devices.map((x) => (x.id === d.id ? { ...x, name: n.trim() } : x)));
      } }, "Renommer"),
      h("button", { class: "btn small", onclick: () => {
        if (confirm(t("Oublier « {} » ? Ses pages et sa disposition sont retirées ; il réapparaît s'il se reconnecte.").replace("{}", d.name))) save(cfg.devices.filter((x) => x.id !== d.id));
      } }, "Oublier")))));
}
