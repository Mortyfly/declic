"use strict";
/* Declic 0.4 — lanceur, import de raccourcis, réglages avancés. */

// ------------------------------------------------------------ lanceur

let launcherGroup = "";
let launcherPage = (() => { try { return localStorage.getItem("declic.page") || ""; } catch (_) { return ""; } })();
let launcherEdit = false;
const ALL_PAGE = "*";

function prettyKey(k) {
  return (k || "").split("+").filter(Boolean).map((p) => ({ ctrl: "Ctrl", shift: t("Maj"), alt: "Alt", win: "Win", space: t("Espace") }[p] || p.toUpperCase())).join("+");
}

const pages = () => S.data.config.launcherPages || [];
async function savePages(list) {
  if (await saveConfig({ launcherPages: list })) renderLauncher();
}
// Relit les pages côté PC (un raccourci créé ailleurs a pu y être ajouté).
async function refreshPages() {
  try { const st = await api("GET", "/api/state"); S.data.config.launcherPages = st.config.launcherPages; S.data.shortcuts = st.shortcuts; } catch (_) {}
}
function setPage(id) {
  launcherPage = id; launcherEdit = false;
  try { localStorage.setItem("declic.page", id); } catch (_) {}
  renderLauncher();
}

function renderLauncher() {
  const before = launcherSnapshot();
  renderLauncherNow();
  animateLauncher(before);
}

// Positions des cases de la page affichée, pour animer le prochain dessin.
let lastLauncherPage = null;
function launcherSnapshot() {
  const grid = document.querySelector("#view-launcher .launch-grid");
  if (!grid || lastLauncherPage !== launcherPage || matchMedia("(prefers-reduced-motion: reduce)").matches) return null;
  const m = new Map();
  for (const c of grid.querySelectorAll(":scope > [data-id]")) m.set(c.dataset.id, c.getBoundingClientRect());
  return m;
}
// Les cases déplacées glissent depuis leur ancienne place (FLIP), les
// nouvelles apparaissent en douceur, celles qui changent de taille aussi.
function animateLauncher(before) {
  lastLauncherPage = launcherPage;
  const grid = document.querySelector("#view-launcher .launch-grid");
  if (!before || !grid) return;
  for (const c of grid.querySelectorAll(":scope > [data-id]")) {
    const a = before.get(c.dataset.id), b = c.getBoundingClientRect();
    if (!a) { c.animate([{ opacity: 0, transform: "scale(.92)" }, { opacity: 1, transform: "none" }], { duration: 200, easing: "cubic-bezier(.2,0,0,1)" }); continue; }
    const dx = a.left - b.left, dy = a.top - b.top, sx = a.width / b.width, sy = a.height / b.height;
    if (Math.abs(dx) < 1 && Math.abs(dy) < 1 && Math.abs(sx - 1) < .01 && Math.abs(sy - 1) < .01) continue;
    c.animate([{ transformOrigin: "0 0", transform: `translate(${dx}px, ${dy}px) scale(${sx}, ${sy})` }, { transformOrigin: "0 0", transform: "none" }],
      { duration: 220, easing: "cubic-bezier(.2,0,0,1)" });
  }
}

// Retour sur l'Accueil : si rien n'a changé, la page déjà dessinée est
// gardée telle quelle (pas de widgets reconstruits, pas de saccade).
let lastLauncherKey = "";
function launcherKey() {
  try { return JSON.stringify([S.data.config.launcherPages, S.data.shortcuts, launcherPage, launcherEdit, launcherGroup, moduleOn("widgets")]); } catch (_) { return String(Math.random()); }
}
function renderLauncherNow() {
  renderLauncherDom();
  lastLauncherKey = launcherKey();
}
function showLauncherTab() {
  const grid = document.querySelector("#view-launcher .launch-grid");
  if (grid && launcherKey() === lastLauncherKey) startWidgetTicks();
  else { renderLauncherNow(); lastLauncherPage = launcherPage; }
  refreshPages().then(() => {
    if (S.tab === "launcher" && launcherKey() !== lastLauncherKey) { renderLauncherNow(); lastLauncherPage = launcherPage; }
  });
}

