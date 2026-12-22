// Le relais vers Declic, sur ce PC uniquement (127.0.0.1). lien.json est écrit
// par Declic à côté de ce fichier : son port et une clé propre à l'extension.
"use strict";
importScripts("sites.js");
let link = null;
const getLink = async () => link || (link = await (await fetch(chrome.runtime.getURL("lien.json"), { cache: "no-store" })).json());

async function declic(path, o = {}) {
  const l = await getLink();
  const r = await fetch(`http://127.0.0.1:${l.port}/ext/${path}`, { ...o, cache: "no-store", credentials: "omit", headers: { "X-Declic-Ext": l.token, "Content-Type": "application/json" } });
  renew(r.headers.get("X-Declic-Ext-Version"));
  return r;
}

// Deux navigateurs peuvent donner le même numéro à deux onglets.
let mine = null;
const key = async (tab) => {
  if (!mine) { mine = (await chrome.storage.local.get("me")).me; if (!mine) await chrome.storage.local.set({ me: (mine = crypto.randomUUID().slice(0, 8)) }); }
  return mine + "-" + tab;
};

// Declic a remplacé les fichiers par une version plus récente : l'extension se
// relance avec, une seule fois par version.
async function renew(v) {
  if (!v || v === chrome.runtime.getManifest().version) return;
  const { tried } = await chrome.storage.local.get("tried");
  if (tried === v) return;
  await chrome.storage.local.set({ tried: v });
  chrome.runtime.reload();
}

chrome.runtime.onMessage.addListener((m, from, reply) => {
  const at = from.tab && from.tab.id;
  (async () => {
    try {
      const tab = at && (await key(at));
      if (m.t === "refresh") { await register(); return reply({ ok: true }); }
      if (m.t === "hello") { const r = await declic("hello"); return reply({ ok: r.ok, off: r.status === 403 }); }
      if (!tab || from.frameId) return reply({ off: true });
      if (m.t === "nap") { await new Promise((r) => setTimeout(r, Math.min(m.ms || 0, 2000))); return reply(null); }
      if (m.t === "wait") { const r = await declic("wait?tab=" + tab); return reply(r.status === 200 ? { cmd: await r.json() } : { off: r.status !== 204 }); }
      if (m.t === "state") { const r = await declic("state", { method: "POST", body: JSON.stringify({ tab, site: new URL(from.url).hostname, state: m.state }) }); return reply({ ok: r.ok }); }
      if (m.t === "done") { const r = await declic("done", { method: "POST", body: JSON.stringify({ tab, n: m.n, ok: m.ok }) }); return reply({ ok: r.ok }); }
      reply(null);
    } catch (_) { link = null; reply({ off: true }); } // Declic est fermé
  })();
  return true;
});

chrome.tabs.onRemoved.addListener(async (id) => { try { await declic("state", { method: "POST", body: JSON.stringify({ tab: await key(id), state: null }) }); } catch (_) {} });

// Les scripts ne sont posés que sur les sites autorisés.
let work = Promise.resolve();
const register = () => (work = work.then(async () => {
  const { origins = [] } = await chrome.permissions.getAll();
  const matches = origins.filter((o) => o.startsWith("https://"));
  await chrome.scripting.unregisterContentScripts().catch(() => {});
  if (!matches.length) return;
  await chrome.scripting.registerContentScripts([
    { id: "page", matches, js: ["page.js"], world: "MAIN", runAt: "document_start" },
    { id: "bridge", matches, js: ["bridge.js"], runAt: "document_idle" },
  ]);
  // Les onglets déjà ouverts aussi : rien à recharger.
  for (const t of await chrome.tabs.query({ url: matches })) {
    if (t.discarded) continue;
    try {
      await chrome.scripting.executeScript({ target: { tabId: t.id }, files: ["page.js"], world: "MAIN" });
      await chrome.scripting.executeScript({ target: { tabId: t.id }, files: ["bridge.js"] });
    } catch (_) {}
  }
}).catch(() => {}));
chrome.runtime.onInstalled.addListener((d) => { register(); if (d.reason === "install") chrome.tabs.create({ url: chrome.runtime.getURL("popup.html?page=1") }); });
chrome.runtime.onStartup.addListener(register);
chrome.permissions.onAdded.addListener(register);
chrome.permissions.onRemoved.addListener(register);
