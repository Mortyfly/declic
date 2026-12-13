# Écrans de Déclic recréés en HTML pour le site (styles : ui.css, vie : ui.js).
import html
e = html.escape

def g(n):
    return f'<svg class="g" aria-hidden="true"><use href="#g-{n}"/></svg>'

def gi(n):  # icônes des onglets de la télécommande
    return f'<svg class="g" aria-hidden="true"><use href="#i-{n}"/></svg>'

U = {
 "fr": {
  "pc": "MON-PC", "keys": "Raccourcis", "tabs": ["Accueil", "Stream", "Bureau", "Tous"],
  "perf": ["CPU", "GPU", "RAM", "SSD"], "song": ("Midnight Drive", "Neon Avenue"),
  "tiles": [("mic", "Micro", "#3ccf6e", "mic"), ("volume", "Monter le son", "#3ccf6e", "vol"), ("camera", "Capture", "#3d8bff", "cap"),
            ("lock", "Verrouiller", "#a19d96", "lock"), ("moon", "Mode sombre", "#a46cff", "moon"), ("music", "Spotify", "#3ccf6e", "music")],
  "tb": ["Accueil", "Raccourcis", "Partage", "Presse-papier", "Réglages"],
  "osd": {"mic0": "Micro coupé", "mic1": "Micro activé", "vol": "Volume : {v} %", "cap": "Capture enregistrée", "lock": "PC verrouillé", "moon": "Mode sombre activé", "moon0": "Mode clair", "music": "Spotify s'ouvre", "play": "Lecture", "pause": "Pause"},
  "side": [("Créer", ["Accueil", "Raccourcis", "Automatisations", "Galerie"]), ("Outils", ["Recherche", "Presse-papier", "Abréviations"]), ("Appareils", ["Téléphone", "Partage", "Connexions"])],
  "desk": "Accueil", "deskSub": "Touches du PC et du téléphone",
  "obs": ("REC", "DIRECT"), "scenes": ["Jeu", "Discussion", "Pause"], "obsL": "OBS · scène", "vol": "Volume du jeu",
  "stiles": [("mic", "Micro OBS", "#3ccf6e"), ("record", "Clip 30 s", "#ff4d4d"), ("send", "Lancer le live", "#ff6a13"), ("chat", "Chat Discord", "#5865f2"), ("headphone", "Casque", "#3d8bff"), ("star", "Soundboard", "#ffb020")],
  "ed": ("Concentration 25 min", "Exécuter", "Créer l'icône", "Dupliquer", "Étapes", "4 étapes"),
  "steps": [("delete", "Fermer une appli", "Discord, Spotify", "#3d8bff"), ("chat", "Notification", "C'est parti pour 25 minutes", "#ff4d6a"),
            ("recent", "Attendre", "25 minutes", "#a46cff"), ("music", "Lancer la musique", "Playlist Focus, volume 30 %", "#2fbf65")],
  "keys3": ["Ctrl", "Alt", "Espace"], "ph": "Rechercher une appli, un fichier, un calcul…", "q1": "capt",
  "res": [("search", "Capture → texte", "Raccourci Déclic", "#3d8bff"), ("camera", "Capture d'écran", "Raccourci Déclic", "#a46cff"), ("phone", "Capture vers le téléphone", "Raccourci Déclic", "#2fbf65"),
          ("view", "Outil Capture d'écran", "Application", "#0f9ad8"), ("globe", "Rechercher « capt » sur le web", "Web", "#6d6963")],
  "q2": "1250*12", "calc": ("15 000", "Entrée : copier le résultat"), "pf": [("Entrée", "lancer"), ("Tab", "actions"), ("Échap", "fermer")],
  "share": ("Partage", "Glisser ici pour envoyer au téléphone", "Envoyer", "Presse-papier"),
  "files": [("document", "facture_mars.pdf", "248 Ko · prêt", "#ff4d4d"), ("camera", "vacances_042.jpg", "3,1 Mo · reçu du téléphone", "#3d8bff")],
  "clips": [("Réunion déplacée à jeudi 14 h", "il y a 1 min"), ("https://exemple.fr/recette-tarte", "il y a 7 min")],
  "fly": [("document", "facture_mars.pdf", "PC → téléphone"), ("paste", "Code Wi-Fi : invites-2026", "téléphone → PC")], "now": "à l'instant",
  "con": [("Discord", "Micro, son, statut", "#5865f2", "chat"), ("OBS Studio", "Scènes, enregistrement", "#d8d8d8", "record"), ("Steam", "Lancer un jeu", "#3d9bff", "game"),
          ("Home Assistant", "Lumières, prises", "#18bcf2", "home"), ("Philips Hue", "Couleurs, scènes", "#ffb020", "lightbulb"), ("Voicemeeter", "Table de mixage", "#ff6a6a", "volume"),
          ("Elgato Key Light", "Éclairage", "#f1efe9", "brightness"), ("Webhooks", "Tout le reste", "#a46cff", "link")],
  "conSt": ("Activer", "Activée"),
  "auto": ("Quand", "Alors", "Journal"),
  "autos": [("headphone", "Casque branché", "music", "Lancer Spotify, volume 40 %"), ("game", "Un jeu s'ouvre", "moon", "Ne pas déranger, Discord en muet"), ("recent", "Tous les jours à 23:00", "lock", "Mode sombre, puis verrouiller")],
  "log": [("08:59", "Démarrage de Windows → Ouvrir l'agenda"), ("12:31", "Clé USB branchée → Sauvegarder Documents"), ("18:40", "Casque branché → Lancer Spotify")],
  "prof": [("L'essentiel", "Raccourcis, télécommande, recherche"), ("Jeu et stream", "OBS, Discord, soundboard"), ("Bureau et études", "Presse-papier, OCR, rangement"), ("Tout", "Tous les modules, sans compromis")],
  "mods": [("bolt", "Raccourcis"), ("phone", "Télécommande"), ("search", "Recherche"), ("record", "OBS"), ("chat", "Discord"), ("star", "Soundboard"), ("paste", "Presse-papier"), ("document", "OCR"), ("folder", "Rangement"), ("recent", "Automatisations")],
  "profMods": [[0, 1, 2], [0, 1, 3, 4, 5, 9], [0, 2, 6, 7, 8, 9], list(range(10))],
 },
 "en": {
  "pc": "MY-PC", "keys": "Shortcuts", "tabs": ["Home", "Stream", "Work", "All"],
  "perf": ["CPU", "GPU", "RAM", "SSD"], "song": ("Midnight Drive", "Neon Avenue"),
  "tiles": [("mic", "Mic", "#3ccf6e", "mic"), ("volume", "Volume up", "#3ccf6e", "vol"), ("camera", "Screenshot", "#3d8bff", "cap"),
            ("lock", "Lock PC", "#a19d96", "lock"), ("moon", "Dark mode", "#a46cff", "moon"), ("music", "Spotify", "#3ccf6e", "music")],
  "tb": ["Home", "Shortcuts", "Share", "Clipboard", "Settings"],
  "osd": {"mic0": "Mic muted", "mic1": "Mic on", "vol": "Volume: {v}%", "cap": "Screenshot saved", "lock": "PC locked", "moon": "Dark mode on", "moon0": "Light mode", "music": "Opening Spotify", "play": "Playing", "pause": "Paused"},
  "side": [("Create", ["Home", "Shortcuts", "Automations", "Gallery"]), ("Tools", ["Search", "Clipboard", "Text expander"]), ("Devices", ["Phone", "Share", "Connections"])],
  "desk": "Home", "deskSub": "Keys for the PC and the phone",
  "obs": ("REC", "LIVE"), "scenes": ["Game", "Just chatting", "Break"], "obsL": "OBS · scene", "vol": "Game volume",
  "stiles": [("mic", "OBS mic", "#3ccf6e"), ("record", "Clip 30 s", "#ff4d4d"), ("send", "Go live", "#ff6a13"), ("chat", "Discord chat", "#5865f2"), ("headphone", "Headset", "#3d8bff"), ("star", "Soundboard", "#ffb020")],
  "ed": ("Focus 25 min", "Run", "Desktop icon", "Duplicate", "Steps", "4 steps"),
  "steps": [("delete", "Close an app", "Discord, Spotify", "#3d8bff"), ("chat", "Notification", "Here we go, 25 minutes", "#ff4d6a"),
            ("recent", "Wait", "25 minutes", "#a46cff"), ("music", "Play music", "Focus playlist, volume 30%", "#2fbf65")],
  "keys3": ["Ctrl", "Alt", "Space"], "ph": "Search apps, files, maths…", "q1": "scre",
  "res": [("search", "Screenshot → text", "Déclic shortcut", "#3d8bff"), ("camera", "Screenshot", "Déclic shortcut", "#a46cff"), ("phone", "Screenshot to phone", "Déclic shortcut", "#2fbf65"),
          ("view", "Snipping Tool", "App", "#0f9ad8"), ("globe", "Search \"scre\" on the web", "Web", "#6d6963")],
  "q2": "1250*12", "calc": ("15,000", "Enter: copy the result"), "pf": [("Enter", "run"), ("Tab", "actions"), ("Esc", "close")],
  "share": ("Share", "Drop here to send to the phone", "Send", "Clipboard"),
  "files": [("document", "invoice_march.pdf", "248 KB · ready", "#ff4d4d"), ("camera", "holiday_042.jpg", "3.1 MB · from the phone", "#3d8bff")],
  "clips": [("Meeting moved to Thursday 2 pm", "1 min ago"), ("https://example.com/lemon-tart", "7 min ago")],
  "fly": [("document", "invoice_march.pdf", "PC → phone"), ("paste", "Wi-Fi code: guest-2026", "phone → PC")], "now": "just now",
  "con": [("Discord", "Mic, sound, status", "#5865f2", "chat"), ("OBS Studio", "Scenes, recording", "#d8d8d8", "record"), ("Steam", "Launch a game", "#3d9bff", "game"),
          ("Home Assistant", "Lights, plugs", "#18bcf2", "home"), ("Philips Hue", "Colours, scenes", "#ffb020", "lightbulb"), ("Voicemeeter", "Audio mixer", "#ff6a6a", "volume"),
          ("Elgato Key Light", "Lighting", "#f1efe9", "brightness"), ("Webhooks", "Everything else", "#a46cff", "link")],
  "conSt": ("Turn on", "On"),
  "auto": ("When", "Then", "Log"),
  "autos": [("headphone", "Headset plugged in", "music", "Play Spotify, volume 40%"), ("game", "A game opens", "moon", "Do not disturb, Discord muted"), ("recent", "Every day at 23:00", "lock", "Dark mode, then lock")],
  "log": [("08:59", "Windows startup → Open calendar"), ("12:31", "USB drive plugged in → Back up Documents"), ("18:40", "Headset plugged in → Play Spotify")],
  "prof": [("The essentials", "Shortcuts, remote, search"), ("Gaming & streaming", "OBS, Discord, soundboard"), ("Work & study", "Clipboard, OCR, tidy-up"), ("All", "Every module, no compromise")],
  "mods": [("bolt", "Shortcuts"), ("phone", "Remote"), ("search", "Search"), ("record", "OBS"), ("chat", "Discord"), ("star", "Soundboard"), ("paste", "Clipboard"), ("document", "OCR"), ("folder", "Tidy-up"), ("recent", "Automations")],
  "profMods": [[0, 1, 2], [0, 1, 3, 4, 5, 9], [0, 2, 6, 7, 8, 9], list(range(10))],
 },
}