function renderLauncherDom() {
  const view = $("#view-launcher");
  const all = S.data.shortcuts;
  const byId = new Map(all.map((s) => [s.id, s]));
  const pg = pages();
  if (launcherPage !== ALL_PAGE && !pg.some((p) => p.id === launcherPage)) launcherPage = pg[0]?.id || ALL_PAGE;
  const page = pg.find((p) => p.id === launcherPage);

  const search = h("input", { type: "search", placeholder: "Rechercher un raccourci", "aria-label": "Rechercher dans tous les raccourcis" });
  const grid = h("div", { class: "launch-grid" + (launcherEdit ? " editing" : "") });
  const note = h("p", { class: "help launch-note", hidden: true });

  const draw = () => {
    const q = search.value.trim().toLowerCase(), full = q ? "" : pageFull(page);
    if (!full && window.WidgetBig) WidgetBig.unmount();
    note.hidden = !q;
    if (q) {
      // La recherche porte toujours sur tous les raccourcis.
      const found = all.filter((s) => s.name.toLowerCase().includes(q));
      note.textContent = found.length ? `${found.length} résultat${found.length > 1 ? "s" : ""} dans tous les raccourcis. Entrée lance le premier.` : "Aucun raccourci ne correspond.";
      grid.className = "launch-grid";
      grid.replaceChildren(...found.map((sc) => launchKey(sc)));
      return;
    }
    grid.className = "launch-grid" + (launcherEdit ? " editing" : "") + (page && page.cols ? " fixed" : "");
    // Colonnes choisies : jamais plus, mais moins si la fenêtre est trop étroite
    // pour des touches lisibles (92 px au moins) ; les widgets suivent.
    grid.style.gridTemplateColumns = page && page.cols ? `repeat(auto-fill, minmax(max(92px, calc((100% - ${page.cols - 1} * var(--gx, 16px)) / ${page.cols} - 0.5px)), 1fr))` : "";
    if (full) {
      S.widgetTicks = [];
      const f = fullWidget(page, full);
      grid.style.gridTemplateColumns = "";
      grid.replaceChildren(f.slot); f.show();
    } else if (page) {
      S.widgetTicks = [];
      const wOn = moduleOn("widgets");
      const cells = page.items.map((id, i) => {
        const edit = launcherEdit ? { page, index: i } : null;
        if (id.startsWith("w:")) return wOn ? widgetCell(id, page, edit) : null;
        const sc = byId.get(id);
        return sc ? launchKey(sc, edit) : null;
      }).filter(Boolean);
      grid.replaceChildren(...cells);
      startWidgetTicks();
      watchScreens(grid);
      const items = cells;
      if (launcherEdit || !items.length) {
        grid.append(h("button", { class: "launch-add", onclick: () => pickForPage(page) },
          h("span", { class: "ico", "aria-hidden": "true" }, "\uE710"), items.length ? "Ajouter" : "Ajouter des raccourcis à cette page"));
      }
    } else {
      const list = all.filter((s) => !launcherGroup || (s.groups || []).includes(launcherGroup));
      grid.replaceChildren(...list.map((sc) => launchKey(sc)));
      if (!list.length) grid.append(h("div", { class: "launch-empty" }, mascot({ size: 52, mood: "sleep" }), h("p", {}, "Aucun raccourci pour l'instant."),
        h("button", { class: "btn primary", onclick: () => switchTab("gallery") }, "Ouvrir la galerie")));
    }
  };
  search.addEventListener("input", draw);
  search.addEventListener("keydown", (e) => {
    if (e.key === "Enter") { const first = grid.querySelector(".key.launch"); if (first) first.click(); }
    if (e.key === "Escape") { search.value = ""; draw(); }
  });

  // Onglets de pages
  const tabs = h("div", { class: "page-tabs", role: "tablist" },
    pg.map((p) => { const mob = p.where === "phone" || (p.where || "").startsWith("dev:"); return h("button", { role: "tab", "aria-selected": String(p.id === launcherPage), onclick: () => setPage(p.id), title: mob ? t("Page des appareils seulement") : null }, mob ? h("span", { class: "ico tab-phone", "aria-hidden": "true" }, "\uE8EA") : null, p.name, h("span", { class: "count" }, String(p.items.filter((id) => !id.startsWith("w:")).length))); }),
    h("button", { role: "tab", "aria-selected": String(launcherPage === ALL_PAGE), onclick: () => setPage(ALL_PAGE) }, "Tous", h("span", { class: "count" }, String(all.length))),
    h("button", { class: "page-new", title: "Nouvelle page", "aria-label": "Nouvelle page", onclick: () => newPageDialog(t("Page") + " " + (pg.length + 1), async (name, full) => {
      await refreshPages();
      const id = "p" + Date.now().toString(36);
      launcherPage = id; launcherEdit = true;
      await savePages([...pages(), { id, name, items: [], full }]);
    }) }, "\uE710"));

  // Outils de la page
  let tools = null;
  if (page) {
    tools = launcherEdit
      ? h("div", { class: "toolbar page-tools" },
          h("button", { class: "btn primary", onclick: () => { launcherEdit = false; renderLauncher(); } }, "Terminé"),
          h("button", { class: "btn", onclick: async () => {
            const name = prompt("Nom de la page :", page.name);
            if (!name || !name.trim()) return;
            await refreshPages();
            await savePages(pages().map((p) => (p.id === page.id ? { ...p, name: name.trim() } : p)));
          } }, "Renommer"),
          pg.length > 1 ? h("button", { class: "btn", title: "Placer cette page plus à gauche", onclick: async () => {
            await refreshPages();
            const l = [...pages()]; const i = l.findIndex((p) => p.id === page.id);
            if (i > 0) { [l[i - 1], l[i]] = [l[i], l[i - 1]]; await savePages(l); }
          } }, "Déplacer à gauche") : null,
          pg.length > 1 ? h("button", { class: "btn danger", onclick: async () => {
            if (!confirm(`Supprimer la page « ${page.name} » ? Les raccourcis eux-mêmes ne sont pas supprimés.`)) return;
            await refreshPages();
            launcherPage = "";
            await savePages(pages().filter((p) => p.id !== page.id));
          } }, "Supprimer la page") : null,
          moduleOn("widgets") && !pageFull(page) ? h("button", { class: "btn", onclick: () => addWidgetMenu(page) }, h("span", { class: "ico" }, "\uE710"), "Ajouter un widget") : null,
          h("button", { class: "btn", title: "Créer un fichier .declic avec cette page et ses raccourcis", onclick: () => exportPageUI(page) }, "Exporter la page"),
          h("span", { class: "help" }, pageFull(page) ? "Ce widget occupe toute la page. Ses touches et ses autres widgets sont gardés : ils reviennent avec « Touches et widgets »." : "Glisser les touches et les widgets pour les ranger (Échap annule, Alt + flèches au clavier), × pour les retirer de la page."),
          pageLayoutBar(page))
      : null;
  } else {
    const groups = [...new Set(all.flatMap((s) => s.groups || []))].sort((a, b) => a.localeCompare(b, "fr"));
    if (launcherGroup && !groups.includes(launcherGroup)) launcherGroup = "";
    tools = groups.length ? h("div", { class: "toolbar page-tools" },
      h("div", { class: "chips", role: "group", "aria-label": "Groupes" },
        [["", "Tous les groupes"], ...groups.map((g) => [g, g])].map(([v, l]) =>
          h("button", { "aria-pressed": String(launcherGroup === v), onclick: () => { launcherGroup = v; renderLauncher(); } }, l)))) : null;
  }

  // Barre de la console : recherche, pages, téléphone, modifier. Pas de
  // phrase d'explication : chaque commande a son infobulle.
  const pk = S.data.paletteKey;
  const home = pg[0];
  const editBtn = page && !launcherEdit ? h("button", { class: "btn",
    title: home && home.id === page.id ? "La page d'accueil. Les nouveaux raccourcis y arrivent tant qu'elle en a moins de 12." : "Ranger, ajouter des widgets, renommer la page",
    onclick: async () => { await refreshPages(); launcherEdit = true; renderLauncher(); } }, h("span", { class: "ico", "aria-hidden": "true" }, "\uE70F"), "Modifier") : null;
  const bar = h("div", { class: "home-bar" },
    h("label", { class: "home-search", title: pk ? t("Depuis n'importe où : ") + prettyKey(pk) + t(" ouvre la recherche.") : null },
      h("span", { class: "ico", "aria-hidden": "true" }, "\uE721"), search, pk ? h("kbd", { "aria-hidden": "true" }, prettyKey(pk)) : null),
    tabs, h("span", { class: "grow" }),
    moduleOn("phone") ? phoneTools() : null, editBtn);
  view.replaceChildren(h("div", { class: "page launcher" }, h("div", { class: "page-inner wide" },
    h("h1", { class: "sr-only" }, "Accueil"), bar, tools, note, grid)));
  draw();
}

// Choisir les raccourcis d'une page (cases à cocher, dans l'ordre de la page).
async function pickForPage(page) {
  await refreshPages();
  page = pages().find((p) => p.id === page.id) || page;
  const chosen = new Set(page.items);
  const filter = h("input", { type: "search", placeholder: "Filtrer", "aria-label": "Filtrer les raccourcis" });
  const list = h("div", { class: "pick-list" });
  const drawList = () => {
    const q = filter.value.trim().toLowerCase();
    list.replaceChildren(...S.data.shortcuts.filter((s) => !q || s.name.toLowerCase().includes(q)).map((sc) => {
      const cb = h("input", { type: "checkbox", checked: chosen.has(sc.id), onchange: () => (cb.checked ? chosen.add(sc.id) : chosen.delete(sc.id)) });
      return h("label", { class: "pick-item" }, cb, h("span", { class: "pick-glyph", style: { "--c": sc.color } }, glyphEl(sc)), h("span", {}, sc.name));
    }));
  };
  filter.addEventListener("input", drawList);
  drawList();
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, `Raccourcis de « ${page.name} »`),
    filter, list,
    h("div", { class: "dlg-foot" },
      h("button", { class: "btn", onclick: closeDialog }, "Annuler"),
      h("button", { class: "btn primary", onclick: async () => {
        const kept = page.items.filter((id) => id.startsWith("w:") || chosen.has(id));
        const added = S.data.shortcuts.map((s) => s.id).filter((id) => chosen.has(id) && !kept.includes(id));
        closeDialog();
        await savePages(pages().map((p) => (p.id === page.id ? { ...p, items: [...kept, ...added] } : p)));
      } }, "Enregistrer"))));
  filter.focus();
}

