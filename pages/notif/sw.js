// Declic Notifs : reçoit les notifications chiffrées envoyées par le PC.
// Rien n'est envoyé ailleurs : les 30 dernières restent sur ce téléphone.
const HIST = "declic-notif-v1";

async function remember(m) {
  const c = await caches.open(HIST);
  const r = await c.match("history");
  const list = r ? await r.json() : [];
  list.unshift({ ...m, at: Date.now() });
  await c.put("history", new Response(JSON.stringify(list.slice(0, 30)), { headers: { "Content-Type": "application/json" } }));
}

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("push", (e) => {
  let m = {};
  try { m = e.data ? e.data.json() : {}; } catch (_) { m = { body: e.data ? e.data.text() : "" }; }
  const title = m.title || "Declic";
  e.waitUntil(Promise.all([
    remember(m),
    self.registration.showNotification(title, { body: m.body || "", tag: m.tag || undefined, icon: "icon-192.png", badge: "icon-192.png", data: m }),
    self.clients.matchAll({ type: "window" }).then((cs) => cs.forEach((c) => c.postMessage({ type: "push", m }))),
  ]));
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const m = e.notification.data || {};
  const target = m.url || "./";
  e.waitUntil((async () => {
    const cs = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    if (!m.url && cs.length) return cs[0].focus();
    return self.clients.openWindow(target);
  })());
});
