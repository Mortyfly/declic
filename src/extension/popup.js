"use strict";
const t = (k, a) => chrome.i18n.getMessage(k, a) || k, $ = (s) => document.querySelector(s);
document.documentElement.lang = chrome.i18n.getUILanguage();
document.querySelectorAll("[data-t]").forEach((e) => (e.textContent = t(e.dataset.t)));
if (new URLSearchParams(location.search).has("page")) document.body.classList.add("page");
const allowed = (origins) => chrome.permissions.contains({ origins });
const known = (h) => SITES.some((s) => s.matches.some((m) => new URL(m.replace("/*", "/")).hostname === h));

async function set(origins, on) {
  try { await (on ? chrome.permissions.request({ origins }) : chrome.permissions.remove({ origins })); } catch (_) {}
  await chrome.runtime.sendMessage({ t: "refresh" }).catch(() => {});
  draw();
}

function row(name, origins, on) {
  const l = document.createElement("label"), s = document.createElement("span"), i = document.createElement("input");
  l.className = "row"; s.textContent = name; i.type = "checkbox"; i.checked = on;
  i.addEventListener("change", () => set(origins, i.checked));
  l.append(s, i);
  return l;
}

async function draw() {
  const rows = [], off = [];
  for (const s of SITES) { const on = await allowed(s.matches); rows.push(row(s.name, s.matches, on)); if (!on) off.push(...s.matches); }
  const { origins = [] } = await chrome.permissions.getAll();
  for (const o of origins.filter((x) => x.startsWith("https://"))) { const h = o.slice(8).split("/")[0]; if (!known(h)) rows.push(row(h, [o], true)); }
  $("#sites").replaceChildren(...rows);
  $("#all").hidden = !off.length;
  $("#all").onclick = () => set(off, true);
  // Un autre lecteur, dans l'onglet affiché : au cas par cas.
  const here = $("#here");
  here.hidden = true;
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  let u = null;
  try { u = new URL(tab.url); } catch (_) {}
  if (u && u.protocol === "https:" && !known(u.hostname) && !(await allowed([u.origin + "/*"]))) {
    here.hidden = false; here.textContent = t("here", u.hostname); here.onclick = () => set([u.origin + "/*"], true);
  }
}
draw();
(async () => {
  const r = await chrome.runtime.sendMessage({ t: "hello" }).catch(() => null), s = $("#state");
  s.className = r && r.ok ? "ok" : "no";
  s.textContent = t(r && r.ok ? "linked" : "closed");
})();