async function toggleFavorite(sc) {
  await refreshPages();
  const pg = pages();
  if (!pg.length) return;
  const home = pg[0];
  const has = home.items.includes(sc.id);
  await savePages(pg.map((p, i) => (i === 0 ? { ...p, items: has ? p.items.filter((x) => x !== sc.id) : [...p.items, sc.id] } : p)));
  toast(has ? `Retiré de « ${home.name} ».` : `Ajouté à « ${home.name} ».`);
}

function launchKey(sc, edit) {
  const f = faceFor(sc);
  const key = h("button", { class: "key launch" + (sc.states ? " toggle" : ""), style: { "--c": f.color }, "data-id": sc.id, title: edit ? "Glisser pour déplacer" : "Lancer « " + sc.name + " »" },
    glyphEl(f), h("span", { class: "name" }, f.name), h("span", { class: "state", "aria-hidden": "true" }));
  const cell = h("div", { class: "launch-cell", "data-id": sc.id }, key);
  if (edit) {
    // Mode modification : glisser pour ranger, × pour retirer de la page.
    makeDraggable(cell, edit);
    key.addEventListener("click", (e) => e.preventDefault());
    cell.append(h("button", { class: "launch-remove", title: "Retirer de la page", "aria-label": "Retirer « " + sc.name + " » de la page", onclick: async () => {
      await savePages(pages().map((p) => (p.id === edit.page.id ? { ...p, items: p.items.filter((x) => x !== sc.id) } : p)));
    } }, "×"));
    return cell;
  }
  key.addEventListener("click", () => launch(sc, key));
  key.addEventListener("contextmenu", (e) => { e.preventDefault(); S.selected = sc.id; switchTab("shortcuts"); render(); });
  const home = pages()[0];
  const fav = home && home.items.includes(sc.id);
  cell.append(...[
    h("button", { class: "launch-edit", title: "Modifier", "aria-label": "Modifier « " + sc.name + " »", onclick: (e) => { e.stopPropagation(); S.selected = sc.id; switchTab("shortcuts"); render(); } }, "\uE70F"),
    home ? h("button", { class: "launch-fav" + (fav ? " on" : ""), title: fav ? `Retirer de « ${home.name} »` : `Ajouter à « ${home.name} »`, "aria-pressed": String(!!fav), onclick: (e) => { e.stopPropagation(); toggleFavorite(sc); } }, fav ? "★" : "☆") : null,
  ].filter(Boolean));
  return cell;
}

// Glisser une case (touche ou widget) à une autre place de la page : une
// copie suit la souris, les autres cases glissent vers leur nouvelle place,
// et la case se pose en douceur quand on lâche (comme sur le téléphone).
function makeDraggable(cell, edit) {
  cell.addEventListener("pointerdown", (e) => {
    if (e.button !== 0 || e.target.closest(".launch-remove, .wopts, .wscr, .wsize, .wresize, input, select, textarea")) return;
    startLauncherDrag(cell, edit, e);
  });
  cell.addEventListener("dragstart", (e) => e.preventDefault()); // pas de glisser natif (images, liens)
  cell.tabIndex = cell.tabIndex < 0 ? 0 : cell.tabIndex;
  // Au clavier : Alt + flèches déplace la case.
  cell.addEventListener("keydown", async (e) => {
    if (!e.altKey || !["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(e.key)) return;
    e.preventDefault();
    const items = [...edit.page.items];
    const i = items.indexOf(cell.dataset.id);
    const j = i + (e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 1);
    if (i < 0 || j < 0 || j >= items.length) return;
    [items[i], items[j]] = [items[j], items[i]];
    await savePages(pages().map((p) => (p.id === edit.page.id ? { ...p, items } : p)));
    document.querySelector(`#view-launcher .launch-grid > [data-id="${CSS.escape(cell.dataset.id)}"]`)?.focus();
  });
}

function startLauncherDrag(cell, edit, e) {
  const grid = cell.parentElement;
  const x0 = e.clientX, y0 = e.clientY;
  let ghost = null, raf = 0, px = x0, py = y0, last = null, offX = 0, offY = 0, scrollTimer = 0;
  const scroller = (() => { for (let el = grid.parentElement; el; el = el.parentElement) { const o = getComputedStyle(el).overflowY; if ((o === "auto" || o === "scroll") && el.scrollHeight > el.clientHeight) return el; } return document.scrollingElement; })();
  const begin = () => {
    const r = cell.getBoundingClientRect();
    offX = x0 - r.left; offY = y0 - r.top;
    ghost = cell.cloneNode(true);
    ghost.querySelectorAll(".launch-remove, .wopts, .wscr, .wsize, .wresize").forEach((x) => x.remove());
    ghost.classList.add("launch-ghost");
    ghost.style.width = r.width + "px"; ghost.style.height = r.height + "px";
    document.body.append(ghost);
    cell.classList.add("drag-slot");
    grid.classList.add("dragging-on");
  };
  const flip = (mutate) => {
    const kids = [...grid.children].filter((c) => c !== cell);
    const rects = new Map(kids.map((c) => [c, c.getBoundingClientRect()]));
    mutate();
    for (const c of kids) {
      const a = rects.get(c), b = c.getBoundingClientRect();
      const dx = a.left - b.left, dy = a.top - b.top;
      if (!dx && !dy) continue;
      c.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: "none" }], { duration: 180, easing: "cubic-bezier(.2,0,0,1)" });
    }
  };
  const frame = () => {
    raf = 0;
    if (!ghost) return;
    ghost.style.transform = `translate(${px - offX}px, ${py - offY}px) scale(1.03)`;
    const over = [...grid.children].find((c) => {
      if (c === cell || !c.dataset.id) return false;
      const r = c.getBoundingClientRect(), mx = r.width * 0.2, my = r.height * 0.2;
      return px > r.left + mx && px < r.right - mx && py > r.top + my && py < r.bottom - my;
    });
    if (over && over !== last) {
      last = over;
      const kids = [...grid.children], from = kids.indexOf(cell), to = kids.indexOf(over);
      flip(() => grid.insertBefore(cell, from < to ? over.nextSibling : over));
    } else if (!over) last = null;
  };
  const autoScroll = () => {
    clearInterval(scrollTimer);
    const r = scroller === document.scrollingElement ? { top: 0, bottom: innerHeight } : scroller.getBoundingClientRect();
    const edge = 60;
    const v = py < r.top + edge ? -(r.top + edge - py) / 3 : py > r.bottom - edge ? (py - (r.bottom - edge)) / 3 : 0;
    if (v) scrollTimer = setInterval(() => { scroller.scrollBy(0, v); if (!raf) raf = requestAnimationFrame(frame); }, 16);
  };
  const move = (ev) => {
    px = ev.clientX; py = ev.clientY;
    if (!ghost) { if (Math.hypot(px - x0, py - y0) < 5) return; begin(); }
    ev.preventDefault();
    if (!raf) raf = requestAnimationFrame(frame);
    autoScroll();
  };
  const finish = (cancel) => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
    window.removeEventListener("pointercancel", cancelUp);
    window.removeEventListener("keydown", esc, true);
    clearInterval(scrollTimer);
    if (raf) cancelAnimationFrame(raf);
    if (!ghost) return;
    if (cancel) { // Échap : tout revient à sa place
      const ids = edit.page.items;
      flip(() => { for (const id of ids) { const c = grid.querySelector(`:scope > [data-id="${CSS.escape(id)}"]`); if (c) grid.insertBefore(c, grid.querySelector(".launch-add")); } });
    }
    const r = cell.getBoundingClientRect();
    ghost.style.transition = "transform .16s cubic-bezier(.2,0,0,1)";
    ghost.style.transform = `translate(${r.left}px, ${r.top}px) scale(1)`;
    setTimeout(async () => {
      ghost.remove();
      cell.classList.remove("drag-slot");
      grid.classList.remove("dragging-on");
      const ids = [...grid.children].map((c) => c.dataset.id).filter(Boolean);
      if (!cancel && ids.join("|") !== edit.page.items.join("|")) {
        lastLauncherPage = null; // l'ordre affiché est déjà le bon : pas d'animation en plus
        await savePages(pages().map((p) => (p.id === edit.page.id ? { ...p, items: ids } : p)));
      }
    }, 170);
  };
  const up = () => finish(false);
  const cancelUp = () => finish(true);
  const esc = (ev) => { if (ev.key === "Escape") { ev.preventDefault(); ev.stopPropagation(); finish(true); } };
  window.addEventListener("pointermove", move, { passive: false });
  window.addEventListener("pointerup", up);
  window.addEventListener("pointercancel", cancelUp);
  window.addEventListener("keydown", esc, true);
}