def status():
    return ('<div class="ui-sb"><span>9:41</span><span><i><b style="height:5px"></b><b style="height:7px"></b><b style="height:9px"></b><b style="height:11px"></b></i>'
            '<i class="bat"></i></span></div>')

def tabbar(u, on=0):
    ic = ["tab-home", "tab-keys", "share", "tab-clip", "tab-setup"]
    return '<div class="ui-tb">' + "".join(f'<span class="{"on" if i == on else ""}">{gi(ic[i] + ("-on" if i == on and i in (0, 1, 3, 4) else ""))}{e(x)}</span>' for i, x in enumerate(u["tb"])) + "</div>"

def tile(icon, label, color, act=""):
    return f'<div class="ui-tile" style="--c:{color}" data-act="{act}" role="button" tabindex="0"><span class="ic">{g(icon)}</span><span class="led"></span><b>{e(label)}</b></div>'

def phone_home(u):
    tiles = "".join(tile(i, l, c, a) for i, l, c, a in u["tiles"])
    perf = "".join(f'<div><small>{x}</small><b data-perf>{v}</b><i style="--v:{v}%"></i></div>' for x, v in zip(u["perf"], (23, 41, 46, 39)))
    return f'''<div class="ui ui-phone u3d" data-phone>
  <div class="ui-scr"><div class="ui-isl"></div>{status()}
    <div class="ui-hd"><span class="t">{e(u["keys"])}</span><span class="ui-pc">{e(u["pc"])}</span><span class="ui-pw">{g("power")}</span></div>
    <div class="ui-tabs">{''.join(f'<span class="{"on" if i == 0 else ""}">{e(x)}</span>' for i, x in enumerate(u["tabs"]))}</div>
    <div class="ui-body">
      <div class="ui-w s3 ui-clock"><b data-clock>18:40</b><small data-date></small></div>
      <div class="ui-w s3 ui-perf">{perf}</div>
      <div class="ui-w s3 ui-np"><span class="art"></span><b>{e(u["song"][0])}</b><small>{e(u["song"][1])}</small>
        <div class="ui-bar"><i data-prog></i></div>
        <div class="ui-ctl">{g("play").replace('class="g"', 'class="g" style="transform:scaleX(-1)"')}<span class="pp" data-pp>{g("pause")}</span>{g("play")}</div></div>
      {tiles}
    </div>{tabbar(u, 1)}
  </div></div>'''

