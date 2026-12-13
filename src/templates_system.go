package main

// Modèles « système » : ils montrent ce que les nouvelles étapes et les
// nouveaux déclencheurs permettent (sortie audio, fenêtres, écran, minuteurs,
// attente, Internet, lecture en cours).

const tplScreen = "Fenêtres et écrans"

func init() {
	// La nouvelle catégorie vient après « PC et Windows ».
	cats := []string{}
	for _, c := range templateCategories {
		cats = append(cats, c)
		if c == tplPC {
			cats = append(cats, tplScreen)
		}
	}
	templateCategories = cats

	templates = append(templates,
		// ------------------------------------------------------------ Boutons à états
		stateTpl("state-audio-out", "Sortie audio", "headphone", "#5856D6", "audio_out", "Passe du casque aux enceintes (et aux autres sorties branchées). La touche affiche celle qui joue."),

		// ------------------------------------------------------------ Musique et vidéo
		Template{Key: "audio-next", Category: tplMedia, Name: "Casque ↔ enceintes", Glyph: "headphone", Color: "#5856D6",
			Description: "Change la sortie audio de Windows d'un appui, sans ouvrir les réglages. Une notification dit laquelle joue.",
			Setup:       "Facultatif : dans l'étape, écrire les sorties à alterner (ex. Casque, Enceintes) pour ignorer les autres.",
			Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
				A("audio_device", "op", "next_out"),
				A("notify", "title", "Sortie audio", "message", "{{résultat}}"),
			}}},
		Template{Key: "audio-mic-next", Category: tplMedia, Name: "Changer de micro", Glyph: "mic", Color: "#34C759",
			Description: "Passe au micro suivant (casque, webcam, micro de table) et dit lequel est actif.",
			Shortcut: Shortcut{Remote: true, Actions: []Action{
				A("audio_device", "op", "next_in"),
				A("notify", "title", "Micro", "message", "{{résultat}}"),
			}}},
		Template{Key: "media-duck", Category: tplMedia, Name: "Baisser la musique seulement", Glyph: "volume", Color: "#FF2D55",
			Description: "Met la musique à 20 % sans toucher au reste (jeu, appel, vidéo). Un second raccourci peut la remonter.",
			Setup:       "Dans l'étape, choisir l'appli qui joue la musique (spotify, chrome…).",
			Shortcut: Shortcut{Remote: true, Actions: []Action{
				A("app_volume", "app", "spotify", "op", "set", "level", "20"),
			}}},
		Template{Key: "media-copy-track", Category: tplMedia, Name: "Copier le morceau en cours", Glyph: "music", Color: "#FF2D55",
			Description: "Copie « Artiste – Titre » de ce qui joue, pour le coller dans un message ou une recherche.",
			Shortcut: Shortcut{Remote: true, Actions: []Action{
				A("media_info", "what", "both"),
				A("clipboard_set", "text", "{{résultat}}"),
				A("notify", "title", "Copié", "message", "{{résultat}}"),
			}}},
		Template{Key: "media-log", Category: tplMedia, Name: "Journal des morceaux écoutés", Glyph: "music", Color: "#AF52DE",
			Description: "À chaque changement de morceau, une notification discrète avec l'artiste et le titre.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "media_change"}}, Actions: []Action{
				A("notify", "title", "En lecture", "message", "{{entrée}}"),
			}}},

		// ------------------------------------------------------------ Fenêtres et écrans
		Template{Key: "win-left", Category: tplScreen, Name: "Fenêtre à gauche", Glyph: "copy", Color: "#007AFF",
			Description: "Range la fenêtre active sur la moitié gauche de l'écran. À associer à un raccourci clavier.",
			Shortcut:    Shortcut{Actions: []Action{A("window_place", "op", "left")}}},
		Template{Key: "win-right", Category: tplScreen, Name: "Fenêtre à droite", Glyph: "copy", Color: "#007AFF",
			Description: "Range la fenêtre active sur la moitié droite de l'écran.",
			Shortcut:    Shortcut{Actions: []Action{A("window_place", "op", "right")}}},
		Template{Key: "win-center", Category: tplScreen, Name: "Fenêtre au centre, taille confortable", Glyph: "view", Color: "#5AC8FA",
			Description: "Met la fenêtre active en 1280 × 800 au milieu de l'écran : pratique sur un écran très large.",
			Shortcut:    Shortcut{Actions: []Action{A("window_place", "op", "resize", "size", "1280x800")}}},
		Template{Key: "win-other-screen", Category: tplScreen, Name: "Envoyer sur l'autre écran", Glyph: "view", Color: "#5856D6",
			Description: "Déplace la fenêtre active sur l'écran suivant.",
			Shortcut:    Shortcut{Remote: true, Actions: []Action{A("window_place", "op", "next_monitor")}}},
		Template{Key: "win-duo", Category: tplScreen, Name: "Deux applis côte à côte", Glyph: "copy", Color: "#34C759",
			Description: "Ouvre deux applis et les range moitié-moitié : un espace de travail en un geste.",
			Setup:       "Remplacer le navigateur et le Bloc-notes par les deux applis voulues (dans les quatre étapes).",
			Shortcut: Shortcut{InTray: true, Actions: []Action{
				A("open", "target", "msedge"),
				A("open", "target", "notepad"),
				A("wait_for", "what", "app_open", "target", "notepad", "timeout", "15"),
				A("wait", "seconds", "1"),
				A("window_place", "op", "left", "process", "msedge"),
				A("window_place", "op", "right", "process", "notepad"),
			}}},
		Template{Key: "screen-hz-max", Category: tplScreen, Name: "Écran au maximum de Hz", Glyph: "game", Color: "#FF3B30",
			Description: "Passe l'écran principal à sa fréquence la plus haute (144, 165, 240 Hz…) avant de jouer.",
			Shortcut: Shortcut{Remote: true, Actions: []Action{
				A("display_mode", "op", "hz_max"),
				A("notify", "title", "Écran", "message", "{{résultat}}"),
			}}},
		Template{Key: "screen-hz-battery", Category: tplScreen, Name: "Sur batterie → 60 Hz", Glyph: "power", Color: "#34C759",
			Description: "PC portable : au débranchement du chargeur, l'écran passe à sa fréquence la plus basse pour tenir plus longtemps.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "power_battery"}}, Actions: []Action{
				A("display_mode", "op", "hz_min"),
			}}},
		Template{Key: "screen-hz-ac", Category: tplScreen, Name: "Chargeur branché → Hz au maximum", Glyph: "power", Color: "#007AFF",
			Description: "PC portable : au branchement du chargeur, l'écran retrouve sa fréquence la plus haute.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "power_ac"}}, Actions: []Action{
				A("display_mode", "op", "hz_max"),
			}}},
		Template{Key: "screen-dim", Category: tplScreen, Name: "Luminosité du soir", Glyph: "brightness", Color: "#FF9500",
			Description: "À 21 h, la luminosité descend à 30 % (PC portable, et écrans externes qui acceptent le réglage).",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "time", Time: "21:00"}}, Actions: []Action{
				A("brightness", "op", "set", "level", "30"),
			}}},
		Template{Key: "screen-pipette", Category: tplScreen, Name: "Pipette à couleur", Glyph: "brightness", Color: "#FF2D55",
			Description: "Copie la couleur (#RRGGBB) du point sous la souris. À associer à un raccourci clavier.",
			Shortcut: Shortcut{Actions: []Action{
				A("pixel_color"),
				A("clipboard_set", "text", "{{résultat}}"),
				A("notify", "title", "Couleur copiée", "message", "{{résultat}}"),
			}}},
		Template{Key: "desk-next", Category: tplScreen, Name: "Bureau virtuel suivant", Glyph: "view", Color: "#8E8E93",
			Description: "Passe au bureau virtuel suivant de Windows : un bureau pour le travail, un pour le reste.",
			Shortcut:    Shortcut{Remote: true, Actions: []Action{A("virtual_desktop", "op", "next")}}},

		// ------------------------------------------------------------ Travail et études
		Template{Key: "focus-pomodoro", Category: tplWork, Name: "Pomodoro 25 minutes", Glyph: "recent", Color: "#FF3B30",
			Description: "Lance 25 minutes de concentration : une notification sonne à la fin. Le minuteur se voit (et s'annule) dans la page Automatisations.",
			Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
				A("timer", "when", "in", "amount", "25", "unit", "min", "title", "Pomodoro terminé", "message", "Cinq minutes de pause."),
				A("notify", "title", "Pomodoro", "message", "C'est parti pour 25 minutes."),
			}}},
		Template{Key: "focus-timer", Category: tplWork, Name: "Minuteur rapide", Glyph: "recent", Color: "#FF9500",
			Description: "Demande un nombre de minutes, puis prévient quand le temps est écoulé. Depuis le téléphone aussi.",
			Shortcut: Shortcut{InTray: true, Remote: true, Actions: []Action{
				A("ask", "prompt", "Combien de minutes ?", "default", "10"),
				A("timer", "when", "in", "amount", "{{résultat}}", "unit", "min", "title", "Minuteur terminé", "message", "Le temps est écoulé."),
			}}},
		Template{Key: "focus-break", Category: tplWork, Name: "Pause toutes les heures", Glyph: "recent", Color: "#34C759",
			Description: "Toutes les 60 minutes devant le PC, un rappel de se lever et de regarder au loin.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "interval", Level: 60}}, Actions: []Action{
				A("notify", "title", "Pause", "message", "Une heure d'écran : quelques pas et un regard au loin."),
			}}},
		Template{Key: "work-type-clip", Category: tplWork, Name: "Taper le presse-papier", Glyph: "keyboard", Color: "#5856D6",
			Description: "Tape le texte copié touche par touche, là où le collage est refusé (bureau à distance, certains formulaires).",
			Setup:       "Lui associer un raccourci clavier : le texte est tapé dans la fenêtre active, 2 secondes après.",
			Shortcut: Shortcut{Actions: []Action{
				A("wait", "seconds", "2"),
				A("type_text", "text", "{{presse-papier}}"),
			}}},

		// ------------------------------------------------------------ Automatismes
		Template{Key: "auto-headset-audio", Category: tplAuto, Name: "Casque connecté → sortie audio", Glyph: "headphone", Color: "#5856D6",
			Description: "Quand le casque Bluetooth se connecte, Windows bascule le son dessus (ce qu'il oublie parfois), volume à 40 %.",
			Setup:       "Dans l'automatisation, toucher « Détecter » puis connecter le casque ; écrire le même nom dans l'étape « Sortie audio ».",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "device_on"}}, Actions: []Action{
				A("wait", "seconds", "3"),
				{Type: "audio_device", Params: pm("op", "set_out", "device", "Casque"), OnError: "continue"},
				A("volume", "mode", "set", "level", "40"),
			}}},
		Template{Key: "auto-wake", Category: tplAuto, Name: "Sortie de veille → tout relancer", Glyph: "refresh", Color: "#007AFF",
			Description: "Au réveil du PC, attend le retour d'Internet puis rouvre ce qui doit l'être (ici la messagerie).",
			Setup:       "Remplacer l'adresse par l'appli ou le site à rouvrir.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "wake"}}, Actions: []Action{
				A("wait_for", "what", "online", "timeout", "60", "onTimeout", "stop"),
				A("open", "target", "https://mail.google.com"),
			}}},
		Template{Key: "auto-offline", Category: tplAuto, Name: "Internet perdu / revenu", Glyph: "wifioff", Color: "#FF3B30",
			Description: "Une notification quand la connexion tombe. Le modèle jumeau « Internet revenu » se crée en changeant l'automatisation.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "offline"}}, Actions: []Action{
				A("notify", "title", "Connexion perdue", "message", "Internet ne répond plus."),
			}}},
		Template{Key: "auto-game-focus", Category: tplAuto, Name: "Jeu au premier plan → musique en sourdine", Glyph: "game", Color: "#AF52DE",
			Description: "Quand le jeu passe au premier plan, la musique descend à 15 % ; le son du jeu ne bouge pas.",
			Setup:       "Dans l'automatisation, choisir le jeu ; dans l'étape, l'appli qui joue la musique.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "app_focus"}}, Actions: []Action{
				A("app_volume", "app", "spotify", "op", "set", "level", "15"),
			}}},
		Template{Key: "auto-battery-full", Category: tplAuto, Name: "Batterie chargée → débrancher", Glyph: "power", Color: "#34C759",
			Description: "PC portable : une notification à 80 % de charge, pour ménager la batterie.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "battery_full", Level: 80}}, Actions: []Action{
				A("notify", "title", "Batterie à {{entrée}} %", "message", "Le chargeur peut être débranché."),
			}}},

		// ------------------------------------------------------------ PC et Windows
		Template{Key: "pc-confirm-off", Category: tplPC, Name: "Éteindre, après confirmation", Glyph: "power", Color: "#FF3B30",
			Description: "Demande « Éteindre le PC ? » avant de le faire : sans risque sur la télécommande.",
			Shortcut: Shortcut{Remote: true, Actions: []Action{
				A("confirm", "prompt", "Éteindre le PC ?", "stop", "true"),
				A("system", "command", "shutdown"),
			}}},
		Template{Key: "pc-windows-pick", Category: tplPC, Name: "Aller à une fenêtre", Glyph: "search", Color: "#007AFF",
			Description: "Affiche les fenêtres ouvertes ; celle choisie passe au premier plan.",
			Shortcut: Shortcut{Actions: []Action{
				A("window_list"),
				A("choose", "prompt", "Quelle fenêtre ?", "items", "{{résultat}}"),
				A("regex", "text", "{{résultat}}", "pattern", `^(.+?) — `, "what", "group", "group", "1"),
				A("window", "op", "focus_app", "process", "{{résultat}}"),
			}}},

		// ------------------------------------------------------------ Texte et web
		Template{Key: "text-sha256", Category: tplText, Name: "Empreinte SHA-256 du presse-papier", Glyph: "code", Color: "#8E8E93",
			Description: "Calcule l'empreinte SHA-256 du texte copié et la copie : pour vérifier un téléchargement ou un mot de passe.",
			Shortcut: Shortcut{Actions: []Action{
				A("encode", "text", "{{presse-papier}}", "mode", "sha256"),
				A("clipboard_set", "text", "{{résultat}}"),
				A("notify", "title", "Empreinte copiée", "message", "{{résultat}}"),
			}}},
		Template{Key: "text-extract-mails", Category: tplText, Name: "Extraire les adresses mail", Glyph: "mail", Color: "#007AFF",
			Description: "Récupère toutes les adresses mail du texte copié, une par ligne, et les copie.",
			Shortcut: Shortcut{Actions: []Action{
				A("regex", "text", "{{presse-papier}}", "pattern", `[\w.+-]+@[\w-]+(\.[\w-]+)+`, "what", "all"),
				A("clipboard_set", "text", "{{résultat}}"),
				A("notify", "title", "Adresses copiées", "message", "{{résultat}}"),
			}}},
	)
}