async function launch(sc, key) {
  // Une touche encore en cours : un nouveau clic l'arrête (pas un double-clic).
  if (key.classList.contains("running")) {
    if (Date.now() - key.startedAt > 800) stopRun(sc.id);
    return;
  }
  key.startedAt = Date.now();
  key.classList.remove("ok", "fail");
  key.classList.add("pressed", "running");
  const title = key.title;
  const slow = setTimeout(() => { key.title = t("Cliquer à nouveau pour arrêter « {} »").replace("{}", sc.name); }, 800);
  setTimeout(() => key.classList.remove("pressed"), 140);
  let going = true;
  const jog = setTimeout(() => { if (window.MascotRoam) MascotRoam.event("busy", { el: key, running: () => going }); }, 900);
  try {
    const rep = await api("POST", `/api/shortcuts/${sc.id}/run`, { source: "lanceur" });
    going = false;
    if (!rep.cancelled) key.classList.add(rep.ok ? "ok" : "fail");
    if (window.MascotRoam && !rep.stopped) MascotRoam.event("run", { el: key, ok: rep.ok });
    if (!rep.ok) toast(`${sc.name} : ${rep.error}`, true);
    else if (rep.cancelled) toast(t("« {} » arrêté.").replace("{}", sc.name));
    else if (sc.states) { refreshFaces(); setTimeout(refreshFaces, 1200); }
    else if (rep.result && rep.result.trim()) toast(preview(rep.result.trim(), 240));
  } catch (e) { key.classList.add("fail"); toast(e.message, true); }
  going = false;
  clearTimeout(jog); clearTimeout(slow);
  key.title = title;
  key.classList.remove("running");
  setTimeout(() => key.classList.remove("ok", "fail"), 1600);
}

function preview(s, n) { s = s.replace(/\s+/g, " "); return s.length > n ? s.slice(0, n) + "…" : s; }

// ------------------------------------------------------------ import

async function importText(text) {
  let info;
  try { info = await api("POST", "/api/import/preview", { data: text }); }
  catch (e) { toast(e.message, true); return; }
  const items = info.items, missing = info.missing || [], plugs = info.plugins || [];
  const go = h("button", { class: "btn primary" }, info.page ? "Ajouter la page" : items.length > 1 ? `Ajouter les ${items.length} raccourcis` : "Ajouter le raccourci");
  const nTrig = items.reduce((n, it) => n + (it.triggers || 0), 0);
  const enable = h("input", { type: "checkbox" });
  go.addEventListener("click", async () => {
    go.disabled = true;
    try {
      const r = await api("POST", "/api/import", { data: text, enableTriggers: enable.checked });
      const added = r.added;
      S.data = await api("GET", "/api/state"); // pages et connexions ont pu changer aussi
      S.selected = added[0]?.id || S.selected;
      closeDialog();
      if (r.page) { setPage(r.page); switchTab("launcher"); } else switchTab("shortcuts");
      render();
      const toSet = plugs.filter((p) => !p.installed && !p.ready).map((p) => p.name);
      if (toSet.length) { switchTab("connections"); toast(t("Connexion à régler et à activer : ") + toSet.join(", ")); return; }
      toast((r.page ? `Page « ${info.page} » ajoutée.` : added.length > 1 ? `${added.length} raccourcis ajoutés.` : `« ${added[0].name} » ajouté.`) + (nTrig && !enable.checked ? " " + t("Automatisations en pause : « Activer » dans le raccourci.") : ""));
    } catch (e) { toast(e.message, true); go.disabled = false; }
  });
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, info.page ? "Importer une page" : "Importer des raccourcis"),
    info.page ? h("p", {}, h("strong", { translate: "no" }, info.page)) : null,
    h("p", { class: "help", style: { fontSize: "13.5px" } }, "À n'importer que des raccourcis venant d'une personne de confiance. Par sécurité, ils ne sont pas accessibles depuis le téléphone, et leurs automatisations restent en pause sauf si la case ci-dessous est cochée."),
    h("ul", { class: "import-list" }, items.map((it) => h("li", {},
      h("strong", {}, it.name),
      h("span", { class: "help" }, `${it.steps} étape${it.steps > 1 ? "s" : ""}${it.triggers ? `, ${it.triggers} automatisation${it.triggers > 1 ? "s" : ""}` : ""}`),
      it.risks.length ? h("span", { class: "risk" }, "Peut " + it.risks.join(", ") + ".") : null)),
      plugs.map((p) => h("li", {},
        h("strong", {}, "Connexion ", h("span", { translate: "no" }, p.name)),
        p.update ? h("span", { class: "help" }, "Déjà installée : sera mise à jour, réglages gardés.")
          : p.installed ? h("span", { class: "help" }, "Déjà installée : gardée telle quelle.")
          : [h("span", { class: "help" }, p.ready ? "Sera ajoutée et activée." : "Sera ajoutée, à régler ensuite dans la page Connexions."),
            h("span", { class: "risk" }, "Contacte uniquement : ", h("code", { translate: "no" }, p.host))]))),
    missing.length ? h("p", { class: "help warn" }, "Connexions absentes : ", h("strong", { translate: "no" }, missing.join(", ")), ". Leurs widgets seront retirés de la page. Pour les garder : annuler, installer la connexion, puis importer à nouveau.") : null,
    nTrig ? h("label", { class: "switch" }, enable, nTrig > 1 ? "Activer aussi leurs automatisations (sinon : en pause, à activer plus tard)" : "Activer aussi son automatisation (sinon : en pause, à activer plus tard)") : null,
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: closeDialog }, "Annuler"), go)));
}