def phone_stream(u):
    tiles = "".join(tile(i, l, c) for i, l, c in u["stiles"])
    return f'''<div class="ui ui-phone u3d">
  <div class="ui-scr"><div class="ui-isl"></div>{status()}
    <div class="ui-hd"><span class="t">{e(u["keys"])}</span><span class="ui-pc">{e(u["pc"])}</span><span class="ui-pw">{g("power")}</span></div>
    <div class="ui-tabs">{''.join(f'<span class="{"on" if i == 1 else ""}">{e(x)}</span>' for i, x in enumerate(u["tabs"]))}</div>
    <div class="ui-body">
      <div class="ui-w s3"><div class="ui-wl"><span>{e(u["obsL"])}</span><span data-rec-time>00:42:18</span></div>
        <div class="ui-obs"><span class="rec">{e(u["obs"][0])}</span><span class="rec live">{e(u["obs"][1])}</span>
        <div class="ui-scn" data-scenes>{''.join(f'<span class="{"on" if i == 0 else ""}">{e(x)}</span>' for i, x in enumerate(u["scenes"]))}</div></div></div>
      <div class="ui-w s3"><div class="ui-wl"><span>{e(u["vol"])}</span></div><div class="ui-vol">{g("volume")}<span class="tr"><i data-vol></i></span><b data-volv>62</b></div></div>
      {tiles}
    </div>{tabbar(u, 1)}
  </div></div>'''

