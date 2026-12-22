package main

// Modèles de la galerie : outils de l'écran (QR code, film, floutage), scènes
// de bureau, bac à ingrédients, notifications, soleil, manette.

func init() {
	templates = append(templates,
		// ------------------------------------------------------------ Fenêtres et écrans
		Template{Key: "scene-save", Category: tplScreen, Name: "Enregistrer mon bureau", Glyph: "home", Color: "#34C759",
			Description: "Retient les applis ouvertes, leur place, le volume et la sortie audio. À lancer une fois tout bien disposé.",
			Shortcut: Shortcut{Actions: []Action{
				A("scene", "op", "save", "name", "Travail"),
				A("notify", "title", "Scène enregistrée", "message", "Travail"),
			}}},
		Template{Key: "scene-restore", Category: tplScreen, Name: "Remettre mon bureau", Glyph: "home", Color: "#007AFF",
			Description: "Rouvre les applis fermées et remet chaque fenêtre à sa place, avec le son d'alors.",
			Setup:       "Lancer d'abord « Enregistrer mon bureau », ou enregistrer la scène depuis l'étape.",
			Shortcut:    Shortcut{InTray: true, Remote: true, Actions: []Action{A("scene", "op", "restore", "name", "Travail")}}},
		Template{Key: "screen-qr", Category: tplScreen, Name: "Lire le QR code à l'écran", Glyph: "search", Color: "#5856D6",
			Description: "Trouve le QR code affiché, le copie et montre ce qu'il contient. Rien n'est envoyé sur Internet.",
			Shortcut: Shortcut{Actions: []Action{
				A("qr_read", "source", "screen"),
				A("clipboard_set", "text", "{{résultat}}"),
				A("notify", "title", "QR code copié", "message", "{{résultat}}"),
			}}},
		Template{Key: "screen-gif", Category: tplScreen, Name: "GIF de la fenêtre (8 s)", Glyph: "record", Color: "#FF3B30",
			Description: "Filme la fenêtre active pendant huit secondes et ouvre le dossier : parfait pour montrer un bug.",
			Shortcut: Shortcut{Actions: []Action{
				A("screen_record", "op", "timed", "format", "gif", "area", "window", "seconds", "8"),
				A("open", "target", "{{vidéos}}\\Captures Declic"),
			}}},
		Template{Key: "screen-blur", Category: tplScreen, Name: "Capture sans infos privées", Glyph: "edit", Color: "#FF9500",
			Description: "Capture une zone, masque les e-mails, numéros et adresses IP reconnus, puis copie l'image.",
			Setup:       "Relire l'image avant de la partager : ce qui est mal lu peut rester visible.",
			Shortcut: Shortcut{Actions: []Action{
				A("screenshot", "mode", "zone"),
				A("image_blur", "what", "private", "how", "black"),
				A("open", "target", "{{résultat}}"),
			}}},
		// ------------------------------------------------------------ Travail et études
		Template{Key: "basket-send", Category: tplWork, Name: "Le bac → téléphone", Glyph: "send", Color: "#30B0C7",
			Description: "Envoie sur le téléphone tous les fichiers déposés dans le bac, puis le vide.",
			Setup:       "Activer « Bac à ingrédients » dans Réglages › Fonctionnalités.",
			Shortcut: Shortcut{Actions: []Action{
				A("basket", "op", "take", "kind", "file"),
				A("send_iphone", "what", "file", "path", "{{résultat}}"),
			}}},
		// ------------------------------------------------------------ Automatismes
		Template{Key: "auto-sunset", Category: tplAuto, Name: "Au coucher du soleil → thème sombre", Glyph: "moon", Color: "#5856D6",
			Description: "Windows passe en sombre quand la nuit tombe, à l'heure de sa ville.",
			Setup:       "Indiquer la ville dans l'automatisation.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "sun", Op: "set", Match: "Paris"}}, Actions: []Action{
				A("theme", "mode", "dark"),
			}}},
		Template{Key: "auto-page", Category: tplAuto, Name: "Page web qui change → prévenir", Glyph: "globe", Color: "#007AFF",
			Description: "Regarde une page toutes les heures et prévient quand elle change : retour en stock, résultats, annonces.",
			Setup:       "Remplacer l'adresse de la page dans l'automatisation.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "web_page", Match: "https://example.com", Level: 60}}, Actions: []Action{
				A("notify", "title", "La page a changé", "message", "{{entrée}}"),
			}}},
		Template{Key: "auto-pad-shot", Category: tplAuto, Name: "Manette → capture d'écran", Glyph: "game", Color: "#FF2D55",
			Description: "Back + Start tenus ensemble : une capture, sans lâcher la manette.",
			Shortcut: Shortcut{Triggers: []Trigger{{Type: "gamepad", Match: "back+start"}}, Actions: []Action{
				A("screenshot", "mode", "full"),
			}}},
	)
}
