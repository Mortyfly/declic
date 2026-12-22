// Entre la page et l'extension : fait passer l'état dans un sens, les
// commandes de Declic dans l'autre. L'attente d'une commande est une seule
// demande qui reste ouverte : rien ne tourne quand rien ne joue.
(() => {
  "use strict";
  const run = Symbol.for("declic-bridge");
  if (globalThis[run] && globalThis[run].alive()) return;
  let on = true, has = false, waiting = false;
  const alive = () => { try { return on && !!chrome.runtime.id; } catch (_) { return false; } };
  globalThis[run] = { alive };
  const ask = async (m) => { try { return await chrome.runtime.sendMessage(m); } catch (_) { return null; } };
  const nap = (t) => new Promise((r) => setTimeout(r, t));

  document.addEventListener("declic:state", async (e) => {
    if (!alive()) return;
    let s = null;
    try { s = JSON.parse(e.detail); } catch (_) { return; }
    if (!s && !has) return;
    has = !!s;
    await ask({ t: "state", state: s });
    if (has) wait();
  });

  const done = new Map();
  document.addEventListener("declic:done", (e) => { try { const d = JSON.parse(e.detail), f = done.get(d.n); if (f) { done.delete(d.n); f(!!d.ok); } } catch (_) {} });
  const order = (c) => new Promise((r) => { done.set(c.n, r); setTimeout(() => { if (done.delete(c.n)) r(false); }, 4000); document.dispatchEvent(new CustomEvent("declic:run", { detail: JSON.stringify(c) })); });

  document.addEventListener("declic:nap", async (e) => { const [n, t] = String(e.detail).split(":"); await ask({ t: "nap", ms: +t }); document.dispatchEvent(new CustomEvent("declic:napped", { detail: n })); });

  async function wait() {
    if (waiting) return;
    waiting = true;
    while (has && alive()) {
      const r = await ask({ t: "wait" });
      if (!alive()) break;
      if (r && r.cmd) order(r.cmd).then((ok) => ask({ t: "done", n: r.cmd.n, ok }));
      else if (!r || r.off) { await nap(r && r.off ? 15000 : 3000); document.dispatchEvent(new CustomEvent("declic:ask")); }
      else document.dispatchEvent(new CustomEvent("declic:ask"));
    }
    waiting = false;
  }

  addEventListener("pagehide", () => { if (has) { has = false; ask({ t: "state", state: null }); } });
  addEventListener("pageshow", () => document.dispatchEvent(new CustomEvent("declic:ask")));
  document.dispatchEvent(new CustomEvent("declic:ask"));
})();
