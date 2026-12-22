// Dans la page, à côté du lecteur : lit ce qui joue et la suite, exécute les
// commandes de Declic. Aucun accès aux comptes, aux cookies ni au reste de la
// page ; rien ne part ailleurs que vers Declic, sur ce PC.
(() => {
  "use strict";
  if (window.__declicPage) return;
  window.__declicPage = true;
  const host = location.hostname, MAX = 60;
  const $ = (s) => document.querySelector(s);
  const str = (v) => (v == null ? "" : String(v)).slice(0, 300);
  const text = (o) => (!o ? "" : typeof o === "string" ? o : o.simpleText || o.content || (o.runs || []).map((r) => r.text).join(""));
  const ms = (t) => { const p = String(t || "").split(":").map(Number); return p.length > 1 && p.every((n) => n >= 0) ? p.reduce((a, b) => a * 60 + b, 0) * 1000 : 0; };

  // Un onglet caché voit ses minuteries ralenties : l'extension compte à sa place.
  let naps = 0;
  const nap = (t) => new Promise((r) => {
    const n = ++naps, f = (e) => { if (e.detail === String(n)) { document.removeEventListener("declic:napped", f); r(); } };
    document.addEventListener("declic:napped", f);
    document.dispatchEvent(new CustomEvent("declic:nap", { detail: n + ":" + t }));
  });

  // Lecteurs sans adaptateur : ce que la page annonce elle-même au système.
  // Ses réactions aux touches multimédias sont retenues pour « suivant ».
  const acts = {};
  const session = navigator.mediaSession;
  if (session) {
    const set = session.setActionHandler.bind(session);
    session.setActionHandler = (k, f) => { acts[k] = f; return set(k, f); };
  }
  const press = (k, more) => { const f = acts[k]; if (!f) return false; f({ action: k, ...more }); return true; };
  const covers = () => { const a = (session && session.metadata && session.metadata.artwork) || []; return a.map((x) => ({ u: x.src, n: parseInt(x.sizes, 10) || 0 })).sort((x, y) => y.n - x.n).map((x) => x.u); };

  // ------------------------------------------------------------- YouTube
  const ytThumb = (id) => ["maxresdefault", "hq720", "mqdefault"].map((n) => `https://i.ytimg.com/vi/${id}/${n}.jpg`);
  const youtube = () => {
    const music = host === "music.youtube.com";
    const player = () => $("#movie_player");
    let slow = 0, empty = 0;
    const list = () => {
      if (music) {
        const rows = [...document.querySelectorAll("ytmusic-player-queue #contents > ytmusic-player-queue-item, ytmusic-player-queue #contents > ytmusic-playlist-panel-video-wrapper-renderer #primary-renderer > ytmusic-player-queue-item")];
        return rows.map((r, i) => { const d = r.data || (r.__data && r.__data.data) || {}; return { id: d.videoId || "", title: text(d.title), artist: text(d.shortBylineText), ms: ms(text(d.lengthText)), at: i, on: !!d.selected || r.hasAttribute("selected"), el: r }; });
      }
      if (!new URLSearchParams(location.search).get("list")) return [];
      const p = document.querySelector("ytd-watch-flexy ytd-playlist-panel-renderer#playlist"), d = p && (p.data || (p.__data && p.__data.data));
      return ((d && d.contents) || []).map((c, i) => { const v = c.playlistPanelVideoRenderer; return v && { id: v.videoId, title: text(v.title), artist: text(v.shortBylineText || v.longBylineText), ms: ms(text(v.lengthText)), at: v.navigationEndpoint && v.navigationEndpoint.watchEndpoint ? v.navigationEndpoint.watchEndpoint.index || 0 : i, on: false, i }; }).filter(Boolean);
    };
    const loop = () => { const b = $("ytmusic-player-bar"); return { NONE: "off", ALL: "all", ONE: "one" }[b && b.getAttribute("repeat-mode")] || ""; };
    // La catégorie que YouTube donne à la vidéo : un clip est de la musique.
    let kind = ["", false];
    const clip = (id) => {
      if (music) return true;
      if (kind[0] === id) return kind[1];
      const r = player().getPlayerResponse && player().getPlayerResponse(), f = r && r.microformat && r.microformat.playerMicroformatRenderer;
      if (!f || !r.videoDetails || r.videoDetails.videoId !== id) return false; // pas encore là
      kind = [id, f.category === "Music"];
      return kind[1];
    };
    // Sans playlist : la vidéo que YouTube lancera toute seule ensuite.
    const after = () => {
      const f = $("ytd-watch-flexy"), auto = $(".ytp-autonav-toggle-button");
      if (music || !f || !auto || auto.getAttribute("aria-checked") !== "true") return null;
      const r = f.data && f.data.playerOverlays && f.data.playerOverlays.playerOverlayRenderer;
      const a = r && r.autoplay && r.autoplay.playerOverlayAutoplayRenderer;
      return a && a.videoId ? { id: a.videoId, title: text(a.videoTitle), artist: text(a.byline), ms: 0 } : null;
    };
    return {
      name: music ? "YouTube Music" : "YouTube",
      read() {
        const p = player();
        if (!p || !p.getVideoData || (!music && location.pathname !== "/watch")) return null;
        if (p.classList.contains("ad-showing")) return undefined; // publicité : rien ne change
        const v = p.getVideoData(), s = p.getPlayerState();
        const idle = !v || !v.video_id || !v.title;
        empty = idle ? empty + 1 : 0;
        slow = s < 0 ? slow + 1 : 0;
        if (idle ? empty < 5 : slow > 0 && slow < 5) return undefined; // la vidéo suivante se prépare
        if (idle) return null;
        const l = list();
        let cur = music ? l.findIndex((x) => x.on) : p.getPlaylistIndex && l.length ? l.findIndex((x) => x.at === p.getPlaylistIndex() && x.id === v.video_id) : -1;
        if (cur < 0) cur = l.findIndex((x) => x.id === v.video_id);
        let q = [];
        if (cur >= 0) q = l.slice(cur, cur + MAX).map((x, i) => ({ id: x.id + "@" + x.at, title: x.title, artist: x.artist, ms: x.ms, art: `https://i.ytimg.com/vi/${x.id}/mqdefault.jpg`, current: i === 0 }));
        else {
          // Vidéo hors de la playlist affichée, ou pas de playlist du tout.
          const n = l.length ? null : after(), rest = l.length ? l.slice(0, MAX - 1).map((x) => ({ ...x, id: x.id + "@" + x.at, v: x.id })) : n ? [{ ...n, id: n.id + "@-1", v: n.id }] : [];
          if (rest.length) q = [{ id: v.video_id + "@-1", title: v.title, artist: v.author, ms: p.getDuration() * 1000, v: v.video_id, current: true }, ...rest].map((x) => ({ id: x.id, title: x.title, artist: x.artist, ms: x.ms, art: `https://i.ytimg.com/vi/${x.v}/mqdefault.jpg`, current: !!x.current }));
        }
        const live = !!v.isLive, art = music ? covers().map((u) => u.replace(/=w\d+-h\d+/, "=w720-h720")) : ytThumb(v.video_id);
        const d = session && session.metadata, who = d && d.title === v.title && d.artist; // « Luis Fonsi » plutôt que « LuisFonsiVEVO »
        return { title: v.title, artist: who || v.author, album: music && who ? d.album : "", art, playing: s === 1 || s === 3, pos: live ? 0 : p.getCurrentTime() * 1000, dur: live ? 0 : p.getDuration() * 1000, seek: !live, repeat: music ? loop() : "", queue: q, ops: ["play"], music: clip(v.video_id) };
      },
      async run(c) {
        const p = player();
        if (!p) return false;
        switch (c.op) {
          case "repeat": // un seul bouton, qui passe d'un réglage au suivant
            for (let n = 0; music && n < 3 && loop() !== c.mode; n++) {
              const b = $("ytmusic-player-bar .repeat button") || $("ytmusic-player-bar .repeat"), was = loop();
              if (!b) return false;
              b.click();
              for (let k = 0; k < 10 && loop() === was; k++) await nap(50);
            }
            return music && loop() === c.mode;
          case "playpause": [1, 3].includes(p.getPlayerState()) ? p.pauseVideo() : p.playVideo(); return true;
          case "next": { const b = $(music ? "ytmusic-player-bar .next-button" : ".ytp-next-button"); if (b) b.click(); else p.nextVideo(); return true; }
          case "prev": { const b = music && $("ytmusic-player-bar .previous-button"); if (b) b.click(); else if (new URLSearchParams(location.search).get("list")) p.previousVideo(); else p.seekTo(0, true); return true; }
          case "stop": p.pauseVideo(); return true;
          case "seek": p.seekTo(c.ms / 1000, true); return true;
          case "play": {
            const [id, at] = c.id.split("@"), l = list(), x = l.find((y) => y.id === id && String(y.at) === at) || l.find((y) => y.id === id);
            if (x && x.el) { const b = x.el.querySelector("ytmusic-play-button-renderer"); if (b) b.click(); return !!b; }
            if (x) {
              const a = [...document.querySelectorAll("ytd-playlist-panel-video-renderer a#wc-endpoint")].find((e) => { const u = new URL(e.href); return u.searchParams.get("v") === id && (Number(u.searchParams.get("index")) || 0) - 1 === x.at; });
              if (a) { a.click(); return true; }
              if (p.playVideoAt) { p.playVideoAt(x.at); return true; }
            }
            if (at === "-1") { const b = $(".ytp-next-button"); if (b) b.click(); return !!b; }
            return false;
          }
        }
        return false;
      },
    };
  };

  // -------------------------------------------------------------- Deezer
  const deezer = () => {
    const cover = (h, n) => (h ? `https://cdn-images.dzcdn.net/images/cover/${h}/${n}x${n}-000000-80-0-0.jpg` : "");
    const uid = (s, i) => (s.UID || s.SNG_ID) + "@" + i, D = () => window.dzPlayer;
    const find = (id) => { const l = D().getTrackList(), i = Number(id.split("@")[1]), k = id.split("@")[0], is = (s) => s && String(s.UID || s.SNG_ID) === k; return is(l[i]) ? i : l.findIndex(is); };
    return {
      name: "Deezer",
      read() {
        const d = D(), s = d && d.getCurrentSong && d.getCurrentSong();
        if (!s) return null;
        const i = d.getTrackListIndex(), l = d.getTrackList() || [], rep = d.getRepeat();
        const t = (x) => (x.SNG_TITLE || x.EPISODE_TITLE || x.LIVESTREAM_TITLE || "") + (x.VERSION ? " " + x.VERSION : ""), a = (x) => (x.ARTISTS && x.ARTISTS.length ? x.ARTISTS.map((y) => y.ART_NAME).join(", ") : x.ART_NAME || x.SHOW_NAME || "");
        return {
          title: t(s), artist: a(s), album: s.ALB_TITLE, art: [cover(s.ALB_PICTURE, 1000), cover(s.ALB_PICTURE, 500)], playing: !!d.isPlaying(), pos: d.getPosition() * 1000, dur: d.getDuration() * 1000,
          seek: d.control.canSeek ? !!d.control.canSeek() : true, shuffle: !!d.isShuffle(), repeat: ["off", "all", "one"][rep] || "off",
          queue: l.slice(i, i + MAX).map((x, n) => ({ id: uid(x, i + n), title: t(x), artist: a(x), ms: x.DURATION * 1000, art: cover(x.ALB_PICTURE, 120), current: n === 0 })), ops: ["play", "next", "remove"], music: true,
        };
      },
      run(c) {
        const d = D(), k = d.control;
        switch (c.op) {
          case "playpause": k.togglePause(); return true;
          case "stop": k.pause(); return true;
          case "next": k.nextSong(); return true;
          case "prev": k.prevSong(); return true;
          case "seek": k.seek(Math.min(0.999, c.ms / 1000 / (d.getDuration() || 1))); return true;
          case "shuffle": k.setShuffle(!!c.on); return true;
          case "repeat": k.setRepeat({ off: 0, all: 1, one: 2 }[c.mode]); return true;
        }
        const at = find(c.id), cur = d.getTrackListIndex();
        if (at < 0 || at === cur) return false;
        if (c.op === "play") { d.playTrackAtIndex(at); return true; }
        if (c.op === "remove") { d.removeTracks(at); return true; }
        if (c.op === "move") {
          const l = d.getTrackList(), numbered = l.every((x) => x.QUEUE_INDEX !== undefined) && !!d.orderTracksByQueueIndex;
          const o = l.map((x) => (numbered ? x.QUEUE_INDEX : x.SNG_ID));
          if (new Set(o).size !== o.length) return false; // deux fois le même morceau : l'ordre serait ambigu
          const [x] = o.splice(at, 1); o.splice(at < cur ? cur : cur + 1, 0, x);
          return (numbered ? d.orderTracksByQueueIndex(o) : d.orderTracks(o)) !== false;
        }
        return false;
      },
    };
  };

  // ------------------------------------------------------------- Spotify
  const spotify = () => {
    let api = null;
    // Le lecteur de la page vit dans son interface (React) : il est retrouvé
    // en remontant depuis la barre de lecture.
    const player = () => {
      if (api) return api;
      for (const s of ['[data-testid="now-playing-bar"]', '[data-testid="player-controls"]', "#main"]) {
        const e = $(s), k = e && Object.keys(e).find((x) => x.startsWith("__reactFiber"));
        for (let f = k && e[k], n = 0; f && n < 2000; f = f.return, n++) { const p = f.memoizedProps && f.memoizedProps.playerAPI; if (p && p.getState && p.skipToNext) return (api = p); }
      }
      return null;
    };
    const img = (l, big) => { const a = [...(l || [])].sort((x, y) => (y.width || 0) - (x.width || 0)), x = big ? a[0] : a.find((y) => y.width && y.width <= 100) || a[a.length - 1]; const u = x && x.url ? x.url : ""; return u.startsWith("spotify:image:") ? "https://i.scdn.co/image/" + u.slice(14) : u; };
    const who = (x) => (x.artists || []).map((a) => a.name).filter(Boolean).join(", ") || (x.show && x.show.name) || "";
    const key = (x) => (x.uid || "") + "|" + x.uri;
    const queue = () => { try { return player().getQueue() || {}; } catch (_) { return {}; } };
    const rest = () => { const q = queue(); return [...(q.queued || []), ...(q.nextUp || [])]; };
    const button = (t) => { const b = $(`[data-testid="control-button-${t}"]`); if (!b || b.disabled) return false; b.click(); return true; };
    return {
      name: "Spotify",
      read() {
        const p = player();
        let s = null;
        try { s = p && p.getState(); } catch (_) { api = null; }
        const x = s && s.item;
        if (!x || !x.name) return bare("Spotify", true);
        const run = !s.isPaused && !s.isBuffering, r = s.restrictions || {};
        const dur = (x.duration && x.duration.milliseconds) || s.duration || 0, pos = (s.positionAsOfTimestamp || 0) + (run ? (Date.now() - s.timestamp) * (s.speed || 1) : 0);
        const row = (y, cur) => ({ id: key(y), title: y.name, artist: who(y), ms: (y.duration && y.duration.milliseconds) || 0, art: img(y.images && y.images.length ? y.images : y.album && y.album.images), current: cur });
        return {
          title: x.name, artist: who(x), album: x.album && x.album.name, art: [...covers().slice(0, 1), img(x.images && x.images.length ? x.images : x.album && x.album.images, true)], playing: !s.isPaused, pos: Math.max(0, dur ? Math.min(pos, dur) : pos), dur,
          seek: r.canSeek !== false, shuffle: r.canToggleShuffle === false ? null : !!s.shuffle, repeat: ["off", "all", "one"][s.repeat] || "off",
          queue: [row(x, true), ...rest().filter((y) => y.name).slice(0, MAX - 1).map((y) => row(y))], ops: ["play", "next", "remove"], music: !x.show,
        };
      },
      async run(c) {
        const p = player();
        let s = null;
        try { s = p && p.getState(); } catch (_) {}
        if (!s) return { playpause: () => button("playpause"), next: () => button("skip-forward"), prev: () => button("skip-back") }[c.op]?.() || false;
        switch (c.op) {
          case "playpause": await (s.isPaused ? p.resume() : p.pause()); return true;
          case "stop": await p.pause(); return true;
          case "next": await p.skipToNext(); return true;
          case "prev": await p.skipToPrevious(); return true;
          case "seek": await p.seekTo(c.ms); return true;
          case "shuffle": await p.setShuffle(!!c.on); return true;
          case "repeat": await p.setRepeat({ off: 0, all: 1, one: 2 }[c.mode]); return true;
        }
        const l = rest(), i = l.findIndex((y) => key(y) === c.id), x = l[i];
        if (!x) return false;
        const one = [{ uri: x.uri, uid: x.uid || null }];
        if (c.op === "remove") { await p.removeFromQueue(one); return true; }
        // Spotify ne sait pas sauter à un morceau : il est placé juste après, et
        // la liste doit avoir suivi avant de passer (sinon un autre partirait).
        const first = () => { const y = rest()[0]; return !!y && (key(y) === c.id || y.uri === x.uri); };
        for (let k = 0; k < 2 && !first(); k++) {
          const y = rest()[0];
          await p.reorderQueue(one, { before: { uri: y.uri, uid: y.uid || null } });
          for (let n = 0; n < 20 && !first(); n++) await nap(75);
        }
        if (!first()) return false;
        if (c.op === "play") await p.skipToNext();
        return true;
      },
    };
  };

  // ------------------------------------------------------------ FlaviBot
  const flavibot = () => {
    let store = null;
    const S = () => {
      if (store) return store;
      const a = $("#__nuxt") && $("#__nuxt").__vue_app__, p = a && a.config.globalProperties.$pinia;
      store = (p && p._s && p._s.get("musicPlayer")) || null;
      if (store && store.$subscribe) store.$subscribe(() => soon(), { detached: true });
      return store;
    };
    const thumb = (t) => (!t || !t.thumbnailUrl ? "" : typeof t.thumbnailUrl === "string" ? t.thumbnailUrl : t.thumbnailUrl.large || t.thumbnailUrl.medium || t.thumbnailUrl.small || "");
    const key = (t, i) => (t.id ? "i" + t.id : "n" + i);
    const list = () => (S().player.queue.tracks || []).filter((t) => t && !t.remove);
    return {
      name: "FlaviBot",
      read() {
        const s = S(), p = s && s.player, q = p && p.queue, t = q && q.current;
        if (!t || !p.data) return null;
        const row = (x, i) => ({ id: key(x, i), title: x.title, artist: x.author, ms: x.stream ? 0 : Number(x.length) || 0, art: thumb(x) });
        return {
          title: t.title, artist: t.author, art: [thumb(t)], playing: !(p.player && p.player.paused), pos: t.stream ? 0 : Number(s.musicTime || q.currentTime) || 0, dur: t.stream ? 0 : Number(t.length) || 0,
          seek: !t.stream && s.hasDJPermission("Seek"), repeat: q.loopTrack ? "one" : q.loopQueue ? "all" : "off", queue: [{ ...row(t, -1), current: true }, ...list().slice(0, MAX - 1).map(row)],
          ops: [s.hasDJPermission("Skip") && "play", s.hasDJPermission("MoveSongs") && "next", s.hasDJPermission("RemoveSongs") && "remove"].filter(Boolean), music: true, away: true, volume: p.player ? Number(p.player.volume) : undefined,
        };
      },
      run(c) {
        const s = S(), q = s && s.player && s.player.queue;
        if (!q || !q.current) return false;
        const go = (a, right, v) => { if (right && !s.hasDJPermission(right)) return false; s.executeAction(a, v); return true; };
        switch (c.op) {
          case "playpause": return go("action_pause_resume", "PauseResume", { player: { paused: !s.player.player.paused } });
          case "stop": return s.player.player.paused || go("action_pause_resume", "PauseResume", { player: { paused: true } });
          case "next": return go("action_skip", "Skip");
          case "prev": return go("action_previous", "Skip");
          case "seek": return go("action_seek_time", "Seek", { newTime: Math.round(c.ms) });
          case "volume": return go("action_set_volume", "Volume", { volume: c.level });
          case "repeat": {
            if (!s.hasDJPermission("ToggleLoop")) return false;
            const m = q.loopTrack ? "one" : q.loopQueue ? "all" : "off";
            if (m === c.mode) return true;
            if (c.mode === "one") s.executeAction("action_loop_track", { queue: { loopTrack: true } });
            else if (m === "one") s.executeAction("action_loop_track", { queue: { loopTrack: false } });
            if (c.mode !== "one" && q.loopQueue !== (c.mode === "all")) s.executeAction("action_loop_queue", { queue: { loopQueue: c.mode === "all" } });
            return true;
          }
        }
        const l = list(), i = l.findIndex((x, n) => key(x, n) === c.id), t = l[i];
        if (!t) return false;
        if (c.op === "play") return t.id ? go("action_play_top", "Skip", { id: t.id }) : go("action_jump", "Skip", { position: i + 1 });
        if (c.op === "remove") return go("action_remove", "RemoveSongs", { position: i + 1, id: t.id });
        if (c.op === "move") return !!t.id && go("action_move_track", "MoveSongs", { id: t.id, newPosition: 1 });
        return false;
      },
    };
  };

  // -------------------------------------------------------- autres sites
  const media = () => { const l = [...document.querySelectorAll("audio, video")].filter((e) => e.currentSrc || e.srcObject); return l.find((e) => !e.paused && !e.muted) || l.sort((a, b) => (b.duration || 0) - (a.duration || 0))[0] || null; };
  const bare = (name, music) => {
    const d = session && session.metadata, e = media();
    if (!d || !d.title) return null;
    const dur = e && isFinite(e.duration) ? e.duration * 1000 : 0;
    return { title: d.title, artist: d.artist, album: d.album, art: covers(), playing: e ? !e.paused : session.playbackState === "playing", pos: e && dur ? e.currentTime * 1000 : 0, dur, seek: !!(dur || acts.seekto), queue: [], ops: [], music: music || !!d.album };
  };
  const other = () => ({
    name: host.replace(/^(www|music|open|play|app|listen)\./, ""),
    read: () => bare(),
    run(c) {
      const e = media();
      switch (c.op) {
        case "playpause": if (e) { e.paused ? press("play") || e.play() : press("pause") || e.pause(); return true; } return press(session.playbackState === "playing" ? "pause" : "play");
        case "stop": return press("pause") || (e ? (e.pause(), true) : false);
        case "next": return press("nexttrack");
        case "prev": return press("previoustrack");
        case "seek": if (press("seekto", { seekTime: c.ms / 1000 })) return true; if (!e) return false; e.currentTime = c.ms / 1000; return true;
      }
      return false;
    },
  });

  const site = host.endsWith("youtube.com") ? youtube() : host === "www.deezer.com" ? deezer() : host === "open.spotify.com" ? spotify() : host === "flavibot.xyz" ? flavibot() : other();

  // Un relevé par seconde ; il ne part que si quelque chose a changé (ou si
  // la position a sauté), et de temps en temps pour dire que l'onglet est là.
  let last = "", ref = null, sentAt = 0, queued = false;
  const tick = (force) => {
    let s;
    try { s = site.read(); } catch (_) { return; }
    if (s === undefined) return;
    if (s) {
      s = { app: site.name, title: str(s.title), artist: str(s.artist), album: str(s.album), art: (s.art || []).filter((u) => /^https:/.test(u)).slice(0, 4), playing: !!s.playing, pos: Math.round(s.pos || 0), dur: Math.round(s.dur || 0), seek: !!s.seek, shuffle: s.shuffle == null ? null : !!s.shuffle, repeat: s.repeat || "", music: !!s.music, away: !!s.away, volume: s.volume >= 0 ? Math.round(s.volume) : null, ops: s.ops || [],
        queue: (s.queue || []).map((x) => ({ id: str(x.id), title: str(x.title), artist: str(x.artist), ms: Math.round(x.ms || 0), art: /^https:/.test(x.art || "") ? x.art : "", current: !!x.current })) };
      if (!s.title) s = null;
    }
    const now = Date.now(), sig = JSON.stringify(s && { ...s, pos: 0 });
    const jump = s && ref && Math.abs(s.pos - (ref.pos + (ref.playing ? now - ref.at : 0))) > 1500;
    if (!force && sig === last && !jump && now - sentAt < 20000) return;
    if (!s && last === "null" && !force) return;
    last = sig; sentAt = now; ref = s && { pos: s.pos, playing: s.playing, at: now };
    document.dispatchEvent(new CustomEvent("declic:state", { detail: JSON.stringify(s) }));
  };
  const soon = () => { if (queued) return; queued = true; queueMicrotask(() => { queued = false; tick(); }); };
  document.addEventListener("declic:ask", () => tick(true));
  document.addEventListener("declic:run", async (e) => {
    let c, ok = false;
    try { c = JSON.parse(e.detail); ok = !!(await site.run(c)); } catch (_) {}
    document.dispatchEvent(new CustomEvent("declic:done", { detail: JSON.stringify({ n: c && c.n, ok }) }));
    for (const t of [0, 250, 600]) { await nap(t); tick(); }
  });
  for (const k of ["play", "pause", "seeked", "ended", "loadedmetadata"]) document.addEventListener(k, () => setTimeout(tick, 60), true);
  setInterval(tick, 1000);
})();
