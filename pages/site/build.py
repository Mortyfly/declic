# Declic — génère le site vitrine (FR + EN) dans un dossier.
# Usage : python build.py DOSSIER
#   DOSSIER/index.html, DOSSIER/en/index.html, DOSSIER/assets/{site.css,site.js,mascot.js,fonts/}
# Les images (assets/shots/fr|en/1..8.webp) et les vidéos (video/) vivent dans
# le dépôt des versions ; elles ne sont pas copiées ici.
import html, json, os, shutil, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import mocks as MK
# Nom affiché partout sur le site (une seule ligne à changer pour renommer).
BRAND = "Declic"

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.normpath(os.path.join(HERE, "..", ".."))
DL = "https://github.com/Mortyfly/declic-versions/releases/latest/download/Declic.exe"
REL = "https://github.com/Mortyfly/declic-versions/releases"
SRC = "https://github.com/Mortyfly/declic"
ISS = "https://github.com/Mortyfly/declic-versions/issues"
PRIV = "https://github.com/Mortyfly/declic-versions/blob/main/CONFIDENTIALITE.md"
PRIV_EN = "https://github.com/Mortyfly/declic-versions/blob/main/PRIVACY.md"
SIGN = "https://github.com/Mortyfly/declic-versions/blob/main/CODE_SIGNING_POLICY.md"
FORUM = "https://github.com/Mortyfly/declic-versions/discussions"
SHOW = FORUM + "/categories/show-and-tell"
GUIDE = {"fr": "https://github.com/Mortyfly/declic/blob/main/src/web/dev/CONNEXIONS.md",
         "en": "https://github.com/Mortyfly/declic/blob/main/src/web/dev/CONNECTIONS.md"}
LIC = "https://github.com/Mortyfly/declic/blob/main/LICENSE"
SITE = "https://declic.run/"
KOFI = "https://ko-fi.com/mortyfly"

# Logo : la grille du corps de Clic (src/web/mascot.js, FRONT), yeux compris.
FRONT = ["....#....", "....#....", "....#....", "...###...", "...###...", "...###...", "..#####..", "..#####..", "..#####..",
         ".#######.", ".#e###e#.", ".#e###e#.", "#########", "#########", "#########"]
def cells(test):
    return "".join(f"M{x} {y}h1.02v1.02h-1.02z" for y, r in enumerate(FRONT) for x, c in enumerate(r) if test(c))
LOGO = (f'<svg viewBox="0 0 9 15" aria-hidden="true"><path fill="#ff6a13" shape-rendering="crispEdges" d="{cells(lambda c: c != ".")}"/>'
        f'<path fill="#15120e" shape-rendering="crispEdges" d="{cells(lambda c: c == "e")}"/></svg>')

I = {  # petites icônes (trait)
 "dl": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12m0 0l-5-5m5 5l5-5M4 19h16"/></svg>',
 "play": '<svg viewBox="0 0 12 14"><path fill="currentColor" d="M0 0l12 7-12 7z"/></svg>',
 "free": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12v9H4v-9M2 7h20v5H2zM12 21V7M12 7H7.5a2.5 2.5 0 010-5C11 2 12 7 12 7zM12 7h4.5a2.5 2.5 0 000-5C13 2 12 7 12 7z"/></svg>',
 "phone": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><rect x="6" y="2" width="12" height="20" rx="3"/><path d="M11 18h2"/></svg>',
 "user": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="8" r="4"/><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6M3 3l18 18"/></svg>',
 "lang": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18"/></svg>',
 "bell": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 8a6 6 0 0112 0c0 7 3 8 3 8H3s3-1 3-8M10 21h4"/></svg>',
 "scan": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M3 7V4h3M21 7V4h-3M3 17v3h3M21 17v3h-3M7 9h10M7 12h10M7 15h6"/></svg>',
 "share": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 3H7a2 2 0 00-2 2v14a2 2 0 002 2h10a2 2 0 002-2V8zM14 3v5h5M12 18v-6m0 0l-3 3m3-3l3 3"/></svg>',
 "plug": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 2v5M15 2v5M6 7h12v4a6 6 0 01-12 0zM12 17v5"/></svg>',
 "chat": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a8 8 0 01-11.6 7.1L4 20.5l1.4-5A8 8 0 1121 12z"/><path d="M8.5 12h.01M12 12h.01M15.5 12h.01"/></svg>',
 "pcs": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><rect x="2" y="4" width="13" height="9" rx="1.5"/><rect x="9" y="10" width="13" height="9" rx="1.5"/><path d="M6 16h1"/></svg>',
 "code": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 6l-6 6 6 6M16 6l6 6-6 6"/></svg>',
}