def win(title_logo, inner, side=None, cls=""):
    sd = ""
    if side:
        u, on = side
        sd = '<div class="ui-side">' + "".join(f'<small>{e(h)}</small>' + "".join(f'<span class="{"on" if x == on else ""}">{e(x)}</span>' for x in items) for h, items in u["side"]) + "</div>"
    title_logo = title_logo.replace("<svg ", '<svg class="logo" ', 1)
    return (f'<div class="ui ui-win u3d {cls}"><div class="ui-tt">{title_logo}<span>Déclic</span><span class="wb"><i>—</i><i>▢</i><i>✕</i></span></div>'
            f'<div class="ui-wc">{sd}<div class="ui-main">{inner}</div></div><div class="ui-osd" data-osd><span class="ic"></span><span class="tx"></span></div></div>')

def pc_desk(u, logo):
    tiles = "".join(tile(i, l, c, a) for i, l, c, a in u["tiles"][:4]) + "".join(tile(i, l, c) for i, l, c in u["stiles"][:4])
    inner = (f'<div class="ui-ed-h" style="margin-bottom:14px"><div><h4 style="margin:0 0 4px">{e(u["desk"])}</h4><small style="color:var(--u-mut)">{e(u["deskSub"])}</small></div></div>'
             f'<div class="ui-dg">{tiles}</div>')
    return win(logo, inner, (u, u["side"][0][1][0]), "hero-pc")

def editor(u, logo):
    ed = u["ed"]
    steps = "".join(f'<div class="ui-st" data-n="{n + 1}"><span class="si" style="--c:{c}">{g(i)}</span><div><b>{e(t)}</b><small>{e(s)}</small></div><span class="ok">✓</span></div>'
                    for n, (i, t, s, c) in enumerate(u["steps"]))
    inner = (f'<div class="ui-ed-h"><span class="ico">{g("flag")}</span><div><h4>{e(ed[0])}</h4><div class="row"><span class="ui-btn o" data-run>{g("play")}{e(ed[1])}</span>'
             f'<span class="ui-btn">{e(ed[2])}</span><span class="ui-btn">{e(ed[3])}</span></div></div></div>'
             f'<div class="ui-stl">{e(ed[4])}<em>{e(ed[5])}</em></div><div class="ui-steps">{steps}</div>')
    return win(logo, inner, (u, u["side"][0][1][1]), "ui-editor")