function pickImportFile() {
  const input = h("input", { type: "file", accept: ".declic,application/json" });
  input.addEventListener("change", async () => {
    const f = input.files[0];
    if (f) importText(await f.text());
  });
  input.click();
}

async function checkPendingImport() {
  try {
    const r = await api("GET", "/api/import/pending");
    if (r.data) {
      await api("DELETE", "/api/import/pending");
      importText(r.data);
    }
  } catch (_) {}
}

// ------------------------------------------------------------ réglages avancés

// ------------------------------------------------------------ cartes des réglages

function selectionCard(cfg) {
  return h("div", { class: "card panel", id: "set-selection" },
    h("h2", {}, "Menu du texte sélectionné"),
    h("p", { class: "help" }, "Sélectionner du texte n'importe où, puis ce raccourci : un menu propose MAJUSCULES, nettoyer, traduire, chercher, envoyer au téléphone… Les transformations remplacent directement le texte sélectionné. Chaque raccourci peut aussi y figurer avec l'option « Dans le menu du texte sélectionné » (le texte arrive dans {{entrée}})."),
    h("div", { class: "toolbar" },
      h("span", { class: "help" }, "Raccourci clavier"),
      hotkeyInput(cfg.selectionKey === "none" ? "" : (cfg.selectionKey || S.data.selectionKey), true, async (v) => {
        if (await saveConfig({ selectionKey: v || "none" })) { S.data = await api("GET", "/api/state"); toast(v ? `Menu du texte sélectionné : ${prettyKey(v)}` : "Menu du texte sélectionné sans raccourci clavier."); }
      }),
      h("span", { class: "warn" }, S.data.hotkeyErrors?.selection || "")));
}

function resetCard() {
  return h("div", { class: "card panel", id: "set-reset" },
    h("h2", {}, "Repartir de zéro"),
    h("p", { class: "help" }, "Revoir l'assistant du premier lancement, ou remettre Declic comme neuf. Une sauvegarde est toujours faite avant (Documents › Declic - sauvegardes)."),
    h("div", { class: "toolbar" },
      h("button", { class: "btn", onclick: () => openOnboarding() }, "Revoir l'assistant de démarrage"),
      h("button", { class: "btn danger", onclick: openReset }, "Réinitialiser Declic…")));
}

function explorerCard() {
  return h("div", { class: "card panel", id: "set-explorer" },
    h("h2", {}, "Clic droit dans l'Explorateur"),
    h("p", { class: "help" }, "Un raccourci peut apparaître au clic droit sur certains fichiers (réglage « Clic droit sur » dans le raccourci). Windows 11 range ces entrées dans « Afficher plus d'options » ; le menu complet les montre tout de suite, comme sous Windows 10."),
    S.data.store ? null : toggle("Menu clic droit complet (style Windows 10)", !!S.data.classicMenu, async (v) => {
      if (!confirm("L'Explorateur va redémarrer quelques secondes (la barre des tâches disparaît puis revient). Continuer ?")) { renderSettings(); return; }
      try { const r = await api("POST", "/api/classic-menu", { on: v }); S.data.classicMenu = r.on; toast(r.on ? "Menu complet activé." : "Menu de Windows 11 rétabli."); }
      catch (e) { toast(e.message, true); }
    }));
}

function shareCard() {
  return h("div", { class: "card panel", id: "set-share" },
    h("h2", {}, "Partager et sauvegarder"),
    h("p", { class: "help" }, "Un fichier .declic contient des raccourcis à envoyer à quelqu'un ou à garder de côté. Double-clic sur un fichier .declic pour l'importer."),
    h("div", { class: "toolbar" },
      h("button", { class: "btn", onclick: async () => { try { await api("POST", "/api/export"); toast("Tous les raccourcis sont dans Téléchargements."); } catch (e) { toast(e.message, true); } } }, "Exporter tous mes raccourcis"),
      h("button", { class: "btn", onclick: pickImportFile }, "Importer un fichier .declic")));
}

function reportCard() {
  const note = h("textarea", { class: "prose", placeholder: "Ce qui s'est passé, ce qui était attendu… (facultatif)", style: { minHeight: "60px" } });
  return h("div", { class: "card panel", id: "set-report" },
    h("h2", {}, "Signaler un problème"),
    h("p", { class: "help" }, "Prépare un rapport (journal, réglages sans le jeton ni le sujet ntfy, liste des raccourcis) sur le bureau, à envoyer au développeur."),
    note,
    h("div", {}, h("button", { class: "btn", onclick: async () => {
      try { await api("POST", "/api/report", { note: note.value }); toast("Rapport créé sur le bureau."); note.value = ""; } catch (e) { toast(e.message, true); }
    } }, "Créer le rapport")));
}

// Retirer Declic de ce PC : ce qu'il a posé dans Windows part, sauvegarde
// faite, données à la corbeille seulement si demandé ; Declic se ferme.
function uninstallCard() {
  if (S.data.store) return null; // version Store : désinstallée par Windows
  return h("div", { class: "card panel", id: "set-uninstall" },
    h("h2", {}, "Retirer Declic de ce PC"),
    h("p", { class: "help" }, "Retire tout ce que Declic a ajouté à Windows, puis ferme Declic. Il ne reste plus qu'à supprimer le fichier Declic.exe."),
    h("div", {}, h("button", { class: "btn danger", onclick: openUninstall }, "Retirer Declic de ce PC…")));
}

function openUninstall() {
  const data = h("input", { type: "checkbox" });
  const go = h("button", { class: "btn danger" }, "Retirer et fermer Declic");
  go.addEventListener("click", async () => {
    go.disabled = true;
    try {
      await api("POST", "/api/uninstall-pc", { removeData: data.checked });
      openDialog(h("div", { class: "dlg" },
        h("h2", {}, "Declic se ferme"),
        h("p", { class: "help" }, "Son dossier s'ouvre : supprimer le fichier Declic.exe pour terminer. Sauvegarde dans Documents › Declic - sauvegardes.")));
    } catch (e) { toast(e.message, true); go.disabled = false; }
  });
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, "Retirer Declic de ce PC ?"),
    h("ul", { class: "help", style: { margin: 0, paddingLeft: "18px", display: "grid", gap: "4px" } },
      h("li", {}, "Retirés : démarrage avec Windows, entrée du menu Démarrer, « Envoyer vers », menus clic droit, icônes des raccourcis."),
      h("li", {}, "Une sauvegarde est créée d'abord dans Documents › Declic - sauvegardes."),
      h("li", {}, "Les fichiers reçus du téléphone restent où ils sont."),
      h("li", {}, "Declic se ferme ensuite ; le relancer remet tout en place.")),
    h("label", { class: "switch" }, data, "Mettre aussi les réglages et les raccourcis à la corbeille"),
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: closeDialog }, "Annuler"), go)));
}