T = {
 "fr": {
  "title": "Declic : raccourcis, télécommande et automatisations pour Windows",
  "desc": "Le PC à portée de clic : raccourcis sans code, téléphone en télécommande façon Stream Deck, recherche au clavier, automatisations. Gratuit, libre, sans compte.",
  "nav": ["Fonctions", "Vidéo", "Installer", "Questions"], "navdl": "Télécharger", "other": "English", "kofi": "Dire merci sur Ko-fi",
  "eyebrow": "Bêta gratuite · Windows 10 & 11", "tryme": "Toucher une touche du téléphone : le PC répond.",
  "h1": ["Le PC", "à portée", 'de <span class="o">clic</span>.'],
  "lead": "Raccourcis sans code, <b>télécommande sur le téléphone</b>, recherche au clavier et automatisations. Tout dans une seule appli légère, sans compte ni abonnement.",
  "dl": "Télécharger pour Windows", "watch": "Voir la vidéo",
  "meta": [("free", "Gratuit et libre (GPL)"), ("phone", "iPhone, iPad, Android"), ("user", "Aucun compte"), ("lang", "Français · English")],
  "f1": ("Télécommande", "Rien à installer sur le tél."), "f2": "Recherche", "f2k": ["Ctrl", "Alt", "Espace"], "f3": ("Notification", "Rendu terminé ✓"),
  "man": "Des raccourcis pour le *PC.* Un clic, et *Declic* fait le reste.",
  "manafter": "Empiler quelques étapes, les lancer d'un bouton ou d'un raccourci clavier. En prime, le téléphone devient la télécommande du PC.",
  "storyk": "Ce que ça fait", "storyh": "Quatre super-pouvoirs.",
  "ch": [
   ("Télécommande", "Le téléphone devient un Stream Deck.", "Touches et écrans vivants : musique en cours, scènes OBS, volume, performances du PC. Un QR code à viser, et c'est parti. Rien à installer sur le téléphone.", ["iPhone, iPad et Android", "Des pages à composer librement", "Plein écran sur tablette"]),
   ("Raccourcis", "Des raccourcis, sans une ligne de code.", "Empiler quelques étapes (fermer une appli, afficher une notification, patienter, lancer la musique), puis tout déclencher d'un clic, d'une touche ou du téléphone.", ["130 actions, avec Si / Sinon, Répéter, Variables", "Plus de 150 modèles prêts à l'emploi", "Raccourci clavier ou icône sur le Bureau"]),
   ("Recherche", "Tout lancer au clavier.", "Ctrl + Alt + Espace, quelques lettres, Entrée. Raccourcis, applis, fichiers, réglages de Windows, calculs et recherche web, depuis n'importe où.", ["Résultat copié d'une touche", "Actions rapides avec Tab", "Calculs à la volée"]),
   ("PC ⇄ téléphone", "Le PC et le téléphone, enfin copains.", "Presse-papier partagé, photos et fichiers dans les deux sens, documents photographiés qui arrivent en PDF. Tout passe par le Wi-Fi de la maison.", ["Historique du presse-papier", "Glisser-déposer vers le téléphone", "Sans câble ni serveur extérieur"]),
  ],
  "hzk": "Et ça ne s'arrête pas là", "hzh": "Branché sur tout.",
  "pn": [
   ("Branché sur les applis", "OBS, Discord, Steam, Home Assistant, Philips Hue… pilotés depuis les raccourcis et le téléphone. Chaque connexion s'active seulement au besoin.", ["OBS", "Discord", "Steam", "Home Assistant", "Hue", "Voicemeeter"]),
   ("Ça tourne tout seul", "Casque branché, heure précise, jeu ouvert, chargeur débranché, fichier qui arrive : le bon raccourci part tout seul. Et un journal garde la trace de tout.", ["Au démarrage", "À heure fixe", "Appli ouverte", "Clé USB", "Wi-Fi", "Batterie"]),
   ("Puissant, jamais encombrant", "Seuls les modules utiles s'affichent. Un profil au choix au premier lancement (L'essentiel, Jeu et stream, Bureau et études, Tout), à changer quand on veut.", ["Corbeille de 30 jours", "Annulation", "Rien de supprimé sans accord"]),
  ],
  "mq": [["OBS Studio", "Discord", "Steam", "Home Assistant", "Philips Hue", "Elgato Key Light", "Voicemeeter"], ["Nanoleaf", "Govee", "Shelly", "WLED", "VLC", "Webhooks", "Soundboard", "Plugins"]],
  "mus": ("La musique en grand, et en rythme", "Pochette, forme d'onde et file d'attente en plein écran, sur le PC, le téléphone ou la tablette. Declic trouve le tempo, et Clic danse dessus."),
  "mustap": "Taper le rythme", "musnext": "Changer de danse",
  "pen": ("Une tablette graphique", "Le doigt déplace la souris, l'Apple Pencil dessine sur le PC, pression comprise."),
  "allk": "La liste complète", "allh": "Tout ce que Declic sait faire.",
  "allsub": "Rien n'est obligatoire : chaque fonction se masque ou s'active dans les réglages.",
  "all": [
   ("bolt", "Raccourcis", ["130 actions, 150 modèles", "Si / Sinon, Répéter, variables", "Enregistrer ses gestes", "Essayer à blanc, puis annuler", "Touche, icône ou téléphone"]),
   ("phone", "Télécommande", ["Pages de touches à composer", "Boutons qui changent d'état", "Pavé tactile et stylet", "Mélangeur, appli par appli", "Tableau de bord de jeu"]),
   ("sync", "PC et téléphone", ["Presse-papier partagé", "Photos et fichiers, deux sens", "Documents scannés en PDF", "Notifications, même dehors", "Envois entre PC"]),
   ("search", "Recherche", ["Applis, fichiers, réglages", "Calculs et devises du jour", "Minuteurs et émojis", "Recherche web par mot-clé", "Tout au clavier"]),
   ("recent", "Automatisations", ["Heure, soleil, démarrage", "Appli, jeu ou page web", "Casque, clé USB, Wi-Fi, batterie", "Manette, coin de l'écran", "Rattrapage si le PC était éteint"]),
   ("home", "Connexions", ["OBS, Discord, Steam", "Home Assistant, Philips Hue", "Elgato, Nanoleaf, Govee, WLED", "VLC, Voicemeeter, webhooks", "YouTube, Spotify, Deezer (web)"]),
   ("view", "Widgets", ["Musique et file d'attente", "Performances et réseau", "Météo, horloge, minuteur", "Batteries des appareils", "En grand, ou en page entière"]),
   ("edit", "Au quotidien", ["Historique du presse-papier", "Texte ou QR code d'une image", "Capture en vidéo ou en GIF", "Abréviations, téléchargements rangés", "Bac à fichiers, scènes de bureau"]),
  ],
  "perfk": "Léger par nature", "perfh": "Puissant quand il faut. Discret le reste du temps.",
  "perfsub": "Declic est principalement développé en Go et adapte sa consommation mémoire à l'utilisation : elle augmente pendant une recherche ou un transfert, puis Declic restitue à Windows les ressources devenues inutiles.",
  "perf": [("~60", "Mo", "Au repos", "Tous les processus de Declic compris."), ("~150", "Mo", "En utilisation active", "Recherche, envoi de fichier, texte d'une capture."), ("~80", "Mo", "Après 1 minute", "Le mini-lanceur passe en sommeil et libère la majeure partie de sa mémoire, tout en restant prêt à se rouvrir sans rechargement."), ("~60", "Mo", "Après quelques minutes d'inactivité", "Sans activité prolongée, Declic libère également les ressources inutilisées de son processus principal.")],
  "perfnote": "Mesuré sur un PC sous Windows 11, avec le Gestionnaire des tâches. Les chiffres varient selon le matériel et les modules activés.",
  "bk": "Les petits plus", "bh": "Plein de détails qui changent tout.",
  "notif": ("Des notifs jusque sur le téléphone", "Même loin de la maison. Envoyées par le PC lui-même, chiffrées de bout en bout, sans compte ni appli à installer.",
            [("Rendu vidéo terminé ✓", "maintenant"), ("Batterie de la manette : 15 %", "il y a 2 min"), ("Téléchargement rangé dans Documents", "il y a 5 min")]),
  "clock": ("Une tablette bien occupée", "Posée sur le bureau, elle affiche la musique en grand. Plus rien ne joue ? L'horloge prend le relais."),
  "abbr": ("Abréviations", "Taper « ;adr », obtenir l'adresse complète. Partout dans Windows."),
  "abbrs": [[";adr", "12 rue du Marché, 69000 Lyon"], [";sig", "Bonne journée, et à très vite !"], [";tel", "06 12 34 56 78"]],
  "ocr": ("Texte d'une image", "Copier le texte d'une capture d'écran. Hors ligne, en un geste."),
  "pcs": ("Plusieurs PC", "Une seule télécommande pour tous les PC de la maison."),
  "mods": ("Rien d'imposé", "Chaque fonction s'active ou se coupe d'un geste.", [("Télécommande", 1), ("Automatisations", 1), ("Connexions", 0), ("Clic, la mascotte", 1)]),
  "priv": ("Vie privée, pour de vrai", "Raccourcis et réglages restent sur le PC. Le téléphone parle directement au PC, sur le réseau local.", ["compte à créer", "statistique envoyée", "traceur", "publicité"]),
  "vk": "En 78 secondes", "vh": "Declic en vidéo.", "vsub": "Le tour complet, du premier clic au téléphone.", "vlab": ("Présentation de Declic", "1 min 18 · avec le son"),
  "stats": [(130, 0, "actions à combiner"), (150, 0, "modèles prêts à l'emploi"), (1, 9, "seul fichier .exe"), (0, 10, "compte à créer")],
  "ik": "Installer", "ih": "Prêt en deux minutes.",
  "steps": [
   ("Télécharger", "Un seul fichier, <b>Declic.exe</b>, à ranger dans un dossier fixe (Documents\\Declic par exemple)."),
   ("Lancer", "Windows prévient tant que le fichier n'est pas signé : « Informations complémentaires », puis « Exécuter quand même ». Normal pour un petit projet indépendant."),
   ("Autoriser le réseau", "Le pare-feu demande l'accès : cocher « Réseaux privés ». C'est ce qui permet au téléphone de joindre le PC."),
   ("Viser le QR code", "L'assistant propose un profil et relie le téléphone. Les mises à jour se font ensuite en un clic, depuis l'appli."),
  ],
  "req": "Windows 10 ou 11 (64 bits). Téléphone : iPhone, iPad ou Android, sur le même Wi-Fi que le PC.",
  "ck": "Créer et partager", "ch2": "Fait pour bricoler.",
  "csub": "Raccourcis, connexions, idées : ce que chacun crée peut servir aux autres.",
  "cc": [("share", "Partager ses raccourcis", "Chaque raccourci s'exporte en un fichier .declic. Un glisser-déposer sur Declic, et il est installé ailleurs.", "Voir les partages", "show"),
         ("plug", "Créer ses connexions", "Une appli avec une API ? Un simple fichier JSON suffit pour la piloter : actions, états, widgets. Sans programme, et testable dans l'appli.", "Lire le guide", "guide"),
         ("chat", "Le forum", "Partages, idées et questions se retrouvent sur le forum GitHub du projet. Le code source est ouvert à tous.", "Ouvrir le forum", "forum")],
  "fk": "Questions", "fh": "Bonnes questions.",
  "faq": [
   ("C'est vraiment gratuit ?", "Oui. Pas d'abonnement, pas de pub, pas de compte. Declic est un logiciel libre (licence GNU GPL v3) : le code est public sur GitHub. S'il rend service, un café sur Ko-fi (ko-fi.com/mortyfly), du montant de son choix, est une façon de dire merci."),
   ("Pourquoi Windows affiche un avertissement ?", "Le fichier n'est pas encore signé numériquement, et SmartScreen se méfie de tout ce qui est nouveau. Le code est public, chaque version est compilée par GitHub, et l'empreinte SHA-256 est publiée à côté de l'exe."),
   ("Faut-il installer une appli sur le téléphone ?", "Non. La télécommande s'ouvre dans le navigateur après avoir visé un QR code, et peut s'ajouter à l'écran d'accueil comme une appli."),
   ("Les données partent où ?", "Rien n'est envoyé à l'éditeur. Raccourcis et réglages restent sur le PC, et le téléphone s'y connecte directement par le réseau local. Declic ne contacte un service extérieur que pour une fonction qui en a besoin : météo, taux de change, vérification des mises à jour, notifications (chiffrées) vers le téléphone."),
   ("À quoi sert l'extension de navigateur ?", "À retrouver dans Declic la file d'attente, les vraies pochettes et les commandes de YouTube, Spotify, Deezer et d'autres. Elle est facultative, ne lit que les sites autorisés un par un, et ne parle qu'à Declic, sur le PC."),
   ("Et sur Mac ou Linux ?", "Pas pour l'instant : Declic est pensé pour Windows 10 et 11."),
   ("Un bug, une idée ?", "Tout se passe sur GitHub, dans les Issues. C'est un projet perso en bêta : chaque retour fait avancer les choses."),
  ],
  "fin": ["Prêt ?", '<span class="o">Declic.</span>'], "finsub": "Gratuit, léger, sans compte. Un fichier, et le PC répond au doigt et à l'œil.", "src": "Code source",
  "foot": "Declic est un projet personnel de MortyFly : gratuit, en bêta et sans garantie. Les noms d'applis tierces appartiennent à leurs propriétaires.",
  "fl": [("Dire merci sur Ko-fi", KOFI), ("Toutes les versions", REL), ("Code source", SRC), ("Signaler un bug", ISS), ("Confidentialité", PRIV), ("Code signing policy", SIGN), ("Licence GPL v3", LIC)],
 },
 "en": {
  "title": "Declic: shortcuts, phone remote and automations for Windows",
  "desc": "Your PC, one click away: no-code shortcuts, your phone as a Stream Deck-style remote, keyboard search, automations. Free, open source, no account.",
  "nav": ["Features", "Video", "Install", "FAQ"], "navdl": "Download", "other": "Français", "kofi": "Say thanks on Ko-fi",
  "eyebrow": "Free beta · Windows 10 & 11", "tryme": "Tap a key on the phone: the PC responds.",
  "h1": ["Your PC,", "one click", '<span class="o">away</span>.'],
  "lead": "No-code shortcuts, <b>a remote on your phone</b>, keyboard search and automations. All in one lightweight app, with no account and no subscription.",
  "dl": "Download for Windows", "watch": "Watch the video",
  "meta": [("free", "Free & open source (GPL)"), ("phone", "iPhone, iPad, Android"), ("user", "No account"), ("lang", "English · Français")],
  "f1": ("Remote", "Nothing to install on the phone"), "f2": "Search", "f2k": ["Ctrl", "Alt", "Space"], "f3": ("Notification", "Render done ✓"),
  "man": "Shortcuts for your *PC.* One click, and *Declic* does the rest.",
  "manafter": "Stack a few steps, run them from a button or a hotkey. Bonus: your phone becomes the PC's remote.",
  "storyk": "What it does", "storyh": "Four superpowers.",
  "ch": [
   ("Remote", "Your phone becomes a Stream Deck.", "Live keys and screens: what's playing, OBS scenes, volume, PC performance. Scan a QR code and you're set. Nothing to install on the phone.", ["iPhone, iPad and Android", "Pages laid out your way", "Full screen on tablets"]),
   ("Shortcuts", "Shortcuts, without a line of code.", "Stack a few steps (close an app, show a notification, wait, play music), then run it all with a click, a hotkey or the phone.", ["130 actions, with If / Else, Repeat, Variables", "Over 150 ready-made templates", "Hotkey or desktop icon"]),
   ("Search", "Launch anything from the keyboard.", "Ctrl + Alt + Space, a few letters, Enter. Shortcuts, apps, files, Windows settings, maths and web search, from anywhere.", ["Copy a result in one key", "Quick actions with Tab", "Maths on the fly"]),
   ("PC ⇄ phone", "PC and phone, finally friends.", "Shared clipboard, photos and files both ways, documents photographed on the phone landing on the PC as PDFs. All over your home Wi-Fi.", ["Clipboard history", "Drag and drop to the phone", "No cable, no outside server"]),
  ],
  "hzk": "And that's not all", "hzh": "Plugged into everything.",
  "pn": [
   ("Works with your apps", "OBS, Discord, Steam, Home Assistant, Philips Hue… driven from shortcuts and the phone. Each connection is only turned on when needed.", ["OBS", "Discord", "Steam", "Home Assistant", "Hue", "Voicemeeter"]),
   ("It runs on its own", "Headset plugged in, a set time, a game opening, the charger unplugged, a file arriving: the right shortcut starts by itself. And a log keeps track of everything.", ["At startup", "At a set time", "App opened", "USB drive", "Wi-Fi", "Battery"]),
   ("Powerful, never cluttered", "Only the useful modules show up. Pick a profile on first launch (The essentials, Gaming and streaming, Work and study, All) and change it any time.", ["30-day bin", "Undo", "Nothing deleted without asking"]),
  ],
  "mq": [["OBS Studio", "Discord", "Steam", "Home Assistant", "Philips Hue", "Elgato Key Light", "Voicemeeter"], ["Nanoleaf", "Govee", "Shelly", "WLED", "VLC", "Webhooks", "Soundboard", "Plugins"]],
  "mus": ("Music, full size and on the beat", "Artwork, waveform and queue fill the screen, on the PC, the phone or a tablet. Declic finds the tempo, and Clic dances to it."),
  "mustap": "Tap the beat", "musnext": "Change the dance",
  "pen": ("A drawing tablet", "A finger moves the mouse, the Apple Pencil draws on the PC, pressure included."),
  "allk": "The full list", "allh": "Everything Declic can do.",
  "allsub": "Nothing is mandatory: every feature can be hidden or turned on in the settings.",
  "all": [
   ("bolt", "Shortcuts", ["130 actions, 150 templates", "If / Else, Repeat, variables", "Record your own moves", "Dry run, then undo", "Hotkey, icon or phone"]),
   ("phone", "Remote", ["Pages of keys to arrange", "Buttons that change state", "Trackpad and stylus", "Mixer, app by app", "Gaming dashboard"]),
   ("sync", "PC and phone", ["Shared clipboard", "Photos and files, both ways", "Documents scanned to PDF", "Notifications, even away", "Transfers between PCs"]),
   ("search", "Search", ["Apps, files, settings", "Maths and today's rates", "Timers and emoji", "Web search by keyword", "All from the keyboard"]),
   ("recent", "Automations", ["Time, sun, startup", "App, game or web page", "Headset, USB, Wi-Fi, battery", "Gamepad, screen corner", "Catch-up if the PC was off"]),
   ("home", "Connections", ["OBS, Discord, Steam", "Home Assistant, Philips Hue", "Elgato, Nanoleaf, Govee, WLED", "VLC, Voicemeeter, webhooks", "YouTube, Spotify, Deezer (web)"]),
   ("view", "Widgets", ["Music and queue", "Performance and network", "Weather, clock, timer", "Device batteries", "Full size, or a whole page"]),
   ("edit", "Every day", ["Clipboard history", "Text or QR code from an image", "Screen capture to video or GIF", "Abbreviations, tidy downloads", "File tray, desktop scenes"]),
  ],
  "perfk": "Performance by design", "perfh": "Powerful when needed. Lightweight when idle.",
  "perfsub": "Declic is mainly written in Go and adapts its memory use to what you're doing: it goes up during a search or a transfer, then Declic hands the resources it no longer needs back to Windows.",
  "perf": [("~60", "MB", "At idle", "All Declic processes combined."), ("~150", "MB", "In active use", "Searching, sending a file, copying text from a screenshot."), ("~80", "MB", "After 1 minute", "The launcher goes to sleep and releases most of its memory, while staying ready to reopen without reloading."), ("~60", "MB", "After a few idle minutes", "After a longer idle period, Declic also frees the unused resources of its main process.")],
  "perfnote": "Measured on a Windows 11 PC with Task Manager. Actual usage varies with hardware and enabled modules.",
  "bk": "The little extras", "bh": "Small details, big difference.",
  "notif": ("Notifications on your phone", "Even away from home. Sent by the PC itself, end-to-end encrypted, no account and no app to install.",
            [("Video render done ✓", "now"), ("Controller battery: 15%", "2 min ago"), ("Download filed in Documents", "5 min ago")]),
  "clock": ("A tablet with a job", "On your desk, it shows the music full size. Nothing playing? The clock takes over."),
  "abbr": ("Text expander", "Type \";adr\", get the full address. Anywhere in Windows."),
  "abbrs": [[";adr", "12 Market Street, Springfield"], [";sig", "Have a great day, talk soon!"], [";ph", "+1 555 0134"]],
  "ocr": ("Text from images", "Copy the text from a screenshot. Offline, in one move."),
  "pcs": ("Several PCs", "One remote for every PC in the house."),
  "mods": ("Nothing forced on you", "Every feature turns on or off in one tap.", [("Remote", 1), ("Automations", 1), ("Connections", 0), ("Clic, the mascot", 1)]),
  "priv": ("Privacy, for real", "Shortcuts and settings stay on the PC. The phone talks straight to the PC over the local network.", ["accounts to create", "analytics sent", "trackers", "ads"]),
  "vk": "In 78 seconds", "vh": "Declic on video.", "vsub": "The full tour, from the first click to the phone.", "vlab": ("Declic in action", "1 min 18 · sound on"),
  "stats": [(130, 0, "actions to combine"), (150, 0, "ready-made templates"), (1, 9, "single .exe file"), (0, 10, "accounts to create")],
  "ik": "Install", "ih": "Ready in two minutes.",
  "steps": [
   ("Download", "One file, <b>Declic.exe</b>. Keep it in a fixed folder (Documents\\Declic, for example)."),
   ("Run it", "Windows warns you while the file isn't signed yet: \"More info\", then \"Run anyway\". Normal for a small independent project."),
   ("Allow the network", "The firewall asks for access: tick \"Private networks\". That's what lets the phone reach the PC."),
   ("Scan the QR code", "The assistant suggests a profile and pairs the phone. Updates then install in one click, from the app."),
  ],
  "req": "Windows 10 or 11 (64-bit). Phone: iPhone, iPad or Android, on the same Wi-Fi as the PC.",
  "ck": "Create & share", "ch2": "Built to tinker.",
  "csub": "Shortcuts, connections, ideas: what one person makes can help everyone.",
  "cc": [("share", "Share your shortcuts", "Every shortcut exports to a .declic file. Drag and drop it onto Declic, and it's installed on another PC.", "See what people share", "show"),
         ("plug", "Build your own connections", "An app with an API? A plain JSON file is enough to control it: actions, states, widgets. No program needed, and you can test it right in the app.", "Read the guide", "guide"),
         ("chat", "The forum", "Shared shortcuts, ideas and questions all live on the project's GitHub forum. The source code is open to everyone.", "Open the forum", "forum")],
  "fk": "FAQ", "fh": "Good questions.",
  "faq": [
   ("Is it really free?", "Yes. No subscription, no ads, no account. Declic is free software (GNU GPL v3): the code is public on GitHub. If it's useful, a coffee on Ko-fi (ko-fi.com/mortyfly), any amount, is a way to say thanks."),
   ("Why does Windows show a warning?", "The file isn't digitally signed yet, and SmartScreen distrusts anything new. The code is public, every version is built by GitHub, and the SHA-256 fingerprint is published next to the exe."),
   ("Do I need an app on my phone?", "No. The remote opens in the browser after scanning a QR code, and can be added to the home screen like an app."),
   ("Where does my data go?", "Nothing is sent to the publisher. Shortcuts and settings stay on the PC, and the phone connects straight to it over the local network. Declic only contacts an outside service for a feature that needs one: weather, exchange rates, update checks, (encrypted) notifications to the phone."),
   ("What is the browser extension for?", "It brings the queue, the real artwork and the controls of YouTube, Spotify, Deezer and others into Declic. It's optional, only reads the sites you allow one by one, and only talks to Declic, on your PC."),
   ("What about Mac or Linux?", "Not for now: Declic is built for Windows 10 and 11."),
   ("Found a bug, got an idea?", "It all happens on GitHub, in Issues. It's a personal project in beta: every bit of feedback moves it forward."),
  ],
  "fin": ["Ready?", '<span class="o">Declic.</span>'], "finsub": "Free, light, no account. One file, and your PC does as it's told.", "src": "Source code",
  "foot": "Declic is a personal project by MortyFly: free, in beta and without warranty. Third-party app names belong to their owners.",
  "fl": [("Say thanks on Ko-fi", KOFI), ("All releases", REL), ("Source code", SRC), ("Report a bug", ISS), ("Privacy", PRIV_EN), ("Code signing policy", SIGN), ("GPL v3 license", LIC)],
 },
}

