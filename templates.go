package main

// Galerie : raccourcis prêts à l'emploi, pensés pour tout le monde.
// Chacun s'ajoute en un clic puis se modifie librement.

type Template struct {
	Key         string   `json:"key"`
	Category    string   `json:"category"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Glyph       string   `json:"glyph"`
	Color       string   `json:"color"`
	Phone       bool     `json:"phone"`           // utilise l'iPhone
	Setup       string   `json:"setup,omitempty"` // à régler après l'ajout
	Shortcut    Shortcut `json:"shortcut"`
}

const (
	tplEssentials = "Essentiels"
	tplPhone      = "PC et téléphone"
	tplWork       = "Travail et études"
	tplHome       = "Maison et loisirs"
)

const (
	tplMenu    = "Clic droit sur un fichier"
	tplDocs    = "PDF et documents"
	tplAuto    = "Automatismes"
	tplOBS     = "OBS Studio"
	tplDiscord = "Discord"
	tplStates  = "Boutons à états"
	tplMedia   = "Musique et vidéo"
	tplPC      = "PC et Windows"
	tplText    = "Texte et web"
)

var templateCategories = []string{tplEssentials, tplStates, tplMedia, tplPC, tplText, tplMenu, tplDocs, tplAuto, tplPhone, tplWork, tplHome, tplOBS, tplDiscord}

// Bouton à états lié à une source (les états et leur apparence sont remplis
// à l'ajout : ils dépendent du PC, comme les langues du clavier).
func stateTpl(key, name, glyph, color, source, desc string) Template {
	return Template{Key: key, Category: tplStates, Name: name, Glyph: glyph, Color: color, Description: desc,
		Shortcut: Shortcut{InTray: true, Remote: true, States: &StateButton{Source: source}, Actions: []Action{A("state_set", "op", "next")}}}
}

// À faire avant un modèle OBS.
const obsSetup = "Activer OBS Studio dans la page Connexions de Declic."

func pm(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func A(typ string, kv ...string) Action { return Action{Type: typ, Params: pm(kv...)} }

var templates = []Template{
	// ------------------------------------------------------------ Boutons à états
	stateTpl("state-wifi", "Wi-Fi", "wifi", "#007AFF", "wifi", "Allume ou coupe le Wi-Fi. La touche montre s'il est allumé, même changé ailleurs."),
	stateTpl("state-keyboard", "Langue du clavier", "keyboard", "#007AFF", "keyboard", "Passe le clavier de FR à EN (et aux autres langues installées). La touche affiche la langue en cours."),
	stateTpl("state-mic", "Micro", "mic", "#34C759", "mic", "Coupe ou rétablit le micro pour toutes les applis. La touche passe au rouge quand il est coupé."),
	stateTpl("state-sound", "Son", "volume", "#34C759", "sound", "Coupe ou rétablit le son du PC, avec l'état bien visible."),
	stateTpl("state-media", "Lecture / pause", "play", "#FF2D55", "media", "Lecture ou pause de la musique ou de la vidéo en cours ; la touche montre ce qui se passe."),
	stateTpl("state-theme", "Mode sombre", "moon", "#3A3A3C", "theme", "Passe Windows en mode sombre ou clair."),
	{Key: "state-mode", Category: tplStates, Name: "Mode travail / jeu", Glyph: "game", Color: "#AF52DE",
		Description: "Un bouton à deux états retenus par Declic : chacun lance ses propres étapes (ici le mode d'alimentation et une notification). À adapter librement.",
		Shortcut: Shortcut{InTray: true, Remote: true, States: &StateButton{States: []BtnState{
			{ID: "travail", Name: "Travail", Glyph: "document", Color: "#007AFF"},
			{ID: "jeu", Name: "Jeu", Glyph: "game", Color: "#AF52DE"}}},
			Actions: []Action{
				A("state_set", "op", "next"),
				A("state_switch"),
				A("state_case", "label", "travail"),
				A("powerplan", "plan", "balanced"),
				A("notify", "title", "Mode travail", "message", "Mode d'alimentation équilibré."),
				A("state_case", "label", "jeu"),
				A("powerplan", "plan", "performance"),
				A("notify", "title", "Mode jeu", "message", "Performances élevées."),
				A("endstate"),
			}}},
	// ------------------------------------------------------------ Musique et vidéo
	{Key: "media-next", Category: tplMedia, Name: "Morceau suivant", Glyph: "music", Color: "#FF2D55",
		Description: "Passe au morceau suivant (Spotify, YouTube, Deezer, Apple Music…). Idéal sur la télécommande.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("media", "key", "next")}}},
	{Key: "media-prev", Category: tplMedia, Name: "Morceau précédent", Glyph: "music", Color: "#FF2D55",
		Description: "Revient au morceau précédent.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("media", "key", "prev")}}},
	{Key: "media-volup", Category: tplMedia, Name: "Monter le son", Glyph: "volume", Color: "#34C759",
		Description: "Monte le volume de trois crans, d'une touche ou depuis le canapé.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("media", "key", "volup", "repeat", "3")}}},
	{Key: "media-voldown", Category: tplMedia, Name: "Baisser le son", Glyph: "volume", Color: "#8E8E93",
		Description: "Baisse le volume de trois crans.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("media", "key", "voldown", "repeat", "3")}}},
	{Key: "media-vol50", Category: tplMedia, Name: "Volume à 50 %", Glyph: "volume", Color: "#30B0C7",
		Description: "Remet le son à un niveau raisonnable, en un geste.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("volume", "mode", "set", "level", "50")}}},
	{Key: "media-spotify", Category: tplMedia, Name: "Ouvrir Spotify", Glyph: "music", Color: "#1DB954",
		Description: "Ouvre Spotify (ou l'amène devant s'il est déjà ouvert). Le nom de l'appli se change dans l'étape.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("open", "target", "spotify")}}},

	// ------------------------------------------------------------ PC et Windows
	{Key: "pc-desktop", Category: tplPC, Name: "Afficher le bureau", Glyph: "home", Color: "#007AFF",
		Description: "Réduit toutes les fenêtres d'un coup.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("window", "op", "minimize_all")}}},
	{Key: "pc-topmost", Category: tplPC, Name: "Fenêtre toujours devant", Glyph: "star", Color: "#FF9500",
		Description: "Garde la fenêtre active au-dessus des autres (vidéo, calculatrice, notes). Encore une fois pour la libérer.",
		Shortcut:    Shortcut{Hotkey: "", InTray: true, Actions: []Action{A("window", "op", "topmost_toggle")}}},
	{Key: "pc-taskmgr", Category: tplPC, Name: "Gestionnaire des tâches", Glyph: "settings", Color: "#5856D6",
		Description: "Ouvre le Gestionnaire des tâches.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("open", "target", "taskmgr")}}},
	{Key: "pc-explorer", Category: tplPC, Name: "Relancer l'Explorateur", Glyph: "refresh", Color: "#8E8E93",
		Description: "Quand la barre des tâches ou le bureau se figent : relance l'Explorateur de Windows (les fenêtres de dossiers se ferment).",
		Shortcut:    Shortcut{InTray: true, Actions: []Action{A("run", "shell", "cmd", "script", "taskkill /f /im explorer.exe & start explorer.exe", "wait", "true")}}},
	{Key: "pc-display", Category: tplPC, Name: "Écran : étendre / dupliquer", Glyph: "copy", Color: "#30B0C7",
		Description: "Bouton à deux états pour un deuxième écran ou un vidéoprojecteur : étendre le bureau, ou dupliquer l'image.",
		Shortcut: Shortcut{InTray: true, Remote: true, States: &StateButton{States: []BtnState{
			{ID: "extend", Name: "Écran étendu", Glyph: "copy", Color: "#30B0C7"},
			{ID: "clone", Name: "Écran dupliqué", Glyph: "copy", Color: "#5856D6"}}},
			Actions: []Action{
				A("state_set", "op", "next"),
				A("state_switch"),
				A("state_case", "label", "extend"),
				A("run", "shell", "cmd", "script", "DisplaySwitch.exe /extend", "wait", "false"),
				A("state_case", "label", "clone"),
				A("run", "shell", "cmd", "script", "DisplaySwitch.exe /clone", "wait", "false"),
				A("endstate"),
			}}},
	{Key: "pc-sleep30", Category: tplPC, Name: "Veille dans 30 minutes", Glyph: "power", Color: "#3A3A3C",
		Description: "Pour s'endormir devant un film : le PC se met en veille dans 30 minutes.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("notify", "title", "Veille programmée", "message", "Le PC se met en veille dans 30 minutes."),
			A("wait", "seconds", "30", "unit", "min"),
			A("system", "command", "sleep")}}},
	{Key: "pc-ip", Category: tplPC, Name: "Mon adresse IP", Glyph: "globe", Color: "#007AFF",
		Description: "Affiche et copie l'adresse IP du PC sur le réseau local.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("system_info", "what", "ip_local"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("notify", "title", "Adresse IP copiée", "message", "{{résultat}}")}}},
	{Key: "pc-trash", Category: tplPC, Name: "Vider la Corbeille", Glyph: "delete", Color: "#FF3B30",
		Description: "Vide la Corbeille de Windows (définitif).",
		Shortcut:    Shortcut{InTray: true, Actions: []Action{A("empty_trash"), A("notify", "title", "Corbeille vidée", "message", "La Corbeille est vide.")}}},
	{Key: "pc-launchers", Category: tplPC, Name: "Fermer les lanceurs de jeux", Glyph: "game", Color: "#AF52DE",
		Description: "Ferme Steam, Epic, Battle.net, Riot et EA en fin de session, pour libérer la mémoire. La liste se modifie dans l'étape.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("kill", "process", "steam, EpicGamesLauncher, Battle.net, RiotClientServices, EADesktop"),
			A("notify", "title", "Lanceurs fermés", "message", "Steam, Epic, Battle.net, Riot et EA sont fermés.")}}},
	{Key: "pc-bluetooth", Category: tplPC, Name: "Réglages Bluetooth", Glyph: "bluetooth", Color: "#007AFF",
		Description: "Ouvre directement la page Bluetooth de Windows pour connecter un casque ou une manette.",
		Shortcut:    Shortcut{InTray: true, Actions: []Action{A("open_settings", "page", "bluetooth")}}},

	// ------------------------------------------------------------ Texte et web
	{Key: "text-date", Category: tplText, Name: "Taper la date du jour", Glyph: "calendar", Color: "#FF9500",
		Description: "Écrit la date du jour là où se trouve le curseur.",
		Shortcut:    Shortcut{Actions: []Action{A("paste_text", "text", "{{date}}")}}},
	{Key: "text-translate", Category: tplText, Name: "Traduire le texte copié", Glyph: "globe", Color: "#007AFF",
		Description: "Ouvre la traduction du texte copié (Google Traduction, vers le français ; la langue se change dans l'adresse).",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("url_encode", "text", "{{presse-papier}}"),
			A("open", "target", "https://translate.google.com/?sl=auto&tl=fr&text={{résultat}}")}}},
	{Key: "text-youtube", Category: tplText, Name: "Chercher sur YouTube", Glyph: "play", Color: "#FF0000",
		Description: "Cherche le texte copié sur YouTube.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("url_encode", "text", "{{presse-papier}}"),
			A("open", "target", "https://www.youtube.com/results?search_query={{résultat}}")}}},
	{Key: "text-password", Category: tplText, Name: "Générer un mot de passe", Glyph: "lock", Color: "#34C759",
		Description: "Crée un mot de passe solide de 16 caractères et le copie, prêt à coller.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("run", "shell", "powershell", "script", "-join ((48..57) + (65..90) + (97..122) + (33,35,36,37,38,42,43,45,61,63,64) | Get-Random -Count 16 | ForEach-Object { [char]$_ })", "wait", "true"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("notify", "title", "Mot de passe copié", "message", "Prêt à coller (Ctrl+V).")}}},
	{Key: "text-maps", Category: tplText, Name: "Adresse copiée → Maps", Glyph: "car", Color: "#34C759",
		Description: "Ouvre l'adresse copiée dans Google Maps, pour l'itinéraire.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("url_encode", "text", "{{presse-papier}}"),
			A("open", "target", "https://www.google.com/maps/search/?api=1&query={{résultat}}")}}},

	// ------------------------------------------------------------ OBS Studio
	// ------------------------------------------------------------ Discord
	{Key: "discord-mute", Category: tplDiscord, Name: "Micro Discord", Glyph: "micoff", Color: "#5865F2", Phone: true,
		Description: "Coupe ou rétablit le micro dans Discord, même en plein jeu. En touche sur la télécommande, c'est un Stream Deck. Avec le contrôle direct, la touche peut aussi montrer l'état (Options avancées › bouton à états › « Micro coupé »).",
		Setup:       "Dans Connexions › Discord : régler le contrôle direct (conseillé) ou le raccourci « Activer/désactiver le micro » créé dans Discord.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("discord.mute", "op", "toggle")}}},
	{Key: "discord-deafen", Category: tplDiscord, Name: "Son Discord", Glyph: "headphone", Color: "#4752C4", Phone: true,
		Description: "Coupe ou rétablit le son dans Discord (plus personne n'est entendu).",
		Setup:       "Dans Connexions › Discord : régler le contrôle direct (conseillé) ou le raccourci « Activer/désactiver le son » créé dans Discord.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("discord.deafen", "op", "toggle")}}},
	{Key: "discord-shot", Category: tplDiscord, Name: "Capture → Discord", Glyph: "camera", Color: "#5865F2",
		Description: "Sélectionner une zone de l'écran : la capture part dans le salon Discord choisi.",
		Setup:       "Dans Connexions › Discord, coller l'URL du webhook du salon.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("screenshot", "mode", "zone", "folder", "{{images}}\\Captures Declic"),
			A("discord.file", "path", "{{résultat}}"),
		}}},
	{Key: "obs-clip", Category: tplOBS, Name: "Clip sur le téléphone", Glyph: "save", Color: "#302E31", Phone: true,
		Description: "Sauvegarde les dernières secondes de jeu (replay d'OBS) et envoie la vidéo au téléphone. Idéal en touche sur la télécommande.",
		Setup:       obsSetup + " Dans OBS : Paramètres › Sortie › Replay, activer le tampon de relecture, puis le démarrer.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("obs.replay", "op", "save"),
			A("send_iphone", "what", "file", "path", "{{résultat}}", "notify", "true"),
		}}},
	{Key: "obs-live", Category: tplOBS, Name: "Lancer le live", Glyph: "upload", Color: "#E5484D",
		Description: "Passe sur la scène de départ, lance le stream et l'enregistrement.",
		Setup:       obsSetup + " Puis choisir la scène de départ dans la première étape.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("obs.scene", "scene", "Début"),
			A("obs.stream", "op", "start"),
			A("obs.record", "op", "start"),
			A("notify", "title", "En direct", "message", "Stream et enregistrement lancés."),
		}}},
	{Key: "obs-mic", Category: tplOBS, Name: "Micro OBS", Glyph: "mic", Color: "#5856D6",
		Description: "Coupe ou rétablit le micro dans OBS, d'une touche ou depuis le téléphone.",
		Setup:       obsSetup + " Puis choisir la source micro dans l'étape (la liste s'affiche quand OBS est ouvert).",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("obs.mute", "input", "Mic/Aux", "op", "toggle"),
		}}},
	{Key: "obs-recorded", Category: tplOBS, Name: "Fin d'enregistrement", Glyph: "record", Color: "#34C759",
		Description: "Quand l'enregistrement d'OBS s'arrête : une notification, puis le dossier de la vidéo s'ouvre, fichier sélectionné.",
		Setup:       obsSetup,
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "obs.record_stopped"}}, Actions: []Action{
			A("notify", "title", "Enregistrement terminé", "message", "{{entrée}}"),
			A("reveal", "path", "{{entrée}}"),
		}}},
	// ------------------------------------------------------------ Clic droit
	{Key: "menu-png", Category: tplMenu, Name: "Convertir en PNG", Glyph: "camera", Color: "#34C759",
		Description: "Clic droit sur une ou plusieurs images : une copie PNG est créée à côté de chacune.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "images", Batch: true}, Actions: []Action{
			A("image_convert", "path", "{{entrée}}", "format", "png"),
			A("notify", "title", "Converti en PNG", "message", "{{résultat}}"),
		}}},
	{Key: "menu-jpeg", Category: tplMenu, Name: "Convertir en JPEG", Glyph: "camera", Color: "#30B0C7",
		Description: "Clic droit sur des images (PNG, HEIC exporté…) : une copie JPEG légère à côté de chacune.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "images", Batch: true}, Actions: []Action{
			A("image_convert", "path", "{{entrée}}", "format", "jpeg"),
			A("notify", "title", "Converti en JPEG", "message", "{{résultat}}"),
		}}},
	{Key: "menu-shrink", Category: tplMenu, Name: "Réduire pour envoyer", Glyph: "camera", Color: "#5856D6",
		Description: "Clic droit sur des photos : copies réduites à 1920 px en JPEG, parfaites pour un mail. Les originaux ne bougent pas.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "images", Batch: true}, Actions: []Action{
			A("image_resize", "path", "{{entrée}}", "width", "1920", "height", "1920", "format", "jpeg", "quality", "85"),
			A("clipboard_set_files", "path", "{{résultat}}"),
			A("notify", "title", "Photos réduites", "message", "Copiées, prêtes à coller dans un mail (Ctrl+V)."),
		}}},
	{Key: "menu-rotate", Category: tplMenu, Name: "Pivoter à droite", Glyph: "refresh", Color: "#FF9500",
		Description: "Clic droit sur une image : une copie tournée d'un quart de tour à droite.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "images", Batch: true}, Actions: []Action{
			A("image_rotate", "path", "{{entrée}}", "angle", "90"),
		}}},
	{Key: "menu-text", Category: tplMenu, Name: "Copier le texte du fichier", Glyph: "copy", Color: "#007AFF",
		Description: "Clic droit sur un fichier texte (TXT, CSV, JSON…) ou une image : son texte est copié, prêt à coller. Le texte d'une image (capture, photo de document) est reconnu automatiquement.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "text, images"}, Actions: []Action{
			A("if", "value", "{{entrée}}", "op", "matches", "compare", `(?i)\.(jpe?g|png|gif|bmp|webp|tiff?)$`),
			A("ocr", "source", "file", "path", "{{entrée}}"),
			A("else"),
			A("file_read", "path", "{{entrée}}"),
			A("endif"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("notify", "title", "Texte copié", "message", "{{résultat}}"),
		}}},
	{Key: "menu-phone", Category: tplMenu, Phone: true, Name: "Envoyer au téléphone", Glyph: "phone", Color: "#34C759",
		Description: "Clic droit sur un ou plusieurs fichiers : ils arrivent sur la télécommande du téléphone (et en notification avec ntfy).",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "all", Batch: true}, Actions: []Action{
			A("send_iphone", "what", "file", "path", "{{entrée}}", "notify", "true"),
		}}},
	{Key: "menu-path", Category: tplMenu, Name: "Copier le chemin", Glyph: "link", Color: "#8E8E93",
		Description: "Clic droit sur des fichiers ou des dossiers : leur chemin complet est copié, sans guillemets.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "all, folders", Batch: true}, Actions: []Action{
			A("clipboard_set", "text", "{{entrée}}"),
			A("notify", "title", "Chemin copié", "message", "{{entrée}}"),
		}}},

	// ------------------------------------------------------------ QR codes
	{Key: "qr-file", Category: tplMenu, Name: "QR code pour un téléphone", Glyph: "phone", Color: "#1C1C1E",
		Description: "Clic droit sur un ou plusieurs fichiers : un QR code s'affiche ; n'importe quel téléphone sur le même Wi-Fi le scanne et télécharge le fichier. Lien valable 30 minutes, sans rien installer sur le téléphone.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "all", Batch: true}, Actions: []Action{
			A("qr_show", "what", "file", "path", "{{entrée}}", "minutes", "30"),
		}}},
	{Key: "lan-send", Category: tplMenu, Name: "Partager sur le réseau", Glyph: "upload", Color: "#007AFF",
		Description: "Clic droit sur un ou plusieurs fichiers : ils partent vers un autre PC Declic du même réseau (un collègue, un autre PC de la maison), qui accepte d'un clic. Ou un QR code pour un téléphone.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "all", Batch: true}, Actions: []Action{
			A("lan_share", "path", "{{entrée}}"),
		}}},
	{Key: "lan-receive", Category: tplPhone, Name: "Recevoir des fichiers", Glyph: "download", Color: "#34C759",
		Description: "Affiche un QR code : un téléphone ou un PC du même réseau, même sans Declic, ouvre la page d'envoi et choisit ses fichiers. Rien n'arrive sans accord sur ce PC.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("lan_share", "path", ""),
		}}},
	{Key: "qr-clip", Category: tplPhone, Name: "Lien copié → QR code", Glyph: "link", Color: "#5856D6",
		Description: "Copier un lien (ou un texte) sur le PC, lancer le raccourci : un QR code s'affiche, le téléphone l'ouvre d'un coup d'appareil photo. Marche même sur un PC qui n'est pas relié au téléphone.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("qr_show", "what", "text", "text", "{{presse-papier}}"),
		}}},
	{Key: "qr-wifi", Category: tplPhone, Name: "Partager le Wi-Fi (QR code)", Glyph: "wifi", Color: "#34C759",
		Description: "Affiche un QR code du Wi-Fi auquel le PC est connecté : les invités le scannent et rejoignent le réseau sans taper le mot de passe.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("qr_show", "what", "wifi"),
		}}},

	// ------------------------------------------------------------ PDF et documents
	{Key: "doc-img-pdf", Category: tplDocs, Name: "Images → PDF", Glyph: "document", Color: "#FF3B30",
		Description: "Clic droit sur une ou plusieurs images (scans, photos de documents) : un seul PDF, une page par image. Une fenêtre permet de choisir son nom ; vide = le nom de la première image.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "images", Batch: true}, Actions: []Action{
			{Type: "ask_filename", Params: pm("saveAs", "nom")},
			A("pdf_from_images", "path", "{{entrée}}", "pagesize", "a4", "sort", "true", "name", "{{nom}}"),
			A("reveal", "path", "{{résultat}}"),
		}}},
	{Key: "doc-merge", Category: tplDocs, Name: "Assembler en un seul PDF", Glyph: "document", Color: "#FF9500",
		Description: "Sélectionner plusieurs PDF (et images), clic droit : tout est réuni en un PDF, par ordre de nom. Une fenêtre demande le nom du fichier ; vide = celui du premier.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf, images", Batch: true}, Actions: []Action{
			{Type: "ask_filename", Params: pm("saveAs", "nom")},
			A("pdf_merge", "path", "{{entrée}}", "sort", "true", "name", "{{nom}}"),
			A("reveal", "path", "{{résultat}}"),
		}}},
	{Key: "doc-split", Category: tplDocs, Name: "Séparer les pages d'un PDF", Glyph: "document", Color: "#5856D6",
		Description: "Clic droit sur un PDF : un fichier par page, dans un dossier à côté. Une fenêtre demande les pages à garder ; laissée vide, toutes les pages sont séparées.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf"}, Actions: []Action{
			{Type: "ask", Params: pm("prompt", "Pages à séparer (ex. 1-3, 5). Vide = toutes les pages :", "saveAs", "pages")},
			A("pdf_split", "path", "{{entrée}}", "pages", "{{pages}}"),
			A("count", "text", "{{résultat}}", "what", "items"),
			A("notify", "title", "PDF séparé", "message", "{{résultat}} pages, dans le dossier « (pages) » à côté."),
		}}},
	{Key: "doc-compress", Category: tplDocs, Name: "Alléger un PDF", Glyph: "download", Color: "#34C759",
		Description: "Clic droit sur un ou plusieurs PDF : une copie plus légère à côté (scans et photos ramenés à une définition raisonnable, texte intact). Idéal avant un envoi par mail ou un dépôt en ligne.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf", Batch: true}, Actions: []Action{
			A("pdf_compress", "path", "{{entrée}}", "level", "medium"),
			A("notify", "title", "PDF allégé", "message", "{{gain}}"),
		}}},
	{Key: "doc-compress-max", Category: tplDocs, Name: "Alléger un PDF au maximum", Glyph: "download", Color: "#30B0C7",
		Description: "Comme « Alléger un PDF », en plus fort : le plus petit fichier possible, pour les formulaires qui limitent la taille (2 Mo, 5 Mo…).",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf", Batch: true}, Actions: []Action{
			A("pdf_compress", "path", "{{entrée}}", "level", "strong"),
			A("notify", "title", "PDF allégé", "message", "{{gain}}"),
		}}},
	{Key: "doc-pages", Category: tplDocs, Name: "Extraire des pages d'un PDF", Glyph: "document", Color: "#AF52DE",
		Description: "Clic droit sur un PDF : pages à garder (ex. 1-3, 5) ; un nouveau PDF est créé, l'original ne bouge pas.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf"}, Actions: []Action{
			{Type: "ask", Params: pm("prompt", "Pages à garder (ex. 1-3, 5 ; « 4- » jusqu'à la fin) :", "default", "1", "saveAs", "pages")},
			A("pdf_pages", "path", "{{entrée}}", "pages", "{{pages}}"),
			A("reveal", "path", "{{résultat}}"),
		}}},
	{Key: "doc-protect", Category: tplDocs, Name: "Protéger un PDF par mot de passe", Glyph: "lock", Color: "#1C1C1E",
		Description: "Clic droit sur un PDF : une copie qui demande un mot de passe à l'ouverture (bulletins de salaire, avis d'imposition…).",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf"}, Actions: []Action{
			{Type: "ask", Params: pm("prompt", "Mot de passe du PDF :", "saveAs", "mdp")},
			A("pdf_protect", "path", "{{entrée}}", "password", "{{mdp}}"),
			A("reveal", "path", "{{résultat}}"),
		}}},
	{Key: "doc-watermark", Category: tplDocs, Name: "Copie filigranée (pièce d'identité)", Glyph: "document", Color: "#34C759",
		Description: "Clic droit sur une pièce d'identité (PDF ou photo) : une copie barrée d'un texte comme « Dossier de location – Agence X – date ». Protège contre la réutilisation frauduleuse.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf, images"}, Actions: []Action{
			{Type: "ask", Params: pm("prompt", "Texte du filigrane :", "default", "Document destiné à … – {{date}}", "saveAs", "texte")},
			A("if", "value", "{{entrée}}", "op", "matches", "compare", `(?i)\.pdf$`),
			A("text", "text", "{{entrée}}"),
			A("else"),
			A("pdf_from_images", "path", "{{entrée}}", "pagesize", "a4"),
			A("endif"),
			A("pdf_watermark", "path", "{{résultat}}", "text", "{{texte}}"),
			A("reveal", "path", "{{résultat}}"),
		}}},
	{Key: "doc-pdf-img", Category: tplDocs, Name: "PDF → images", Glyph: "camera", Color: "#30B0C7",
		Description: "Clic droit sur un PDF : une image JPEG par page, dans un dossier à côté. Pratique pour envoyer un document en photo.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf"}, Actions: []Action{
			A("pdf_to_images", "path", "{{entrée}}", "format", "jpeg", "quality", "2"),
			A("notify", "title", "PDF → images", "message", "Les images sont dans le dossier « (images) » à côté du PDF."),
		}}},
	{Key: "doc-pdf-text", Category: tplDocs, Name: "Copier le texte d'un PDF", Glyph: "copy", Color: "#007AFF",
		Description: "Clic droit sur un PDF, même scanné : son texte est reconnu et copié, prêt à coller.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "pdf"}, Actions: []Action{
			A("pdf_text", "path", "{{entrée}}"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("notify", "title", "Texte du PDF copié", "message", "{{résultat}}"),
		}}},
	{Key: "doc-office-pdf", Category: tplDocs, Name: "Word, Excel, PowerPoint → PDF", Glyph: "document", Color: "#007AFF",
		Description: "Clic droit sur un ou plusieurs documents : un PDF à côté de chacun. Utilise Microsoft Office, ONLYOFFICE ou LibreOffice (le premier installé).",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "doc, docx, odt, rtf, xls, xlsx, ods, ppt, pptx, odp", Batch: true}, Actions: []Action{
			A("office_to_pdf", "path", "{{entrée}}"),
			A("notify", "title", "Converti en PDF", "message", "{{résultat}}"),
		}}},
	{Key: "doc-table", Category: tplDocs, Name: "CSV ↔ Excel", Glyph: "document", Color: "#34C759",
		Description: "Clic droit sur un CSV : il devient un vrai fichier Excel (.xlsx). Sur un Excel : un CSV que tout logiciel sait lire. Accents et « ; » gérés pour Excel en français.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "csv, xlsx", Batch: true}, Actions: []Action{
			A("table_convert", "path", "{{entrée}}", "to", "auto"),
			A("notify", "title", "Tableau converti", "message", "{{résultat}}"),
		}}},
	{Key: "doc-word-text", Category: tplDocs, Name: "Copier le texte d'un Word", Glyph: "copy", Color: "#5856D6",
		Description: "Clic droit sur un .docx : son texte est copié, sans ouvrir Word.",
		Shortcut: Shortcut{Menu: &FileMenu{Types: "docx"}, Actions: []Action{
			A("docx_text", "path", "{{entrée}}"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("notify", "title", "Texte copié", "message", "{{résultat}}"),
		}}},
	{Key: "doc-ocr-word", Category: tplDocs, Name: "Capture → document Word", Glyph: "edit", Color: "#FF2D55",
		Description: "Sélectionner une zone de l'écran (diapo, PDF, vidéo de cours) : son texte part dans un nouveau document Word, ouvert aussitôt.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("ocr", "source", "zone"),
			A("text_to_docx", "text", "{{résultat}}", "name", "Capture {{date-iso}}", "folder", "{{documents}}"),
			A("open", "target", "{{résultat}}"),
		}}},

	// ------------------------------------------------------------ Automatismes
	{Key: "auto-headset-on", Category: tplAuto, Name: "Casque connecté", Glyph: "headphone", Color: "#5856D6",
		Description: "Quand un casque ou des écouteurs Bluetooth se connectent : volume à 30 % et son rétabli.",
		Setup:       "Dans l'automatisation, toucher « Détecter » puis connecter le casque.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "device_on"}}, Actions: []Action{
			A("volume", "mode", "mute_off"),
			A("volume", "mode", "set", "level", "30"),
			A("notify", "title", "Casque connecté", "message", "{{entrée}} : volume à 30 %."),
		}}},
	{Key: "auto-headset-off", Category: tplAuto, Name: "Casque déconnecté → silence", Glyph: "mute", Color: "#8E8E93",
		Description: "Quand le casque se déconnecte, le son du PC est coupé : plus de musique qui sort d'un coup des haut-parleurs.",
		Setup:       "Dans l'automatisation, écrire une partie du nom du casque (ou « Détecter » quand il est connecté).",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "device_off"}}, Actions: []Action{
			A("volume", "mode", "mute_on"),
		}}},
	{Key: "auto-pad", Category: tplAuto, Name: "Manette branchée → mode jeu", Glyph: "game", Color: "#FF3B30",
		Description: "Quand une manette se connecte (Xbox, PlayStation…), le PC passe en performances maximales.",
		Setup:       "Dans l'automatisation, toucher « Détecter » puis allumer la manette.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "device_on", Match: "Controller, Manette, Wireless Controller, DualSense, DualShock"}}, Actions: []Action{
			A("powerplan", "plan", "performance"),
			A("notify", "title", "Mode jeu", "message", "Performances maximales. Bonne partie !"),
		}}},
	{Key: "auto-battery", Category: tplAuto, Name: "Sur batterie → économie", Glyph: "power", Color: "#34C759",
		Description: "PC portable : au débranchement du chargeur, mode économie d'énergie ; au rebranchement, retour au mode équilibré.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "power_battery"}}, Actions: []Action{
			A("powerplan", "plan", "saver"),
			A("notify", "title", "Sur batterie", "message", "Mode économie ({{entrée}} %)."),
		}}},
	{Key: "auto-ac", Category: tplAuto, Name: "Chargeur branché → équilibré", Glyph: "power", Color: "#007AFF",
		Description: "PC portable : au branchement du chargeur, retour au mode d'alimentation équilibré.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "power_ac"}}, Actions: []Action{
			A("powerplan", "plan", "balanced"),
		}}},
	{Key: "auto-lowbat", Category: tplAuto, Name: "Batterie faible → téléphone", Phone: true, Glyph: "phone", Color: "#FF9500",
		Description: "Le PC portable passe sous 20 % : une notification arrive sur le téléphone, même loin du PC.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "battery_low", Level: 20}}, Actions: []Action{
			A("ntfy", "title", "Batterie du PC faible", "message", "Plus que {{entrée}} % : chargeur à brancher.", "priority", "4"),
		}}},
	{Key: "auto-back", Category: tplAuto, Name: "Bon retour", Glyph: "home", Color: "#FFCC00",
		Description: "Au déverrouillage du PC : un petit point météo pour la journée.",
		Setup:       "Indiquer la ville dans l'étape Météo.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "unlock"}}, Actions: []Action{
			A("weather", "city", "", "what", "summary"),
			A("notify", "title", "Bon retour !", "message", "{{résultat}}"),
		}}},
	{Key: "auto-away", Category: tplAuto, Name: "En partant → son coupé", Glyph: "lock", Color: "#8E8E93",
		Description: "Au verrouillage du PC (Windows + L), le son est coupé ; il revient au déverrouillage.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "lock"}}, Actions: []Action{
			A("volume", "mode", "mute_on"),
		}}},
	{Key: "auto-back-sound", Category: tplAuto, Name: "Au retour → son rétabli", Glyph: "volume", Color: "#30B0C7",
		Description: "À utiliser avec « En partant → son coupé » : le son revient au déverrouillage.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "unlock"}}, Actions: []Action{
			A("volume", "mode", "mute_off"),
		}}},
	{Key: "auto-screen", Category: tplAuto, Name: "Écran branché → bureau de travail", Glyph: "brightness", Color: "#007AFF",
		Description: "PC portable : dès qu'un écran externe est branché, les applis de travail s'ouvrent.",
		Setup:       "Remplacer les applis dans les étapes « Ouvrir » (Outlook, Teams…).",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "display_on"}}, Actions: []Action{
			A("open", "target", "outlook"),
			A("open", "target", "https://teams.microsoft.com"),
		}}},
	{Key: "auto-wifi", Category: tplAuto, Name: "Arrivée au bureau (Wi-Fi)", Glyph: "wifi", Color: "#5856D6",
		Description: "Quand le PC se connecte au Wi-Fi du travail : messagerie et agenda s'ouvrent, son coupé.",
		Setup:       "Dans l'automatisation, toucher « Wi-Fi actuel » une fois au bureau.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "wifi_on"}}, Actions: []Action{
			A("volume", "mode", "mute_on"),
			A("open", "target", "outlook"),
		}}},
	{Key: "auto-shots", Category: tplAuto, Name: "Captures d'écran → téléphone", Phone: true, Glyph: "camera", Color: "#34C759",
		Description: "Chaque capture enregistrée (Windows + Maj + S, Windows + Impr. écran, Outil Capture) arrive aussitôt sur la télécommande du téléphone. Toutes, sans exception : à n'ajouter que si c'est bien le but.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "folder_file", Folder: "{{images}}\\Screenshots", Match: "*.png, *.jpg"}}, Actions: []Action{
			A("send_iphone", "what", "file", "path", "{{entrée}}", "notify", "true"),
		}}},
	{Key: "auto-pdf-dl", Category: tplAuto, Name: "PDF téléchargés → Documents", Glyph: "download", Color: "#FF3B30",
		Description: "Chaque PDF qui arrive dans Téléchargements est rangé dans Documents › PDF (jamais d'écrasement, rien de supprimé).",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "folder_file", Folder: "{{téléchargements}}", Match: "*.pdf"}}, Actions: []Action{
			A("file_copy", "paths", "{{entrée}}", "dest", "{{documents}}\\PDF", "mode", "move"),
			A("notify", "title", "PDF rangé", "message", "{{résultat}}"),
		}}},
	{Key: "auto-cleanlink", Category: tplAuto, Name: "Liens copiés sans pistage", Glyph: "link", Color: "#30B0C7",
		Description: "Chaque lien copié est débarrassé de ses traceurs (utm_, fbclid, si…) avant d'être collé.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "clipboard", Op: "link"}}, Actions: []Action{
			A("url_clean", "text", "{{entrée}}"),
			A("if", "value", "{{résultat}}", "op", "notequals", "compare", "{{entrée}}"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("endif"),
		}}},

	// ------------------------------------------------------------ Essentiels
	{Key: "ocr", Category: tplEssentials, Name: "Capture → texte", Glyph: "search", Color: "#007AFF",
		Description: "Sélectionner une zone de l'écran : son texte est reconnu, même dans une image ou une vidéo, et copié.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("ocr", "source", "zone"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("notify", "title", "Texte copié", "message", "{{résultat}}"),
		}}},
	{Key: "clean", Category: tplEssentials, Name: "Nettoyer le texte copié", Glyph: "paste", Color: "#30B0C7",
		Description: "Recolle les lignes coupées d'un texte copié depuis un PDF et retire les espaces en trop.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("clipboard_get"),
			A("clean", "text", "{{résultat}}", "mode", "lines"),
			A("clipboard_set", "text", "{{résultat}}"),
			A("notify", "title", "Presse-papier", "message", "Texte nettoyé, prêt à coller."),
		}}},
	{Key: "search", Category: tplEssentials, Name: "Chercher le texte copié", Glyph: "globe", Color: "#5856D6",
		Description: "Lance une recherche sur le web avec le texte du presse-papier.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("clipboard_get"),
			A("url_encode", "text", "{{résultat}}"),
			A("open", "target", "https://www.google.com/search?q={{résultat}}"),
		}}},
	{Key: "screenshot", Category: tplEssentials, Name: "Capture d'écran", Glyph: "camera", Color: "#AF52DE",
		Description: "Capture tout l'écran, l'enregistre dans Images › Captures Declic et la copie, prête à coller.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("screenshot", "mode", "full", "folder", "{{images}}\\Captures Declic", "copy", "true"),
			A("notify", "title", "Capture enregistrée", "message", "Copiée dans le presse-papier."),
		}}},
	{Key: "clip-png", Category: tplEssentials, Name: "Image copiée → PNG", Glyph: "camera", Color: "#34C759",
		Description: "Copier une image ou des photos (Explorateur, navigateur, capture), lancer le raccourci : elles sont converties en PNG et la copie est remise dans le presse-papier, prête à coller.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("clipboard_files", "what", "auto", "filter", "images"),
			A("image_convert", "path", "{{résultat}}", "format", "png"),
			A("clipboard_set_files", "path", "{{résultat}}"),
			A("notify", "title", "Converti en PNG", "message", "Prêt à coller (Ctrl+V)."),
		}}},
	{Key: "clip-shrink", Category: tplEssentials, Name: "Alléger les images copiées", Glyph: "camera", Color: "#30B0C7",
		Description: "Réduit les photos copiées (1920 px, JPEG) pour les envoyer par mail ou messagerie. Les originaux ne bougent pas.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("clipboard_files", "what", "auto", "filter", "images"),
			A("image_resize", "path", "{{résultat}}", "width", "1920", "height", "1920", "format", "jpeg", "quality", "85"),
			A("clipboard_set_files", "path", "{{résultat}}"),
			A("notify", "title", "Images allégées", "message", "Prêtes à coller (Ctrl+V)."),
		}}},
	{Key: "clip-save", Category: tplEssentials, Name: "Enregistrer l'image copiée", Glyph: "save", Color: "#5856D6",
		Description: "Enregistre l'image du presse-papier en fichier PNG dans Images › Presse-papier Declic et l'affiche dans l'Explorateur.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("clipboard_files", "what", "image"),
			A("reveal", "path", "{{résultat}}"),
		}}},
	{Key: "sort", Category: tplEssentials, Name: "Ranger les téléchargements", Glyph: "download", Color: "#FF9500",
		Description: "Range Téléchargements en sous-dossiers par type. Rien n'est supprimé, tout s'annule dans l'onglet Rangement.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("sort_downloads"),
			A("notify", "title", "Téléchargements", "message", "{{résultat}}"),
		}}},
	{Key: "note", Category: tplEssentials, Name: "Note rapide", Glyph: "edit", Color: "#FFCC00",
		Description: "Note une idée, datée, dans Documents › Notes Declic.txt. Depuis le téléphone, le texte envoyé est noté directement.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("ask", "prompt", "Note :"),
			A("file_append", "path", "{{documents}}\\Notes Declic.txt", "text", "{{date}} {{heure}} — {{résultat}}", "mode", "append"),
			A("notify", "title", "Note ajoutée", "message", "{{résultat}}"),
		}}},
	{Key: "timer", Category: tplEssentials, Name: "Minuteur", Glyph: "recent", Color: "#FF3B30",
		Description: "Demande une durée en minutes et prévient quand elle est écoulée.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			{Type: "ask", Params: pm("prompt", "Dans combien de minutes ?", "default", "10", "saveAs", "minutes")},
			A("wait", "seconds", "{{minutes}}", "unit", "min"),
			A("notify", "title", "Minuteur", "message", "Les {{minutes}} minutes sont écoulées."),
		}}},
	{Key: "away", Category: tplEssentials, Name: "Je m'absente", Glyph: "lock", Color: "#8E8E93",
		Description: "Met la musique en pause et verrouille le PC. Pratique aussi depuis le téléphone.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("media", "key", "playpause", "repeat", "1"),
			A("system", "command", "lock"),
		}}},

	{Key: "weather", Category: tplEssentials, Name: "Météo du jour", Glyph: "cloud", Color: "#30B0C7",
		Description: "Affiche la météo du moment et du jour pour une ville. Depuis le téléphone, la réponse s'affiche sur le téléphone.",
		Setup:       "Indiquer la ville dans la première étape.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("set_var", "name", "ville", "value", "Paris"),
			A("weather", "city", "{{ville}}", "what", "summary"),
			A("alert", "title", "Météo", "text", "{{résultat}}"),
		}}},
	{Key: "pc-info", Category: tplEssentials, Name: "État du PC", Glyph: "settings", Color: "#8E8E93",
		Description: "Batterie, mémoire, espace disque et adresse IP en un coup d'œil, aussi depuis le téléphone.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			{Type: "system_info", Params: pm("what", "ram", "saveAs", "ram")},
			{Type: "system_info", Params: pm("what", "disk_free", "saveAs", "disque")},
			{Type: "system_info", Params: pm("what", "ip_local", "saveAs", "ip")},
			{Type: "system_info", Params: pm("what", "uptime", "saveAs", "allume")},
			A("alert", "title", "État du PC", "text", "Mémoire utilisée : {{ram}} %\nEspace libre : {{disque}}\nAdresse IP : {{ip}}\nAllumé depuis : {{allume}}"),
		}}},
	{Key: "theme", Category: tplEssentials, Name: "Mode sombre / clair", Glyph: "brightness", Color: "#1C1C1E",
		Description: "Bascule Windows et les applis entre le mode sombre et le mode clair.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("theme", "mode", "toggle")}}},
	{Key: "photos-reduce", Category: tplEssentials, Name: "Réduire des photos", Glyph: "camera", Color: "#AF52DE",
		Description: "Choisir des photos : des copies plus légères (1920 px, JPEG) sont créées à côté, prêtes à envoyer par mail.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("choose_file", "prompt", "Photos à réduire", "mode", "files", "filter", "images"),
			A("image_resize", "path", "{{résultat}}", "width", "1920", "height", "1920", "format", "jpeg", "quality", "85"),
			{Type: "count", Params: pm("text", "{{résultat}}", "what", "items", "saveAs", "n")},
			A("notify", "title", "Photos réduites", "message", "{{n}} copie(s) prête(s) à côté des originaux."),
		}}},

	// ------------------------------------------------------------ PC et iPhone
	{Key: "capture-phone", Category: tplPhone, Phone: true, Name: "Capture vers le téléphone", Glyph: "phone", Color: "#34C759",
		Description: "Sélectionner une zone de l'écran : l'image arrive sur le téléphone, prête à coller dans Messages ou à enregistrer.",
		Setup:       "Sur l'iPhone, le raccourci « Coller depuis le PC » récupère l'image, ou bien la télécommande, rubrique Reçu du PC. Avec ntfy, elle arrive aussi en notification.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("screenshot", "mode", "zone", "folder", "{{images}}\\Captures Declic"),
			A("send_iphone", "what", "file", "path", "{{résultat}}", "notify", "true"),
		}}},
	{Key: "clip-phone", Category: tplPhone, Phone: true, Name: "Presse-papier → téléphone", Glyph: "send", Color: "#30B0C7",
		Description: "Envoie ce qui a été copié sur le PC, texte ou image, sur le téléphone. Un lien s'ouvre en touchant la notification.",
		Setup:       "Pour recevoir une notification : installer l'appli ntfy sur le téléphone et s'abonner au sujet affiché dans l'onglet Téléphone.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("send_iphone", "what", "clipboard", "notify", "true"),
		}}},
	{Key: "dictate", Category: tplPhone, Phone: true, Name: "Dicter sur le PC", Glyph: "mic", Color: "#FF2D55",
		Description: "Sur la télécommande du téléphone, « Dicter sur le PC » : un champ s'ouvre sur le téléphone, la dictée se fait avec le micro du clavier, puis Envoyer. Le texte est tapé sur le PC, là où se trouve le curseur.",
		Setup:       "Rien à régler : la touche apparaît sur la télécommande. Pour dicter sans ouvrir la télécommande, crée sur l'iPhone un raccourci « Dicter le texte » puis « Obtenir le contenu de l'URL » vers l'adresse de ce raccourci (onglet iPhone), méthode POST, corps JSON avec la clé text = Texte dicté.",
		Shortcut: Shortcut{Remote: true, InTray: false, Actions: []Action{
			A("ask", "prompt", "Texte à taper sur le PC :"),
			A("paste_text", "text", "{{résultat}}", "restore", "true"),
		}}},
	{Key: "find-phone", Category: tplPhone, Phone: true, Name: "Où est mon téléphone ?", Glyph: "phone", Color: "#FF9500",
		Description: "Fait sonner une notification urgente sur le téléphone pour le retrouver dans la maison.",
		Setup:       "Nécessite l'appli ntfy sur le téléphone, abonnée au sujet affiché dans l'onglet Téléphone.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("ntfy", "title", "Je suis là !", "message", "Le PC cherche le téléphone.", "priority", "5"),
		}}},
	{Key: "iphone-open", Category: tplPhone, Phone: true, Name: "Ouvrir ce qui arrive du téléphone", Glyph: "upload", Color: "#00C7BE",
		Description: "Ouvre automatiquement chaque photo, vidéo ou document envoyé depuis le téléphone. Les autres fichiers sont seulement montrés dans l'Explorateur, jamais lancés.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "iphone_file"}}, Actions: []Action{
			// Seulement photos, vidéos et documents : un programme reçu n'est jamais lancé.
			A("if", "value", "{{entrée}}", "op", "matches", "compare", `(?i)\.(jpe?g|png|gif|webp|heic|bmp|pdf|mp4|mov|m4v|mp3|m4a|txt|docx?|xlsx?|pptx?)$`),
			A("open", "target", "{{entrée}}"),
			A("else"),
			A("reveal", "path", "{{entrée}}"),
			A("endif"),
		}}},
	{Key: "remote-play", Category: tplPhone, Phone: true, Name: "Lecture / pause", Glyph: "play", Color: "#FF9500",
		Description: "Met en pause ou relance la musique ou la vidéo du PC, depuis le canapé.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("media", "key", "playpause", "repeat", "1")}}},
	{Key: "remote-volup", Category: tplPhone, Phone: true, Name: "Volume +", Glyph: "volume", Color: "#007AFF",
		Description: "Monte le volume du PC de 10 %.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("media", "key", "volup", "repeat", "5")}}},
	{Key: "remote-voldown", Category: tplPhone, Phone: true, Name: "Volume −", Glyph: "mute", Color: "#5856D6",
		Description: "Baisse le volume du PC de 10 %.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("media", "key", "voldown", "repeat", "5")}}},
	{Key: "remote-lock", Category: tplPhone, Phone: true, Name: "Verrouiller le PC", Glyph: "lock", Color: "#8E8E93",
		Description: "Verrouille la session à distance.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("system", "command", "lock")}}},
	{Key: "remote-screen", Category: tplPhone, Phone: true, Name: "Éteindre l'écran", Glyph: "brightness", Color: "#AF52DE",
		Description: "Éteint l'écran sans arrêter ce qui tourne (téléchargement, musique).",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("system", "command", "screenoff")}}},
	{Key: "remote-sleep", Category: tplPhone, Phone: true, Name: "Mettre en veille", Glyph: "power", Color: "#1C1C1E",
		Description: "Met le PC en veille depuis le téléphone.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("system", "command", "sleep")}}},

	{Key: "shutdown-confirm", Category: tplPhone, Phone: true, Name: "Éteindre après accord", Glyph: "power", Color: "#FF3B30",
		Description: "Demande sur le téléphone s'il faut éteindre le PC, et ne l'éteint qu'en cas de réponse Oui. Pratique en fin de téléchargement.",
		Setup:       "Nécessite ntfy sur le téléphone et le Wi-Fi de la maison.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("ask_iphone", "question", "Éteindre le PC maintenant ?", "choices", "Oui\nNon", "timeout", "5", "onTimeout", "stop"),
			A("if", "value", "{{résultat}}", "op", "equals", "compare", "Oui"),
			A("system", "command", "shutdown"),
			A("endif"),
		}}},

	// ------------------------------------------------------------ Travail et études
	{Key: "focus", Category: tplWork, Name: "Concentration 25 min", Glyph: "flag", Color: "#FF3B30",
		Description: "Ferme les applis qui distraient, puis prévient au bout de 25 minutes pour une pause (méthode Pomodoro).",
		Setup:       "Indiquer les applis à fermer dans la première étape.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("kill", "process", "Discord, Spotify"),
			A("notify", "title", "Concentration", "message", "C'est parti pour 25 minutes."),
			A("wait", "seconds", "25", "unit", "min"),
			A("notify", "title", "Pause !", "message", "25 minutes de travail : pause de 5 minutes, debout."),
		}}},
	{Key: "morning", Category: tplWork, Name: "Début de journée", Glyph: "calendar", Color: "#34C759",
		Description: "Ouvre d'un coup les outils de travail : messagerie, agenda, dossier du moment.",
		Setup:       "Remplacer les adresses par ses propres outils (Outlook, Gmail, Notion…).",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("open", "target", "https://mail.google.com"),
			A("open", "target", "https://calendar.google.com"),
			A("open", "target", "{{documents}}"),
			A("notify", "title", "Bonne journée", "message", "Outils de travail ouverts."),
		}}},
	{Key: "replies", Category: tplWork, Name: "Réponses types", Glyph: "chat", Color: "#007AFF",
		Description: "Choisir une phrase dans une liste : elle est tapée là où se trouve le curseur.",
		Setup:       "Remplacer les phrases par les siennes (une par ligne).",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("choose", "prompt", "Réponse à insérer :", "items", "Merci pour votre message, je reviens vers vous rapidement.\nBien reçu, merci !\nJe suis absent, je vous réponds dès mon retour.\nBonne journée,"),
			A("paste_text", "text", "{{résultat}}", "restore", "true"),
		}}},
	{Key: "clock", Category: tplWork, Name: "Pointeuse", Glyph: "recent", Color: "#A2845E",
		Description: "Note l'heure d'arrivée, de pause ou de départ dans un fichier Pointeuse.csv, lisible dans Excel.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("choose", "prompt", "Pointer :", "items", "Arrivée\nPause\nReprise\nDépart"),
			A("file_append", "path", "{{documents}}\\Pointeuse.csv", "text", "{{date}};{{heure}};{{résultat}}", "mode", "append"),
			A("notify", "title", "Pointé", "message", "{{résultat}} à {{heure}}"),
		}}},
	{Key: "mic", Category: tplWork, Name: "Couper le micro en visio", Glyph: "mic", Color: "#FF2D55",
		Description: "Coupe ou rétablit le micro dans Teams (Ctrl+Maj+M). Pour Zoom : Alt+A ; pour Google Meet : Ctrl+D.",
		Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("keys", "combo", "ctrl+shift+m")}}},
	{Key: "ocr-notes", Category: tplWork, Name: "Diapo → mes notes", Glyph: "document", Color: "#5856D6",
		Description: "Sélectionner une zone (diapo, PDF, vidéo de cours) : son texte est ajouté au fichier de notes.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			A("ocr", "source", "zone"),
			A("file_append", "path", "{{documents}}\\Notes de cours.txt", "text", "--- {{date}} {{heure}}\n{{résultat}}", "mode", "append"),
			A("notify", "title", "Ajouté aux notes", "message", "{{résultat}}"),
		}}},
	{Key: "project", Category: tplWork, Name: "Nouveau projet", Glyph: "folder", Color: "#FF9500",
		Description: "Demande un nom et crée un dossier de projet daté, avec ses sous-dossiers, dans Documents › Projets.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			{Type: "ask", Params: pm("prompt", "Nom du projet :", "saveAs", "projet")},
			{Type: "mkdir", Params: pm("path", "{{documents}}\\Projets\\{{date-iso}} {{projet}}", "saveAs", "dossier")},
			A("mkdir", "path", "{{dossier}}\\Documents"),
			A("mkdir", "path", "{{dossier}}\\Médias"),
			A("mkdir", "path", "{{dossier}}\\Exports"),
			A("open", "target", "{{dossier}}"),
		}}},
	{Key: "backup", Category: tplWork, Name: "Sauvegarde du soir", Glyph: "save", Color: "#34C759",
		Description: "Chaque soir à 19 h, compresse un dossier dans une archive datée (Documents › Sauvegardes).",
		Setup:       "Indiquer le dossier à sauvegarder dans le script (par défaut Documents › Travail).",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "time", Time: "19:00", Days: []int{1, 2, 3, 4, 5}}}, Actions: []Action{
			A("run", "shell", "powershell", "script", "$docs = [Environment]::GetFolderPath('MyDocuments')\n$src = Join-Path $docs 'Travail'\nif (-not (Test-Path $src)) { throw \"Dossier introuvable : $src\" }\n$dst = Join-Path $docs 'Sauvegardes'\nNew-Item -ItemType Directory -Force -Path $dst | Out-Null\n$zip = Join-Path $dst ('Travail ' + (Get-Date -Format 'yyyy-MM-dd') + '.zip')\nCompress-Archive -Path (Join-Path $src '*') -DestinationPath $zip -Force\n$zip", "wait", "true", "visible", "false", "timeout", "900"),
			A("notify", "title", "Sauvegarde terminée", "message", "{{résultat}}"),
		}}},

	{Key: "date-rename", Category: tplWork, Name: "Dater des fichiers", Glyph: "calendar", Color: "#5856D6",
		Description: "Choisir des fichiers : la date du jour est ajoutée au début de leur nom (2026-10-10 Devis.pdf), pour les classer dans l'ordre.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			{Type: "date", Params: pm("source", "maintenant", "format", "iso", "saveAs", "jour")},
			A("choose_file", "prompt", "Fichiers à dater", "mode", "files", "filter", "all"),
			A("repeat_each", "list", "{{résultat}}"),
			A("file_info", "path", "{{élément}}", "what", "name"),
			A("file_rename", "path", "{{élément}}", "name", "{{jour}} {{résultat}}", "keepext", "false"),
			A("endrepeat"),
			A("notify", "title", "Fichiers datés", "message", "C'est fait."),
		}}},
	{Key: "invoices", Category: tplWork, Name: "Classer les factures", Glyph: "document", Color: "#34C759",
		Description: "Déplace les PDF dont le nom contient « facture » du dossier Téléchargements vers Documents › Factures › année.",
		Shortcut: Shortcut{InTray: true, Actions: []Action{
			{Type: "date", Params: pm("source", "maintenant", "format", "custom", "pattern", "aaaa", "saveAs", "annee")},
			A("list_folder", "folder", "{{téléchargements}}", "pattern", "*facture*.pdf", "recursive", "true"),
			A("if", "value", "{{résultat}}", "op", "notempty"),
			A("file_copy", "paths", "{{résultat}}", "dest", "{{documents}}\\Factures\\{{annee}}", "mode", "move"),
			{Type: "count", Params: pm("text", "{{résultat}}", "what", "items", "saveAs", "n")},
			A("notify", "title", "Factures classées", "message", "{{n}} facture(s) rangée(s) dans Documents › Factures › {{annee}}."),
			A("else"),
			A("notify", "title", "Factures", "message", "Aucune nouvelle facture dans Téléchargements."),
			A("endif"),
		}}},
	{Key: "journal", Category: tplWork, Name: "Journal de bord", Glyph: "edit", Color: "#A2845E",
		Description: "Le soir, demande ce qui a été fait dans la journée et l'ajoute, daté, à un journal.",
		Shortcut: Shortcut{InTray: true, Remote: true, Triggers: []Trigger{{Type: "time", Time: "18:30", Days: []int{1, 2, 3, 4, 5}, Disabled: true}}, Actions: []Action{
			{Type: "date", Params: pm("source", "maintenant", "format", "long", "saveAs", "jour")},
			A("ask", "prompt", "Qu'est-ce qui a été fait aujourd'hui ?"),
			A("file_append", "path", "{{documents}}\\Journal de bord.txt", "text", "\n## {{jour}}\n{{résultat}}", "mode", "append"),
		}}},

	// ------------------------------------------------------------ Maison et loisirs
	{Key: "game-on", Category: tplHome, Name: "Mode jeu", Glyph: "game", Color: "#FF3B30",
		Description: "Se lance tout seul au démarrage d'un des jeux indiqués : performances maximales et applis gourmandes fermées.",
		Setup:       "Dans l'automatisation, indiquer les jeux (nom du .exe, séparés par des virgules). L'étape « Fermer » est à activer au besoin.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "app_start", Process: ""}}, Actions: []Action{
			A("powerplan", "plan", "performance"),
			{Type: "kill", Params: pm("process", "OneDrive"), Disabled: true},
			A("notify", "title", "Mode jeu", "message", "Performances maximales. Bonne partie !"),
		}}},
	{Key: "game-off", Category: tplHome, Name: "Fin du mode jeu", Glyph: "home", Color: "#34C759",
		Description: "Quand le jeu se ferme, le PC repasse en mode Équilibré.",
		Setup:       "Indiquer les mêmes jeux que pour « Mode jeu ».",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "app_stop", Process: ""}}, Actions: []Action{
			A("powerplan", "plan", "balanced"),
		}}},
	{Key: "night", Category: tplHome, Name: "Extinction de l'écran le soir", Glyph: "brightness", Color: "#1C1C1E",
		Description: "Du dimanche au jeudi à 23 h : un rappel, puis l'écran s'éteint une minute plus tard.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "time", Time: "23:00", Days: []int{7, 1, 2, 3, 4}}}, Actions: []Action{
			A("notify", "title", "Il est 23 h", "message", "L'écran s'éteint dans une minute."),
			A("wait", "seconds", "1", "unit", "min"),
			A("system", "command", "screenoff"),
		}}},
	{Key: "evening", Category: tplHome, Name: "Mode soirée", Glyph: "brightness", Color: "#5856D6",
		Description: "Passe en mode sombre et baisse le volume à 30 %. Lançable depuis le canapé avec le téléphone.",
		Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
			A("theme", "mode", "dark"),
			A("volume", "mode", "set", "level", "30"),
		}}},
	{Key: "dice", Category: tplHome, Name: "Lancer un dé", Glyph: "star", Color: "#FF9500",
		Description: "Tire un nombre de 1 à 6 (ou change les bornes). Le résultat s'affiche aussi sur le téléphone.",
		Shortcut: Shortcut{Remote: true, Actions: []Action{
			A("random", "min", "1", "max", "6"),
			A("alert", "title", "Dé", "text", "🎲 {{résultat}}"),
		}}},
	{Key: "wol", Category: tplHome, Name: "Allumer l'autre PC", Glyph: "power", Color: "#34C759",
		Description: "Allume un autre ordinateur de la maison à distance (Wake-on-LAN), par exemple depuis le téléphone.",
		Setup:       "Indiquer l'adresse MAC de l'autre PC et activer le Wake-on-LAN dans son BIOS.",
		Shortcut:    Shortcut{Remote: true, Actions: []Action{A("wol", "mac", "", "broadcast", "255.255.255.255")}}},
	{Key: "usb-backup", Category: tplHome, Name: "Photos sur clé USB", Glyph: "save", Color: "#00C7BE",
		Description: "Quand une clé USB est branchée, propose d'y copier les photos (Images) dans un dossier daté.",
		Shortcut: Shortcut{Triggers: []Trigger{{Type: "usb"}}, Actions: []Action{
			{Type: "choose", Params: pm("prompt", "Clé USB branchée : copier les photos dessus ?", "items", "Oui, copier\nNon merci", "saveAs", "choix")},
			A("condition", "value", "{{choix}}", "op", "contains", "compare", "Oui"),
			A("run", "shell", "powershell", "script", "$dst = Join-Path '{{entrée}}' ('Photos ' + (Get-Date -Format 'yyyy-MM-dd'))\nCopy-Item -Path (Join-Path ([Environment]::GetFolderPath('MyPictures')) '*') -Destination $dst -Recurse -Force\n$dst", "wait", "true", "visible", "false", "timeout", "1800"),
			A("notify", "title", "Copie terminée", "message", "{{résultat}}"),
		}}},
}

// Raccourcis installés au tout premier lancement.
var starterTemplates = []string{"capture-phone", "clip-phone", "ocr", "remote-play", "remote-lock", "remote-screen"}

func findTemplate(key string) (Template, bool) {
	for _, t := range templates {
		if t.Key == key {
			return t, true
		}
	}
	return Template{}, false
}

func templateShortcut(t Template) *Shortcut {
	sc := clone(&t.Shortcut)
	sc.ID = newID()
	sc.Name = T(t.Name)
	// Les textes affichés par le raccourci (notifications, questions…) dans la langue de l'appli.
	for i := range sc.Actions {
		for k, v := range sc.Actions[i].Params {
			switch k {
			case "title", "message", "text", "prompt", "items", "question":
				v = T(v)
			}
			sc.Actions[i].Params[k] = localVars(v)
		}
	}
	sc.Glyph = t.Glyph
	sc.Color = t.Color
	if sc.States != nil {
		if len(sc.States.States) == 0 {
			if src := findSource(sc.States.Source); src != nil {
				sc.States.States = append([]BtnState(nil), src.Defaults...)
			}
		}
		for i := range sc.States.States {
			sc.States.States[i].Name = T(sc.States.States[i].Name)
		}
	}
	sc.Template = t.Key
	normalize(sc)
	return sc
}