// Réinitialisation : sauvegarde, nettoyage de ce que Declic a posé dans Windows, assistant.
function openReset() {
  const keep = h("input", { type: "checkbox" });
  const go = h("button", { class: "btn danger" }, "Réinitialiser");
  go.addEventListener("click", async () => {
    go.disabled = true;
    try {
      const r = await api("POST", "/api/reset", { keepShortcuts: keep.checked });
      closeDialog();
      S.data = await api("GET", "/api/state");
      S.selected = S.data.shortcuts[0]?.id || null;
      render();
      toast("Declic est reparti de zéro. Sauvegarde dans Documents › Declic - sauvegardes.");
      openOnboarding();
    } catch (e) { toast(e.message, true); go.disabled = false; }
  });
  openDialog(h("div", { class: "dlg" },
    h("h2", {}, "Réinitialiser Declic ?"),
    h("ul", { class: "help", style: { margin: 0, paddingLeft: "18px", display: "grid", gap: "4px" } },
      h("li", {}, "Une sauvegarde est créée d'abord dans Documents › Declic - sauvegardes."),
      h("li", {}, "Réglages remis par défaut ; démarrage avec Windows, « Envoyer vers » et menus clic droit retirés."),
      h("li", {}, "Le téléphone devra être relié de nouveau (nouveau QR code) : l'ancienne adresse ne marchera plus."),
      h("li", {}, "L'historique du presse-papier et les envois au téléphone sont effacés.")),
    h("label", { class: "switch" }, keep, "Garder mes raccourcis"),
    h("div", { class: "dlg-foot" }, h("button", { class: "btn", onclick: closeDialog }, "Annuler"), go)));
}

// ------------------------------------------------------------ mises à jour en un clic

function updateCard() {
  const state = h("p", { class: "help" }, `Version installée : ${S.data.version}`);
  const notes = h("p", { class: "help", style: { whiteSpace: "pre-wrap" }, hidden: true });
  const install = h("button", { class: "btn primary", hidden: true });
  const check = h("button", { class: "btn" }, "Vérifier les mises à jour");
  let info = null;
  check.addEventListener("click", async () => {
    check.disabled = true; state.textContent = "Recherche…";
    try {
      info = await api("GET", "/api/update");
      if (!info.available) { state.textContent = `Declic ${S.data.version} est à jour.`; install.hidden = true; notes.hidden = true; }
      else {
        state.textContent = `Version ${info.version} disponible (installée : ${S.data.version}).`;
        notes.textContent = info.notes || ""; notes.hidden = !info.notes;
        install.textContent = info.oneClick ? `Installer la version ${info.version}` : "Ouvrir la page de téléchargement";
        install.hidden = false;
      }
    } catch (err) { state.textContent = err.message; }
    check.disabled = false;
  });
  install.addEventListener("click", async () => {
    if (!info) return;
    if (!info.oneClick) { api("POST", "/api/open-url", { url: info.url }); return; }
    install.disabled = check.disabled = true;
    state.textContent = "Téléchargement et vérification… Declic redémarre tout seul ensuite (quelques secondes).";
    try {
      await api("POST", "/api/update/install");
      state.textContent = `Version ${info.version} installée : redémarrage…`;
    } catch (err) { state.textContent = err.message; install.disabled = check.disabled = false; }
  });
  return h("div", { class: "card panel" },
    h("h2", {}, "Mises à jour"),
    h("p", { class: "help" }, "Declic vérifie de lui-même, discrètement, et prévient quand une nouvelle version sort. L'installation se fait en un clic : raccourcis et réglages sont conservés."),
    h("div", { class: "toolbar" }, check, install),
    state, notes,
    h("label", { class: "switch" }, h("input", { type: "checkbox", checked: !!S.data.config.betaUpdates, onchange: (e) => saveConfig({ betaUpdates: e.target.checked }) }), h("span", {}, "Recevoir aussi les versions bêta (nouveautés en avant-première, parfois moins stables)")));
}

// ------------------------------------------------------------ recherche (réglages)