e = html.escape

def manifesto(s):
    out = []
    for w in s.split(" "):
        hl = w.startswith("*")
        w = w.strip("*")
        out.append(f'<span class="w{" hl" if hl else ""}">{e(w)}</span>')
    return " ".join(out)

def page(k):
    t = T[k]; r = "" if k == "fr" else "../"; other = "en/" if k == "fr" else "../"
    sh = f"{r}assets/shots/{k}/"
    redirect = ('<script>try{var q=new URLSearchParams(location.search),c=q.get("lang");if(c)localStorage.setItem("declic.lang",c);else c=localStorage.getItem("declic.lang");'
                'if(!c&&!/^fr/i.test(navigator.language||""))location.replace("en/");}catch(_){}</script>') if k == "fr" else \
               '<script>try{var c=new URLSearchParams(location.search).get("lang");if(c)localStorage.setItem("declic.lang",c);}catch(_){}</script>'
    dl = lambda label, cls="btn main mag": f'<a class="{cls}" href="{DL}" data-dl>{I["dl"]}<span>{label}</span></a>'
    h1 = "".join(f'<span class="line"><span style="--i:{i}">{l}</span></span>' for i, l in enumerate(t["h1"]))
    meta = "".join(f'<span>{I[ic]}{e(x)}</span>' for ic, x in t["meta"])
    chapters = "".join(f'''<article class="chapter{' on' if i == 0 else ''}">
      <div class="num">0{i + 1}</div><p class="kicker">{e(c[0])}</p><h3>{e(c[1])}</h3><p>{e(c[2])}</p>
      <ul>{''.join(f'<li>{e(x)}</li>' for x in c[3])}</ul>
      <div class="mock-slot"></div>
    </article>''' for i, c in enumerate(t["ch"]))
    u = MK.U[k]
    stage = [MK.phone_stream(u), MK.editor(u, LOGO), MK.search(u), MK.share(u, LOGO)]
    shots = "".join(f'<div class="mock shot{" on" if i == 0 else ""}" data-fit="box" data-k="{i}">{m}</div>' for i, m in enumerate(stage))
    pmocks = [MK.connections(u), MK.automations(u), MK.profiles(u)]
    panels = "".join(f'''<div class="panel"><div><div class="num" style="font:400 30px/1 Doto,monospace;color:var(--o);margin-bottom:12px">0{i + 1}</div><h3>{e(p[0])}</h3><p>{e(p[1])}</p>
      <div class="tags">{''.join(f'<span>{e(x)}</span>' for x in p[2])}</div></div><div class="pmock mock">{pmocks[i]}</div></div>''' for i, p in enumerate(t["pn"]))
    mrow = lambda items, rev: f'<div class="mrow{" rev" if rev else ""}">' + "".join(f"<span><i></i>{e(x)}</span>" for x in items * 2) + "</div>"
    nt = t["notif"]
    everything = "".join(f'<div><h3><svg aria-hidden="true"><use href="#g-{ic}"/></svg>{e(h)}</h3><ul>{"".join(f"<li>{e(x)}</li>" for x in xs)}</ul></div>' for ic, h, xs in t["all"])
    toasts = "".join(f'<div class="toast"><div class="ap">{LOGO}</div><div><b>Declic</b><small>{e(a)}</small></div><time>{e(b)}</time></div>' for a, b in nt[2])
    mods = "".join(f'<div class="mod{" on" if on else ""}" role="switch" tabindex="0" aria-checked="{"true" if on else "false"}"{' data-k="clic"' if j == 3 else ''}><span>{e(n)}</span><span class="sw"></span></div>' for j, (n, on) in enumerate(t["mods"][2]))
    perfstats = "".join(f'<div class="perf-stat"><b><small class="approx">≈</small>{e(n.lstrip("~"))}<small> {e(u)}</small></b><strong>{e(h)}</strong><span>{e(x)}</span></div>' for n, u, h, x in t["perf"])
    stats = "".join(f'<div class="stat" data-reveal style="--d:{i * .08}s"><b data-count="{n}" data-from="{f}">{f}</b><span>{e(x)}</span></div>' for i, (n, f, x) in enumerate(t["stats"]))
    clinks = {"show": SHOW, "guide": GUIDE[k], "forum": FORUM}
    comm = "".join(f'<div class="card comm-card" data-reveal style="--d:{i * .08:.2f}s"><div class="big-ic">{I[ic]}</div><h3>{e(h)}</h3><p>{e(d)}</p>'
                   f'<a class="btn ghost sm" href="{clinks[ln]}">{e(lb)}</a></div>' for i, (ic, h, d, lb, ln) in enumerate(t["cc"]))
    steps = "".join(f'<div class="step" data-n="{i + 1}" data-reveal><h3>{e(a)}</h3><p>{b}</p></div>' for i, (a, b) in enumerate(t["steps"]))
    faq = "".join(f'<details><summary>{e(q)}</summary><div class="ans"><p>{e(a)}</p></div></details>' for q, a in t["faq"])
    fin = "<br>".join(t["fin"])
    js = json.dumps({"abbr": t["abbrs"], "ui": {"osd": u["osd"], "q1": u["q1"], "q2": u["q2"], "fly": u["fly"], "now": u["now"], "conSt": u["conSt"],
                     "autos": MK.autos_json(u), "profMods": u["profMods"]}}, ensure_ascii=False)
    sprite = open(os.path.join(ROOT, "src", "web", "icons.svg"), encoding="utf-8").read()
    return f'''<!DOCTYPE html>
<html lang="{k}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>{e(t["title"])}</title>
<meta name="description" content="{e(t["desc"])}">
<meta name="theme-color" content="#0d0a08">
<link rel="canonical" href="{SITE}{'' if k == 'fr' else 'en/'}">
<link rel="alternate" hreflang="fr" href="{SITE}"><link rel="alternate" hreflang="en" href="{SITE}en/">
<meta property="og:type" content="website"><meta property="og:title" content="{e(t["title"])}"><meta property="og:description" content="{e(t["desc"])}">
<meta property="og:image" content="{SITE}video/apercu-{k}.jpg"><meta name="twitter:card" content="summary_large_image">
<link rel="icon" href="{r}notif/icon-192.png">
<link rel="preload" href="{r}assets/fonts/barlow-condensed-700.woff2" as="font" type="font/woff2" crossorigin>
{redirect}
<link rel="stylesheet" href="{r}assets/site.css">
<link rel="stylesheet" href="{r}assets/ui.css">
</head>
<body>
{sprite}
<header class="nav"><div class="wrap">
  <a class="logo" href="#top" aria-label="Declic">{LOGO}<span>Declic</span></a>
  <ul><li><a href="#features">{t["nav"][0]}</a></li><li><a href="#video">{t["nav"][1]}</a></li><li><a href="#install">{t["nav"][2]}</a></li><li><a href="#faq">{t["nav"][3]}</a></li></ul>
  <a class="kofi" href="{KOFI}" rel="noopener" title="{t['kofi']}">♥ Ko-fi</a>
  <a class="lang" href="{other}?lang={'en' if k == 'fr' else 'fr'}" hreflang="{'en' if k == 'fr' else 'fr'}">{t["other"]}</a>
  <a class="btn main sm" href="{DL}" data-dl>{I["dl"]}<span>{t["navdl"]}</span></a>
</div><div class="progress"></div></header>

<main id="top">
<section class="hero">
  <div class="floor"></div>
  <div class="wrap hero-grid">
    <div>
      <div class="eyebrow fade-in" style="--d:.1s"><span class="dot"></span>{e(t["eyebrow"])} <span class="chip vchip" hidden></span></div>
      <h1>{h1}</h1>
      <p class="lead fade-in" style="--d:.55s">{t["lead"]}</p>
      <div class="cta fade-in" style="--d:.7s">
        {dl(e(t["dl"]))}
        <a class="btn ghost" href="#video" data-play><span class="play-ico">{I["play"]}</span><span>{e(t["watch"])}</span></a>
        <span class="cta-clic"></span>
      </div>
      <div class="meta fade-in" style="--d:.85s">{meta}</div>
    </div>
    <div class="hero-vis fade-in" style="--d:.4s" data-tilt data-rx="5" data-ry="-13">
      <div class="scene-fit" data-fit="vh"><div class="scene">{MK.pc_desk(u, LOGO)}{MK.phone_home(u)}
        <div class="scene-hint"><span>{e(t["tryme"])}</span></div></div></div>
    </div>
  </div>
  <div class="scroll-hint" aria-hidden="true"></div>
</section>

<section class="manifesto"><div class="wrap">
  <p class="big">{manifesto(t["man"])}</p>
  <p class="after" data-reveal>{e(t["manafter"])}</p>
</div></section>

<section id="features"><div class="wrap">
  <p class="kicker" data-reveal>{e(t["storyk"])}</p>
  <h2 data-reveal>{e(t["storyh"])}</h2>
  <div class="story">
    <div class="chapters">{chapters}</div>
    <div class="stage"><div class="frame"><span class="stage-clic"></span>{shots}<div class="dots">{'<i></i>' * 4}</div></div></div>
  </div>
</div></section>

<section class="hz"><div class="hz-pin">
  <div class="wrap hz-head"><div><p class="kicker">{e(t["hzk"])}</p><h2 style="margin:0">{e(t["hzh"])}</h2></div><div class="count"><b>01</b> / 03</div></div>
  <div class="track">{panels}</div>
  <div class="rail" aria-hidden="true"></div>
</div></section>

<div class="marquee" aria-hidden="true">{mrow(t["mq"][0], False)}{mrow(t["mq"][1], True)}</div>

<section class="sec perf-sec"><div class="wrap">
  <p class="kicker" data-reveal>{e(t["perfk"])}</p>
  <h2 data-reveal>{e(t["perfh"])}</h2>
  <p class="sub" data-reveal>{e(t["perfsub"])}</p>
  <div class="perf" data-reveal>
    <svg class="perf-graph" viewBox="0 0 600 200" preserveAspectRatio="none" aria-hidden="true">
      <path class="perf-area" d="M0,150 L110,150 L140,40 L280,40 L310,130 L430,128 L470,150 L600,150 L600,200 L0,200 Z"/>
      <path class="perf-line" pathLength="1" vector-effect="none" d="M0,150 L110,150 L140,40 L280,40 L310,130 L430,128 L470,150 L600,150"/>
    </svg>
    <div class="perf-stats">{perfstats}</div>
  </div>
  <p class="perf-note" data-reveal>{e(t["perfnote"])}</p>
</div></section>

<section class="sec" style="padding-top:20px"><div class="wrap">
  <p class="kicker" data-reveal>{e(t["bk"])}</p>
  <h2 data-reveal>{e(t["bh"])}</h2>
  <div class="bento">
    <div class="card c-a" data-reveal><h3>{e(nt[0])}</h3><p>{e(nt[1])}</p><div class="demo notifs demo-io">{toasts}</div></div>
    <div class="card c-b" data-reveal style="--d:.08s"><h3>{e(t["clock"][0])}</h3><p>{e(t["clock"][1])}</p><div class="demo"><div class="tab"><div class="tab-mus" aria-hidden="true"><i></i><div><b></b><b></b><span></span></div></div><div class="clock-wrap"><div class="clock">18:40</div><small></small></div></div></div></div>
    <div class="card c-m" data-reveal><h3>{e(t["mus"][0])}</h3><p>{e(t["mus"][1])}</p>
      <div class="demo mus"><div class="mus-art"><span class="mus-clic"></span><div class="mus-cover" aria-hidden="true"><i></i></div></div>
        <div class="mus-main"><div class="mus-wave" aria-hidden="true">{'<i></i>' * 40}</div>
        <div class="mus-btns"><button type="button" class="btn ghost sm" data-tap>{e(t["mustap"])}</button><button type="button" class="btn ghost sm" data-dance>{e(t["musnext"])}</button><span class="mus-tempo"><output>124</output> BPM</span></div></div></div></div>
    <div class="card c-c" data-reveal style="--d:.08s"><h3>{e(t["abbr"][0])}</h3><p>{e(t["abbr"][1])}</p><div class="demo typer"><span class="txt"></span><span class="caret"></span></div></div>
    <div class="card c-d" data-reveal><div class="big-ic">{I["scan"]}</div><h3>{e(t["ocr"][0])}</h3><p>{e(t["ocr"][1])}</p></div>
    <div class="card c-e" data-reveal style="--d:.08s"><div class="big-ic">{I["pcs"]}</div><h3>{e(t["pcs"][0])}</h3><p>{e(t["pcs"][1])}</p></div>
    <div class="card c-p" data-reveal style="--d:.16s"><div class="big-ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20l1-4L16.5 4.5a2.1 2.1 0 0 1 3 3L8 19z"/><path d="M12 20h8"/></svg></div><h3>{e(t["pen"][0])}</h3><p>{e(t["pen"][1])}</p></div>
    <div class="card c-f" data-reveal><h3>{e(t["mods"][0])}</h3><p>{e(t["mods"][1])}</p><div class="demo mods">{mods}</div></div>
    <div class="card c-g" data-reveal style="--d:.08s"><h3>{e(t["priv"][0])}</h3><p>{e(t["priv"][1])}</p><div class="demo zero">{''.join(f'<div><b>0</b><span>{e(x)}</span></div>' for x in t["priv"][2])}</div></div>
  </div>
</div></section>

<section class="sec all-sec" id="all"><div class="wrap">
  <p class="kicker" data-reveal>{e(t["allk"])}</p>
  <h2 data-reveal>{e(t["allh"])}</h2>
  <p class="sub" data-reveal>{e(t["allsub"])}</p>
  <div class="all" data-reveal>{everything}</div>
</div></section>

<section class="vid-sec" id="video"><div class="wrap center">
  <p class="kicker" data-reveal>{e(t["vk"])}</p>
  <h2 data-reveal>{e(t["vh"])}</h2>
  <p class="sub" data-reveal>{e(t["vsub"])}</p>
</div>
  <div class="vid-wrap"><span class="vid-clic"></span>
  <div class="vid"><div class="vid-in">
    <video playsinline preload="none" poster="{r}video/apercu-{k}.jpg"><source src="{r}video/declic-{k}.mp4" type="video/mp4"></video>
    <button class="vid-cover" type="button" aria-label="{e(t["watch"])}"><img src="{r}video/apercu-{k}.jpg" alt="" loading="lazy"><span class="vid-play">{I["play"]}</span>
      <span class="vid-label">{e(t["vlab"][0])}<small>{e(t["vlab"][1])}</small></span></button>
  </div></div></div>
</section>

<section class="sec" style="padding-top:60px"><div class="wrap"><div class="stats">{stats}</div></div></section>

<section class="sec" id="install" style="padding-top:20px"><div class="wrap">
  <p class="kicker" data-reveal>{e(t["ik"])}</p>
  <h2 data-reveal>{e(t["ih"])}</h2>
  <div class="steps"><div class="line"></div><span class="climber"></span>{steps}</div>
  <p class="req">{e(t["req"])}</p>
  <div class="cta" style="margin-top:30px">{dl(e(t["dl"]))}</div>
</div></section>

<section class="sec" id="community" style="padding-top:20px"><div class="wrap">
  <p class="kicker" data-reveal>{e(t["ck"])}</p>
  <h2 data-reveal>{e(t["ch2"])}</h2>
  <p class="sub" data-reveal>{e(t["csub"])}</p>
  <div class="comm">{comm}</div>
</div></section>

<section class="sec" id="faq" style="padding-top:20px"><div class="wrap">
  <div class="center"><p class="kicker" data-reveal>{e(t["fk"])}</p><h2 data-reveal>{e(t["fh"])}</h2></div>
  <div class="faq"><span class="faq-clic"></span>{faq}</div>
</div></section>

<section class="final"><div class="wrap">
  <div class="final-clic"></div>
  <h2 data-reveal>{fin}</h2>
  <p class="sub" data-reveal>{e(t["finsub"])}</p>
  <div class="cta" data-reveal>{dl(e(t["dl"]))}<a class="btn ghost" href="{SRC}">{I["code"]}<span>{e(t["src"])}</span></a></div>
</div></section>
</main>

<footer><div class="wrap">
  <div><a class="logo" href="#top">{LOGO}<span>Declic</span></a><p>{e(t["foot"])}</p></div>
  <nav>{''.join(f'<a href="{u}">{e(x)}</a>' for x, u in t["fl"])}</nav>
</div></footer>

<script>window.SITE={js};</script>
<script src="{r}assets/mascot.js" defer></script>
<script src="{r}assets/ui.js" defer></script>
<script src="{r}assets/site.js" defer></script>
</body>
</html>
'''