def search(u):
    res = "".join(f'<div class="ui-r"><span class="ri" style="--c:{c}">{g(i)}</span><div><b>{e(t)}</b><small>{e(s)}</small></div></div>' for i, t, s, c in u["res"])
    return f'''<div class="ui ui-search u3d">
  <div class="ui-keys">{''.join(f'<span class="ui-key">{e(k)}</span>' for k in u["keys3"])}</div>
  <div class="ui-pal" data-pal><div class="ui-q">{g("search")}<span class="tx" data-q></span><span class="caret"></span><span class="ph" data-ph>{e(u["ph"])}</span></div>
    <div class="ui-res">{res}<div class="ui-calc"><b>{e(u["calc"][0])}</b><small>{e(u["q2"])} · {e(u["calc"][1])}</small></div></div>
    <div class="ui-pf">{''.join(f'<span><kbd>{e(a)}</kbd>{e(b)}</span>' for a, b in u["pf"])}</div></div></div>'''

def share(u, logo):
    s = u["share"]
    files = "".join(f'<div class="ui-file"><span class="fi" style="--c:{c}">{g(i)}</span><div><b>{e(n)}</b><small>{e(m)}</small></div><span class="ui-btn">{e(s[2])}</span></div>' for i, n, m, c in u["files"])
    inner = f'<h4 style="margin:0 0 8px;font:700 22px/1 var(--disp);text-transform:uppercase">{e(s[0])}</h4><div class="ui-drop">{g("upload")} {e(s[1])}</div>{files}'
    clips = "".join(f'<div class="ui-clip">{e(a)}<small>{e(b)}</small></div>' for a, b in u["clips"])
    ph = f'''<div class="ui ui-phone"><div class="ui-scr"><div class="ui-isl"></div>{status()}
      <div class="ui-hd"><span class="t">{e(s[3])}</span><span class="ui-pc">{e(u["pc"])}</span></div>
      <div class="ui-clips" data-clips>{clips}</div>{tabbar(u, 3)}</div></div>'''
    return f'<div class="ui-share u3d" data-share>{win(logo, inner)}<span class="ui-link"></span>{ph}</div>'

def connections(u):
    return '<div class="ui ui-con" data-con>' + "".join(
        f'<div class="ui-cc" style="--c:{c}"><span class="ci">{g(i)}</span><div><b>{e(n)}</b><small>{e(d)}</small></div><span class="st">{e(u["conSt"][0])}</span></div>'
        for n, d, c, i in u["con"]) + "</div>"

def automations(u):
    a = u["auto"]; w = u["autos"][0]
    log = "".join(f'<div><time>{t}</time><span>{e(x)}</span><span class="okc">✓</span></div>' for t, x in u["log"])
    return f'''<div class="ui ui-autos" data-auto>
  <div class="ui-auto"><div class="ui-ac"><small>{e(a[0])}</small><div class="a" data-when><span class="ai">{g(w[0])}</span><span>{e(w[1])}</span></div></div>
    <div class="ui-wire"><i></i></div>
    <div class="ui-ac then"><small>{e(a[1])}</small><div class="a" data-then><span class="ai">{g(w[2])}</span><span>{e(w[3])}</span></div></div></div>
  <div class="ui-wl"><span>{e(a[2])}</span></div><div class="ui-log">{log}</div></div>'''

def profiles(u):
    prof = "".join(f'<div class="ui-pr{" on" if i == 0 else ""}"><b>{e(n)}</b><small>{e(d)}</small></div>' for i, (n, d) in enumerate(u["prof"]))
    mods = "".join(f'<span class="{"on" if j in u["profMods"][0] else ""}">{g(i)}{e(n)}</span>' for j, (i, n) in enumerate(u["mods"]))
    return f'<div class="ui ui-profs" data-prof><div class="ui-prof">{prof}</div><div class="ui-mods">{mods}</div></div>'

def autos_json(u):
    return [{"w": [w[0], w[1]], "t": [w[2], w[3]]} for w in u["autos"]]