function launcherCard(cfg) {
  const status = h("p", { class: "help" }, "");
  const drivesBox = h("div", { class: "drives" });
  const lines = (v) => v.split(/\r?\n/).map((x) => x.trim()).filter(Boolean);
  const folders = h("textarea", { class: "prose", style: { minHeight: "56px" }, spellcheck: "false", translate: "no", placeholder: "D:\\Photos" });
  folders.value = (cfg.launcherFolders || []).join("\n");
  const exclude = h("textarea", { class: "prose", style: { minHeight: "56px" }, spellcheck: "false", translate: "no", placeholder: "D:\\Jeux" });
  exclude.value = (cfg.launcherExclude || []).join("\n");
  let drives = [...(cfg.launcherDrives || [])];
  const gb = (n) => (n >= 1000 ? (n / 1000).toFixed(1).replace(".", ",") + " To" : Math.round(n) + " Go");
  const KIND = { fixed: "Disque", removable: "Amovible", network: "Réseau" };
  const refresh = async () => {
    try {
      const st = await api("GET", "/api/launcher/status");
      const f = st.files || {};
      const counts = f.counts || {};
      // Les disques du PC, à cocher.
      drivesBox.replaceChildren(...(st.drives || []).map((d) => {
        const on = drives.some((x) => x.toLowerCase() === d.root.toLowerCase());
        const n = counts[d.root];
        const label = `${d.root.replace(/\\$/, "")} ${d.label ? "« " + d.label + " »" : ""}`.trim();
        const meta = [t(KIND[d.kind] || "Disque"), d.gb ? gb(d.gb) : "", on && n !== undefined ? `${n} éléments` : ""].filter(Boolean).join(" · ");
        return toggle(`${label} — ${meta}`, on, async (v) => {
          drives = drives.filter((x) => x.toLowerCase() !== d.root.toLowerCase());
          if (v) drives.push(d.root);
          if (await saveConfig({ launcherDrives: drives })) { toast(v ? "Disque ajouté : indexation en cours." : "Disque retiré de la recherche."); setTimeout(refresh, 2500); }
        });
      }));
      if (!(st.drives || []).length) drivesBox.replaceChildren(h("p", { class: "help" }, "Aucun autre disque détecté."));
      if (cfg.launcherNoFiles) status.textContent = "Recherche de fichiers coupée.";
      else if (!f.built) status.textContent = "Indexation en cours…";
      else {
        const parts = [`${f.count || 0} fichiers et dossiers indexés, ${st.apps || 0} applis.`];
        if (f.partial) parts.push("Limite atteinte : choisir moins de dossiers.");
        if (f.building) parts.push("Mise à jour en cours…");
        status.textContent = parts.map((x) => (window.t ? t(x) : x)).join(" ");
      }
    } catch (_) {}
  };
  refresh();
  const saveLists = async () => {
    if (await saveConfig({ launcherFolders: lines(folders.value), launcherExclude: lines(exclude.value) })) { toast("Dossiers enregistrés : nouvelle indexation."); setTimeout(refresh, 2500); }
  };
  const browse = (area) => async () => {
    try {
      const r = await api("POST", "/api/launcher/pickfolder");
      if (r.path) { area.value = [...lines(area.value), r.path].join("\n"); await saveLists(); }
    } catch (e) { toast(e.message, true); }
  };
  return [
    h("div", { class: "card panel", id: "set-search-open" },
      h("h2", {}, "Ouvrir la recherche"),
      h("div", { class: "toolbar" },
        h("span", { class: "help" }, "Raccourci clavier"),
        hotkeyInput(cfg.paletteKey === "none" ? "" : (cfg.paletteKey || S.data.paletteKey), true, async (v) => {
          if (await saveConfig({ paletteKey: v || "none" })) { S.data = await api("GET", "/api/state"); toast(v ? `Recherche : ${prettyKey(v)}` : "Recherche sans raccourci clavier."); renderSearchTab(); }
        }),
        h("span", { class: "warn" }, S.data.hotkeyErrors?.palette || "")),
      toggle("Ouvrir la recherche avec la touche Windows (seule)", !!cfg.launcherWinKey, (v) => saveConfig({ launcherWinKey: v })),
      h("p", { class: "help" }, "Appuyer puis relâcher la touche Windows : la recherche s'ouvre à la place du menu Démarrer. Les combinaisons (Win+E, Win+D, Win+Maj+S…) marchent comme avant, et Ctrl+Échap ouvre toujours le menu Démarrer. Le même raccourci referme la recherche."),
      toggle("Applis récentes en haut de la recherche", !cfg.launcherNoRecents, (v) => saveConfig({ launcherNoRecents: !v })),
      h("p", { class: "help" }, "Les applis et raccourcis les plus probables là, maintenant : ce qui sert depuis l'appli où l'on travaille, à cette heure-ci, puis le plus récent. Les résultats tapés sont classés de la même façon. Tout reste sur ce PC. Un clic, Alt+1 à 9, ou ↑ depuis la première ligne de touches puis ← → et Entrée."),
      toggle("Garder la recherche éveillée en permanence", !!cfg.launcherKeepAwake, (v) => saveConfig({ launcherKeepAwake: v })),
      h("p", { class: "help" }, "Par défaut, la recherche cachée depuis une minute s'endort : elle rend sa mémoire à Windows et se réveille à l'ouverture. À cocher seulement si elle tarde à s'afficher sur ce PC.")),
    h("div", { class: "card panel", id: "set-search-keys" },
      h("h2", {}, "Raccourcis dans la recherche"),
      h("div", { class: "help keygrid" },
        h("kbd", {}, "Entrée"), h("span", {}, "ouvrir"),
        h("kbd", {}, "Ctrl+Entrée"), h("span", {}, "ouvrir l'emplacement du fichier"),
        h("kbd", {}, "Ctrl+Maj+Entrée"), h("span", {}, "exécuter en tant qu'administrateur"),
        h("kbd", {}, "Tab ou →"), h("span", {}, "toutes les actions (copier le chemin, envoyer au téléphone, raccourcis Declic du clic droit…)"),
        h("kbd", {}, "Clic droit"), h("span", {}, "le menu clic droit de Windows"),
        h("kbd", {}, "f mot"), h("span", {}, "seulement les fichiers"),
        h("kbd", {}, "cb mot"), h("span", {}, "l'historique du presse-papier"),
        h("kbd", {}, "yt, w, maps, tr, gh"), h("span", {}, "YouTube, Wikipédia, Google Maps, Traduction, GitHub"),
        h("kbd", {}, "= 12*3"), h("span", {}, "un calcul"),
        h("kbd", {}, "12 km en miles"), h("span", {}, "une conversion (longueurs, poids, volumes, surfaces, données…)"),
        h("kbd", {}, "45 usd"), h("span", {}, "une devise, au taux du jour de la Banque centrale européenne"),
        h("kbd", {}, "1h30 + 45 min"), h("span", {}, "des durées, « 15 % de 80 », « dans 45 jours »"),
        h("kbd", {}, "minuteur 12 pâtes"), h("span", {}, "un minuteur de 12 minutes ; « rappel 18h30 appeler » pour une heure précise"),
        h("kbd", {}, "note acheter du pain"), h("span", {}, "le raccourci « Note rapide » avec ce texte, sans que la question soit posée"),
        h("kbd", {}, "emoji cœur"), h("span", {}, "un emoji, collé dans l'appli (« :cœur » aussi)"),
        h("kbd", {}, "Tab"), h("span", {}, "sans rien taper : page suivante des raccourcis"))),
    webKeywordsCard(cfg),
    extensionsCard(),
    h("div", { class: "card panel", id: "set-search-files" },
      h("h2", {}, "Recherche de fichiers"),
      toggle("Chercher aussi dans mes fichiers", !cfg.launcherNoFiles, async (v) => { if (await saveConfig({ launcherNoFiles: !v })) { cfg.launcherNoFiles = !v; setTimeout(refresh, 1500); } }),
      h("p", { class: "help" }, "Declic garde en mémoire la liste des noms de fichiers (jamais leur contenu, et rien n'est envoyé) du Bureau, des Documents, Téléchargements, Images, Vidéos, Musique et OneDrive. Les dossiers techniques (Windows, Program Files, AppData, node_modules, .git…) sont ignorés."),
      status,
      h("h3", {}, "Disques entiers"),
      h("p", { class: "help" }, "Cocher un disque pour chercher dans tous ses fichiers (D:, disque externe, clé USB…). Un gros disque peut prendre une minute à indexer la première fois."),
      drivesBox,
      h("h3", {}, "Autres dossiers à inclure"),
      folders,
      h("div", { class: "toolbar" }, h("button", { class: "btn", onclick: browse(folders) }, "Parcourir…")),
      h("h3", {}, "Dossiers à exclure"),
      exclude,
      h("div", { class: "toolbar" },
        h("button", { class: "btn", onclick: browse(exclude) }, "Parcourir…"),
        h("button", { class: "btn", onclick: saveLists }, "Enregistrer les dossiers"),
        h("button", { class: "btn", onclick: async () => { await api("POST", "/api/launcher/reindex"); toast("Indexation relancée."); setTimeout(refresh, 2500); } }, "Réindexer maintenant"))),
  ];
}

// Mots-clés web personnels : « lbc perceuse » cherche sur le site choisi.
const WEB_KEYWORD_IDEAS = [
  { key: "lbc", name: "Leboncoin", url: "https://www.leboncoin.fr/recherche?text={q}" },
  { key: "az", name: "Amazon", url: "https://www.amazon.fr/s?k={q}" },
  { key: "ddg", name: "DuckDuckGo", url: "https://duckduckgo.com/?q={q}" },
  { key: "r", name: "Reddit", url: "https://www.reddit.com/search/?q={q}" },
  { key: "steam", name: "Steam", url: "https://store.steampowered.com/search/?term={q}" },
  { key: "marmiton", name: "Marmiton", url: "https://www.marmiton.org/recettes/recherche.aspx?aqt={q}" },
];