def bust(h):
    # Empreinte du contenu dans l'adresse des fichiers : un navigateur ne garde
    # jamais l'ancienne feuille de style avec la nouvelle page.
    import hashlib
    for n, src in (("site.css", HERE), ("site.js", HERE), ("ui.css", HERE), ("ui.js", HERE), ("mascot.js", os.path.join(ROOT, "src", "web"))):
        v = hashlib.sha1(open(os.path.join(src, n), "rb").read()).hexdigest()[:8]
        h = h.replace(f'assets/{n}"', f'assets/{n}?v={v}"')
    return h

def main(out):
    os.makedirs(os.path.join(out, "en"), exist_ok=True)
    a = os.path.join(out, "assets", "fonts"); os.makedirs(a, exist_ok=True)
    for k, p in (("fr", "index.html"), ("en", os.path.join("en", "index.html"))):
        with open(os.path.join(out, p), "w", encoding="utf-8", newline="\n") as f: f.write(bust(page(k).replace("Declic", BRAND)))
    for n in ("site.css", "site.js", "ui.css", "ui.js"): shutil.copy(os.path.join(HERE, n), os.path.join(out, "assets", n))
    shutil.copy(os.path.join(ROOT, "src", "web", "mascot.js"), os.path.join(out, "assets", "mascot.js"))
    for n in ("barlow-400", "barlow-500", "barlow-600", "barlow-condensed-600", "barlow-condensed-700", "doto"):
        shutil.copy(os.path.join(ROOT, "src", "web", "fonts", n + ".woff2"), os.path.join(a, n + ".woff2"))
    shutil.copy(os.path.join(HERE, "LICENCE-POLICES.txt"), os.path.join(a, "LICENCE-POLICES.txt"))
    print("site généré :", out)

if __name__ == "__main__":
    main(sys.argv[1])