function webKeywordsCard(cfg) {
  let list = (cfg.webKeywords || []).map((k) => ({ ...k }));
  const rows = h("div", { class: "abbrevs" });
  const ideas = h("div", { class: "chips" });
  let timer;
  const save = () => {
    clearTimeout(timer);
    timer = setTimeout(() => saveConfig({ webKeywords: list.filter((k) => k.key && k.url) }), 600);
  };
  const add = (k) => { list.push({ ...k }); draw(); if (k.url) save(); else rows.querySelector(".webkey:last-child input")?.focus(); };
  const draw = () => {
    rows.replaceChildren(...list.map((k, i) => {
      const field = (key, label, placeholder, cls) => h("input", { type: "text", class: cls || "", value: k[key] || "", placeholder, "aria-label": label, spellcheck: "false",
        oninput: (e) => { k[key] = e.target.value.trim(); save(); } });
      return h("div", { class: "webkey" }, field("key", "Mot-clé", "lbc", "webkey-key"), field("name", "Nom du site", "Leboncoin", "webkey-name"),
        field("url", "Adresse de recherche", "https://www.leboncoin.fr/recherche?text={q}", "webkey-url"),
        h("button", { class: "icon-btn danger", title: "Supprimer", "aria-label": "Supprimer le mot-clé", onclick: () => { list.splice(i, 1); draw(); save(); } }, "\uE74D"));
    }));
    const have = new Set(list.map((k) => k.key));
    ideas.replaceChildren(...WEB_KEYWORD_IDEAS.filter((k) => !have.has(k.key)).map((k) =>
      h("button", { translate: "no", title: k.url, onclick: () => add(k) }, `${k.key} · ${k.name}`)));
  };
  draw();
  return h("div", { class: "card panel", id: "set-search-web" },
    h("h2", {}, "Mots-clés de recherche"),
    h("p", { class: "help" }, "Un mot-clé puis un texte : la recherche s'ouvre directement sur le site. Pour ajouter un site, y chercher un mot, copier l'adresse obtenue et remplacer ce mot par {q}."),
    rows,
    h("div", { class: "toolbar" }, h("button", { class: "btn", onclick: () => add({ key: "", name: "", url: "" }) }, "Ajouter un mot-clé")),
    ideas);
}

// Mots-clés apportés par les connexions (« ia une question »).
function extensionsCard() {
  const list = h("div", { class: "help keygrid" });
  const card = h("div", { class: "card panel", id: "set-search-ext" },
    h("h2", {}, "Extensions de la recherche"),
    h("p", { class: "help" }, "Des connexions ajoutent un mot-clé à la recherche : « ia » puis une question, et la réponse s'affiche dans la recherche, prête à copier ou à coller."),
    list,
    h("div", { class: "toolbar" }, h("button", { class: "btn", onclick: () => switchTab("connections") }, "Gérer les connexions")));
  api("GET", "/api/launcher/extensions").then((xs) => {
    if (!xs || !xs.length) { list.replaceWith(h("p", { class: "help" }, "Aucune extension active. La connexion « Assistant IA » en apporte une.")); return; }
    list.replaceChildren(...xs.flatMap((x) => [h("kbd", { translate: "no" }, x.keyword + " …"), h("span", {}, x.name + " · " + x.pluginName)]));
  }).catch(() => {});
  return card;
}

// Mise en page d'une page : colonnes (PC, téléphone), disposition propre au téléphone.
function pageLayoutBar(page) {
  const update = async (patch) => { await refreshPages(); await savePages(pages().map((p) => (p.id === page.id ? { ...p, ...patch } : p))); };
  const colsSel = h("select", { "aria-label": "Colonnes sur le PC", onchange: (e) => update({ cols: parseInt(e.target.value, 10) || 0 }) },
    [[0, t("Auto")], 3, 4, 5, 6, 7, 8].map((v) => Array.isArray(v) ? h("option", { value: "0", selected: !page.cols }, v[1]) : h("option", { value: String(v), selected: page.cols === v }, String(v))));
  const phoneSel = h("select", { "aria-label": "Colonnes sur le téléphone", onchange: (e) => update({ phoneCols: parseInt(e.target.value, 10) || 0 }) },
    [[0, t("Auto")], 2, 3, 4].map((v) => Array.isArray(v) ? h("option", { value: "0", selected: !page.phoneCols }, v[1]) : h("option", { value: String(v), selected: page.phoneCols === v }, String(v))));
  const devs = (S.data.config.devices || []);
  const whereOpts = [["", "PC et appareils"], ["pc", "PC seulement"], ["phone", "Appareils seulement"],
    ...devs.map((d) => ["dev:" + d.id, t("Seulement sur") + " " + d.name])];
  if ((page.where || "").startsWith("dev:") && !whereOpts.some(([v]) => v === page.where)) whereOpts.push([page.where, "Un appareil oublié"]);
  const whereSel = h("select", { "aria-label": "Afficher la page sur", onchange: (e) => update({ where: e.target.value }) },
    whereOpts.map(([v, l]) => h("option", { value: v, selected: (page.where || "") === v, translate: v.startsWith("dev:") ? "no" : null }, l)));
  const full = pageFull(page);
  const fullSel = moduleOn("widgets") && FULL_WIDGETS().length ? h("select", { "aria-label": "Affichage de la page", onchange: (e) => update({ full: e.target.value }) },
    h("option", { value: "", selected: !full }, "Touches et widgets"),
    h("optgroup", { label: "Un seul widget, en plein" }, fullOptions(full))) : null;
  return h("div", { class: "page-layout" },
    fullSel ? h("label", { class: "inline-field" }, h("span", {}, "Affichage"), fullSel) : null,
    full === "media" ? h("label", { class: "inline-field", title: t("Pour une tablette posée sur le bureau : la musique qui reprend, ou un toucher, ramène le lecteur.") }, h("span", {}, "Horloge sans musique"),
      h("select", { "aria-label": "Horloge sans musique", onchange: (e) => update({ idle: Number(e.target.value) }) },
        IDLE_CHOICES.map((n) => h("option", { value: String(n), selected: (page.idle || 0) === n }, n ? t("Après") + " " + n + " min" : "Jamais")))) : null,
    full && WIDGETS[full].opts ? h("button", { class: "btn", onclick: () => widgetOptsDialog(page, "w:" + full) }, "Régler le widget") : null,
    moduleOn("phone") ? h("label", { class: "inline-field" }, h("span", {}, "Afficher sur"), whereSel) : null,
    full ? null : h("label", { class: "inline-field" }, h("span", {}, "Colonnes"), colsSel),
    moduleOn("phone") && !full ? h("label", { class: "inline-field" }, h("span", {}, "Sur les appareils"), phoneSel) : null,
    moduleOn("phone") && page.where !== "pc" ? pageAppsField(page, update) : null,
    moduleOn("phone") ? h("p", { class: "help" }, "Chaque téléphone ou tablette range ses pages à part (appui long sur une touche) : colonnes en portrait et en paysage, taille des widgets, pages à lui. Le PC ne bouge pas.") : null);
}

// Applis liées : quand l'une passe au premier plan, les téléphones affichent
// cette page (réglage « La page suit l'appli active » sur le téléphone).
function pageAppsField(page, update) {
  const id = "page-apps-" + page.id;
  const list = h("datalist", { id });
  const input = h("input", { type: "text", value: page.apps || "", list: id, placeholder: "obs64, photoshop, valorant…", spellcheck: "false", "aria-label": "Applis liées à la page",
    onchange: (e) => update({ apps: e.target.value }) });
  input.addEventListener("focus", async () => {
    if (list.childElementCount) return;
    const procs = await processList();
    list.replaceChildren(...procs.slice(0, 200).map((p) => h("option", { value: (typeof p === "string" ? p : p.name || "").replace(/\.exe$/i, "") })));
  }, { once: true });
  const mode = h("select", { "aria-label": "Quand afficher la page", onchange: (e) => update({ appsMode: e.target.value }) },
    [["", "sont au premier plan"], ["open", "sont ouvertes (même sur un autre écran)"]].map(([v, l]) => h("option", { value: v, selected: (page.appsMode || "") === v }, l)));
  return h("div", { class: "inline-field page-apps" }, h("span", {}, "Afficher sur le téléphone quand ces applis"), mode, input);
}
