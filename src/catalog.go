package main

// Catalogue des étapes : logique, listes, fichiers, images, Windows, web, iPhone.

const (
	catLogic  = "Logique"
	catData   = "Listes et données"
	catFiles  = "Fichiers"
	catImages = "Images et captures"
	catPhone  = "Téléphone"
	catHidden = "" // marqueurs de blocs, insérés automatiquement
)

var unitOptions = opts("min", "minutes", "h", "heures", "d", "jours", "w", "semaines", "m", "mois", "y", "années")

var catalogMore = []ActionDef{
	// ------------------------------------------------------------ Logique
	{Type: "if", Name: "Si", Category: catLogic, Glyph: "flag",
		Description: "Exécute des étapes seulement si une condition est remplie, et d'autres sinon.",
		Summary:     "{value} {op} {compare}",
		Fields: []Field{
			{Key: "value", Label: "Valeur", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "op", Label: "Condition", Kind: "select", Default: "notempty", Options: condOptions},
			{Key: "compare", Label: "Comparer à", Kind: "text", Template: true},
		}},
	{Type: "else", Name: "Sinon", Category: catHidden, Glyph: "flag"},
	{Type: "endif", Name: "Fin si", Category: catHidden, Glyph: "flag"},
	{Type: "repeat", Name: "Répéter", Category: catLogic, Glyph: "refresh",
		Description: "Répète des étapes un certain nombre de fois. Le numéro du tour est dans {{indice}}.",
		Produces:    true, Summary: "{count} fois",
		Fields: []Field{{Key: "count", Label: "Nombre de fois", Kind: "text", Template: true, Default: "3"}}},
	{Type: "repeat_each", Name: "Répéter avec chaque élément", Category: catLogic, Glyph: "sync",
		Description: "Répète des étapes pour chaque ligne d'une liste (fichiers, lignes de texte…). L'élément en cours est dans {{élément}}.",
		Produces:    true, Summary: "{list}",
		Fields: []Field{{Key: "list", Label: "Liste (une ligne par élément)", Kind: "text", Template: true, Default: "{{résultat}}"}}},
	{Type: "repeat_while", Name: "Répéter tant que", Category: catLogic, Glyph: "refresh",
		Description: "Répète des étapes tant qu'une condition reste vraie (1 000 tours au plus). Le numéro du tour est dans {{indice}}. Avec « Attendre », cela surveille quelque chose.",
		Summary:     "{value} {op} {compare}",
		Fields: []Field{
			{Key: "value", Label: "Valeur", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "op", Label: "Condition", Kind: "select", Default: "notempty", Options: condOptions},
			{Key: "compare", Label: "Comparer à", Kind: "text", Template: true},
		}},
	{Type: "endrepeat", Name: "Fin de la répétition", Category: catHidden, Glyph: "refresh"},
	{Type: "menu", Name: "Menu", Category: catLogic, Glyph: "chat",
		Description: "Propose plusieurs choix ; chacun a ses propres étapes. Depuis le téléphone, le texte envoyé choisit directement.",
		Summary:     "« {prompt} »",
		Fields:      []Field{{Key: "prompt", Label: "Question", Kind: "text", Template: true, Default: "Que faire ?"}}},
	{Type: "menu_case", Name: "Choix", Category: catHidden, Glyph: "chat",
		Fields: []Field{{Key: "label", Label: "Intitulé", Kind: "text", Default: "Choix"}}},
	{Type: "endmenu", Name: "Fin du menu", Category: catHidden, Glyph: "chat"},
	{Type: "stop", Name: "Arrêter le raccourci", Category: catLogic, Glyph: "delete",
		Description: "Arrête le raccourci ici. Le texte indiqué devient le résultat (affiché sur le téléphone s'il a lancé le raccourci).",
		Summary:     "{text}",
		Fields:      []Field{{Key: "text", Label: "Résultat (facultatif)", Kind: "text", Template: true}}},
	{Type: "set_var", Name: "Définir une variable", Category: catLogic, Glyph: "edit",
		Description: "Garde une valeur sous un nom, à réutiliser plus loin avec {{nom}}.",
		Summary:     "{name} = {value}",
		Fields: []Field{
			{Key: "name", Label: "Nom", Kind: "text", Placeholder: "total"},
			{Key: "value", Label: "Valeur", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "keep", Label: "Garder la valeur (autres raccourcis, widget « Variable »)", Kind: "bool"},
		}},
	{Type: "append_var", Name: "Ajouter à une variable", Category: catLogic, Glyph: "edit",
		Description: "Ajoute une ligne à une variable : pratique pour construire une liste dans une répétition.",
		Summary:     "{name} += {value}",
		Fields: []Field{
			{Key: "name", Label: "Nom", Kind: "text", Placeholder: "liste"},
			{Key: "value", Label: "Valeur", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "keep", Label: "Garder la valeur (autres raccourcis, widget « Variable »)", Kind: "bool"},
		}},
	{Type: "calc", Name: "Calculer", Category: catLogic, Glyph: "code",
		Description: "Calcule une expression : + − × ÷ % ^ et parenthèses. Les variables sont acceptées.",
		Produces:    true, Summary: "{expr}",
		Fields: []Field{
			{Key: "expr", Label: "Calcul", Kind: "text", Template: true, Placeholder: "({{prix}} * 1,2) + 5"},
			{Key: "decimals", Label: "Décimales", Kind: "select", Default: "auto", Options: opts("auto", "Automatique", "0", "0", "1", "1", "2", "2", "3", "3")},
			{Key: "sep", Label: "Séparateur décimal", Kind: "select", Default: "comma", Options: opts("comma", "Virgule", "dot", "Point")},
		}},
	{Type: "random", Name: "Nombre aléatoire", Category: catLogic, Glyph: "sync",
		Description: "Tire un nombre entier au hasard entre deux bornes.", Produces: true, Summary: "{min} à {max}",
		Fields: []Field{
			{Key: "min", Label: "Minimum", Kind: "text", Template: true, Default: "1"},
			{Key: "max", Label: "Maximum", Kind: "text", Template: true, Default: "6"},
		}},
	{Type: "date", Name: "Date et heure", Category: catLogic, Glyph: "calendar",
		Description: "Donne la date du moment ou d'un texte, décalée si besoin, dans le format voulu.",
		Produces:    true, Summary: "{source} {format}",
		Fields: []Field{
			{Key: "source", Label: "Date", Kind: "text", Template: true, Default: "maintenant", Help: "« maintenant », « demain », 25/12/2026, 2026-12-25 14:30…"},
			{Key: "add", Label: "Décaler de", Kind: "text", Template: true, Default: "0"},
			{Key: "unit", Label: "Unité", Kind: "select", Default: "d", Options: unitOptions},
			{Key: "format", Label: "Format", Kind: "select", Default: "short", Options: opts("short", "25/12/2026", "long", "vendredi 25 décembre 2026", "datetime", "25/12/2026 14:30", "time", "14:30", "iso", "2026-12-25", "file", "2026-12-25 14-30-00 (noms de fichiers)", "custom", "Personnalisé")},
			{Key: "pattern", Label: "Format personnalisé", Kind: "text", Placeholder: "jjjj jj mmmm aaaa à hh:mn", Help: "jjjj = jour, jj, mmmm = mois, mm, aaaa, aa, hh, mn, ss"},
		}},
	{Type: "comment", Name: "Commentaire", Category: catLogic, Glyph: "document",
		Description: "Une note pour expliquer le raccourci. Ne fait rien.", Summary: "{text}",
		Fields: []Field{{Key: "text", Label: "Texte", Kind: "textarea"}}},

	// ------------------------------------------------------------ Listes et données
	{Type: "split", Name: "Découper le texte", Category: catData, Glyph: "copy",
		Description: "Transforme un texte en liste (une ligne par élément).", Produces: true, Summary: "par {sep}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "sep", Label: "Séparateur", Kind: "select", Default: "comma", Options: opts("lines", "Retours à la ligne", "comma", "Virgules", "semicolon", "Points-virgules", "space", "Espaces", "custom", "Personnalisé")},
			{Key: "custom", Label: "Séparateur personnalisé", Kind: "text"},
		}},
	{Type: "join", Name: "Combiner la liste", Category: catData, Glyph: "copy",
		Description: "Réunit les lignes d'une liste en un seul texte.", Produces: true, Summary: "avec {sep}",
		Fields: []Field{
			{Key: "list", Label: "Liste", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "sep", Label: "Séparateur", Kind: "select", Default: "comma", Options: opts("comma", "Virgule et espace", "space", "Espace", "lines", "Retour à la ligne", "custom", "Personnalisé")},
			{Key: "custom", Label: "Séparateur personnalisé", Kind: "text"},
		}},
	{Type: "list_item", Name: "Élément de la liste", Category: catData, Glyph: "flag",
		Description: "Prend le premier, le dernier, un élément au hasard ou le n-ième.", Produces: true, Summary: "{which}",
		Fields: []Field{
			{Key: "list", Label: "Liste", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "which", Label: "Élément", Kind: "select", Default: "first", Options: opts("first", "Le premier", "last", "Le dernier", "random", "Au hasard", "index", "Le numéro…")},
			{Key: "index", Label: "Numéro (1 = premier)", Kind: "text", Template: true, Default: "1"},
		}},
	{Type: "list_ops", Name: "Trier ou filtrer la liste", Category: catData, Glyph: "sync",
		Description: "Trie, inverse, mélange ou retire les doublons.", Produces: true, Summary: "{op}",
		Fields: []Field{
			{Key: "list", Label: "Liste", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "op", Label: "Opération", Kind: "select", Default: "sort_az", Options: opts("sort_az", "Trier de A à Z", "sort_za", "Trier de Z à A", "sort_num", "Trier les nombres", "reverse", "Inverser", "unique", "Retirer les doublons", "shuffle", "Mélanger")},
		}},
	{Type: "count", Name: "Compter", Category: catData, Glyph: "code",
		Description: "Compte les éléments d'une liste, les mots ou les caractères.", Produces: true, Summary: "{what}",
		Fields: []Field{
			{Key: "text", Label: "Texte ou liste", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "what", Label: "Compter", Kind: "select", Default: "items", Options: opts("items", "Les éléments (lignes)", "words", "Les mots", "chars", "Les caractères")},
		}},
	{Type: "json_get", Name: "Lire une donnée JSON", Category: catData, Glyph: "code",
		Description: "Extrait une valeur d'une réponse d'API (JSON), par exemple current.temperature ou items.0.name.",
		Produces:    true, Summary: "{path}",
		Fields: []Field{
			{Key: "text", Label: "JSON", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "path", Label: "Chemin", Kind: "text", Placeholder: "items.0.name"},
		}},

	// ------------------------------------------------------------ Interaction
	{Type: "alert", Name: "Afficher le résultat", Category: catInter, Glyph: "chat",
		Description: "Affiche un texte dans une fenêtre. Lancé depuis le téléphone, le texte s'affiche sur le téléphone.",
		Summary:     "{text}",
		Fields: []Field{
			{Key: "title", Label: "Titre", Kind: "text", Template: true, Default: "Declic"},
			{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"},
		}},
	{Type: "speak", Name: "Lire à voix haute", Category: catInter, Glyph: "volume",
		Description: "Le PC lit le texte avec la voix de Windows.", Summary: "{text}",
		Fields: []Field{{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"}}},

	// ------------------------------------------------------------ Fichiers
	{Type: "file_copy", Name: "Copier ou déplacer", Category: catFiles, Glyph: "copy",
		Description: "Copie ou déplace des fichiers ou dossiers. Rien n'est jamais écrasé : un nom libre est choisi.",
		Produces:    true, Summary: "{mode} vers {dest}",
		Fields: []Field{
			{Key: "paths", Label: "Fichiers (un par ligne)", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "dest", Label: "Dossier de destination", Kind: "text", Template: true, Placeholder: "{{documents}}\\Classement"},
			{Key: "mode", Label: "Opération", Kind: "select", Default: "copy", Options: opts("copy", "Copier", "move", "Déplacer")},
		}},
	{Type: "file_rename", Name: "Renommer", Category: catFiles, Glyph: "edit",
		Description: "Renomme un fichier ou un dossier. Si le nom est pris, un numéro est ajouté.",
		Produces:    true, Summary: "→ {name}",
		Fields: []Field{
			{Key: "path", Label: "Fichier", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "name", Label: "Nouveau nom", Kind: "text", Template: true, Placeholder: "Facture {{date}}"},
			{Key: "keepext", Label: "Garder l'extension (.pdf, .jpg…)", Kind: "bool", Default: "true"},
		}},
	{Type: "file_trash", Name: "Mettre à la Corbeille", Category: catFiles, Glyph: "delete",
		Description: "Envoie des fichiers à la Corbeille de Windows (récupérables). Jamais de suppression définitive.",
		Summary:     "{paths}",
		Fields:      []Field{{Key: "paths", Label: "Fichiers (un par ligne)", Kind: "textarea", Template: true, Default: "{{résultat}}"}}},
	{Type: "mkdir", Name: "Créer un dossier", Category: catFiles, Glyph: "folder",
		Description: "Crée un dossier (et ses dossiers parents). Son chemin devient le résultat.", Produces: true, Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "Dossier", Kind: "text", Template: true, Placeholder: "{{documents}}\\Projets\\{{date-iso}}"}}},
	{Type: "list_folder", Name: "Lister un dossier", Category: catFiles, Glyph: "folder",
		Description: "Donne la liste des fichiers d'un dossier (un chemin par ligne), à utiliser avec « Répéter avec chaque élément ».",
		Produces:    true, Summary: "{folder} {pattern}",
		Fields: []Field{
			{Key: "folder", Label: "Dossier", Kind: "text", Template: true, Default: "{{téléchargements}}"},
			{Key: "pattern", Label: "Filtre", Kind: "text", Placeholder: "*.pdf; *.jpg (vide = tout)"},
			{Key: "recursive", Label: "Inclure les sous-dossiers", Kind: "bool", Default: "false"},
			{Key: "sort", Label: "Ordre", Kind: "select", Default: "name", Options: opts("name", "Par nom", "newest", "Plus récents d'abord", "oldest", "Plus anciens d'abord")},
			{Key: "limit", Label: "Maximum (0 = tous)", Kind: "number", Default: "0"},
		}},
	{Type: "file_info", Name: "Infos d'un fichier", Category: catFiles, Glyph: "document",
		Description: "Nom, extension, taille, date de modification ou dossier d'un fichier.", Produces: true, Summary: "{what}",
		Fields: []Field{
			{Key: "path", Label: "Fichier", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "what", Label: "Information", Kind: "select", Default: "name", Options: opts("name", "Nom complet", "name_noext", "Nom sans extension", "ext", "Extension", "size", "Taille", "modified", "Date de modification", "folder", "Dossier parent")},
		}},
	{Type: "zip", Name: "Compresser (zip)", Category: catFiles, Glyph: "save",
		Description: "Crée une archive .zip avec des fichiers ou des dossiers.", Produces: true, Summary: "{dest}",
		Fields: []Field{
			{Key: "paths", Label: "Fichiers ou dossiers (un par ligne)", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "dest", Label: "Archive à créer", Kind: "text", Template: true, Placeholder: "facultatif : à côté du premier élément"},
		}},
	{Type: "unzip", Name: "Extraire une archive", Category: catFiles, Glyph: "folder",
		Description: "Extrait un .zip dans un dossier.", Produces: true, Summary: "{path}",
		Fields: []Field{
			{Key: "path", Label: "Archive .zip", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "dest", Label: "Dossier de destination", Kind: "text", Template: true, Placeholder: "facultatif : à côté de l'archive"},
		}},
	{Type: "choose_file", Name: "Choisir des fichiers", Category: catFiles, Glyph: "folder",
		Description: "Ouvre la fenêtre de choix de Windows. Les chemins choisis deviennent le résultat.", Produces: true, Summary: "{mode}",
		Fields: []Field{
			{Key: "prompt", Label: "Titre", Kind: "text", Template: true, Default: "Choisir"},
			{Key: "mode", Label: "Choisir", Kind: "select", Default: "file", Options: opts("file", "Un fichier", "files", "Plusieurs fichiers", "folder", "Un dossier")},
			{Key: "filter", Label: "Types de fichiers", Kind: "select", Default: "all", Options: opts("all", "Tous", "images", "Images", "docs", "Documents (PDF, Word, Excel…)", "video", "Vidéos", "audio", "Audio")},
		}},
	{Type: "reveal", Name: "Afficher dans l'Explorateur", Category: catFiles, Glyph: "folder",
		Description: "Ouvre le dossier et sélectionne le fichier.", Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "Fichier", Kind: "text", Template: true, Default: "{{résultat}}"}}},

	// ------------------------------------------------------------ Presse-papier : fichiers et images
	{Type: "clipboard_files", Name: "Obtenir l'image ou les fichiers copiés", Category: catText, Glyph: "paste",
		Description: "Récupère ce qui a été copié : des fichiers (Ctrl+C dans l'Explorateur) ou une image (capture, image copiée dans le navigateur, photo reçue du téléphone). Une image est d'abord enregistrée en PNG. Les chemins deviennent le résultat, un par ligne, prêts pour Convertir, Redimensionner, Envoyer au téléphone…",
		Produces:    true, Summary: "{what}",
		Fields: []Field{
			{Key: "what", Label: "Récupérer", Kind: "select", Default: "auto", Options: opts("auto", "Fichiers copiés, sinon l'image", "files", "Seulement les fichiers copiés", "image", "Seulement une image copiée")},
			{Key: "filter", Label: "Fichiers à garder", Kind: "select", Default: "all", Options: opts("all", "Tous", "images", "Seulement les images")},
			{Key: "folder", Label: "Dossier où enregistrer une image copiée", Kind: "text", Template: true, Default: "{{images}}\\Presse-papier Declic",
				Help: "Une image copiée n'est pas encore un fichier : Declic l'enregistre ici en PNG."},
		}},
	{Type: "clipboard_set_files", Name: "Copier des fichiers", Category: catText, Glyph: "copy",
		Description: "Met des fichiers dans le presse-papier, comme Ctrl+C dans l'Explorateur, prêts à coller dans un dossier, un mail, Discord, WhatsApp…",
		Summary:     "{path}",
		Fields:      []Field{{Key: "path", Label: "Fichier(s), un par ligne", Kind: "textarea", Template: true, Default: "{{résultat}}"}}},

	// ------------------------------------------------------------ Images
	{Type: "image_resize", Name: "Redimensionner une image", Category: catImages, Glyph: "camera",
		Description: "Réduit une image (jamais d'agrandissement) en gardant ses proportions. Crée une copie à côté de l'original.",
		Produces:    true, Summary: "{width} × {height}",
		Fields: []Field{
			{Key: "path", Label: "Image(s), une par ligne", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "width", Label: "Largeur maximum (px)", Kind: "text", Template: true, Default: "1920"},
			{Key: "height", Label: "Hauteur maximum (px)", Kind: "text", Template: true, Default: "1920"},
			{Key: "format", Label: "Format", Kind: "select", Default: "same", Options: opts("same", "Identique", "jpeg", "JPEG", "png", "PNG")},
			{Key: "quality", Label: "Qualité JPEG", Kind: "select", Default: "85", Options: opts("95", "Maximale", "85", "Bonne", "70", "Légère")},
		}},
	{Type: "image_convert", Name: "Convertir une image", Category: catImages, Glyph: "camera",
		Description: "Convertit en JPEG ou PNG (copie à côté de l'original).", Produces: true, Summary: "en {format}",
		Fields: []Field{
			{Key: "path", Label: "Image(s), une par ligne", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "format", Label: "Format", Kind: "select", Default: "jpeg", Options: opts("jpeg", "JPEG", "png", "PNG")},
		}},
	{Type: "image_rotate", Name: "Pivoter une image", Category: catImages, Glyph: "refresh",
		Description: "Pivote une image (copie à côté de l'original).", Produces: true, Summary: "{angle}°",
		Fields: []Field{
			{Key: "path", Label: "Image(s), une par ligne", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "angle", Label: "Rotation", Kind: "select", Default: "90", Options: opts("90", "90° à droite", "180", "180°", "270", "90° à gauche")},
		}},

	// ------------------------------------------------------------ Système
	{Type: "volume", Name: "Volume", Category: catSystem, Glyph: "volume",
		Description: "Règle le volume à un niveau précis, coupe ou rétablit le son.", Summary: "{mode} {level}",
		Fields: []Field{
			{Key: "mode", Label: "Action", Kind: "select", Default: "set", Options: opts("set", "Régler à", "mute_on", "Couper le son", "mute_off", "Rétablir le son", "mute_toggle", "Couper / rétablir")},
			{Key: "level", Label: "Niveau (%)", Kind: "text", Template: true, Default: "40"},
		}},
	{Type: "theme", Name: "Mode sombre ou clair", Category: catSystem, Glyph: "brightness",
		Description: "Passe Windows et les applis en mode sombre ou clair.", Summary: "{mode}",
		Fields: []Field{{Key: "mode", Label: "Mode", Kind: "select", Default: "toggle", Options: opts("dark", "Sombre", "light", "Clair", "toggle", "Basculer")}}},
	{Type: "wallpaper", Name: "Fond d'écran", Category: catSystem, Glyph: "camera",
		Description: "Change le fond d'écran du bureau.", Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "Image", Kind: "text", Template: true, Default: "{{résultat}}"}}},
	{Type: "window", Name: "Fenêtres", Category: catSystem, Glyph: "copy",
		Description: "Réduit tout, ferme ou agrandit la fenêtre active, met une appli au premier plan, ou récupère l'appli active.",
		Produces:    true, Summary: "{op} {process}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "minimize_all", Options: opts(
				"minimize_all", "Afficher le bureau (tout réduire)", "close_active", "Fermer la fenêtre active",
				"minimize_active", "Réduire la fenêtre active", "maximize_active", "Agrandir la fenêtre active",
				"topmost_toggle", "Garder la fenêtre active au premier plan (basculer)", "focus_app", "Mettre une appli au premier plan",
				"active_app", "Obtenir le nom de l'appli active", "active_title", "Obtenir le titre de la fenêtre active")},
			{Key: "process", Label: "Appli (pour « premier plan »)", Kind: "text", Template: true, Placeholder: "notepad, chrome…"},
		}},
	{Type: "open_settings", Name: "Ouvrir les Paramètres", Category: catSystem, Glyph: "settings",
		Description: "Ouvre directement une page des Paramètres de Windows.", Summary: "{page}",
		Fields: []Field{{Key: "page", Label: "Page", Kind: "select", Default: "display", Options: opts(
			"display", "Écran", "sound", "Son", "bluetooth", "Bluetooth et appareils", "network-wifi", "Wi-Fi",
			"notifications", "Notifications", "powersleep", "Alimentation et veille", "defaultapps", "Applications par défaut",
			"appsfeatures", "Applications installées", "personalization-background", "Fond d'écran", "colors", "Couleurs",
			"windowsupdate", "Windows Update", "storagesense", "Stockage", "privacy", "Confidentialité", "mousetouchpad", "Souris")}}},
	{Type: "system_info", Name: "Infos du PC", Category: catSystem, Glyph: "settings",
		Description: "Batterie, mémoire, processeur, espace disque, adresses IP, nom du PC…", Produces: true, Summary: "{what}",
		Fields: []Field{{Key: "what", Label: "Information", Kind: "select", Default: "battery", Options: opts(
			"battery", "Batterie (%)", "charging", "Sur secteur (oui/non)", "ram", "Mémoire utilisée (%)", "cpu", "Processeur utilisé (%)",
			"disk_free", "Espace libre sur C:", "uptime", "Allumé depuis", "ip_local", "Adresse IP locale", "ip_public", "Adresse IP publique",
			"pc_name", "Nom du PC", "user", "Nom d'utilisateur")}}},
	{Type: "empty_trash", Name: "Vider la Corbeille", Category: catSystem, Glyph: "delete",
		Description: "Vide définitivement la Corbeille de Windows.", Summary: ""},
	{Type: "wol", Name: "Réveiller un autre PC", Category: catSystem, Glyph: "power",
		Description: "Envoie un signal Wake-on-LAN pour allumer un PC du réseau (à activer dans son BIOS).", Summary: "{mac}",
		Fields: []Field{
			{Key: "mac", Label: "Adresse MAC", Kind: "text", Placeholder: "AA:BB:CC:DD:EE:FF"},
			{Key: "broadcast", Label: "Adresse de diffusion", Kind: "text", Default: "255.255.255.255"},
		}},

	// ------------------------------------------------------------ Web
	{Type: "weather", Name: "Météo", Category: catWeb, Glyph: "cloud",
		Description: "Météo actuelle et du jour pour une ville (Open-Meteo, gratuit, sans compte).", Produces: true, Summary: "{city}",
		Fields: []Field{
			{Key: "city", Label: "Ville", Kind: "text", Template: true, Placeholder: "Lorient"},
			{Key: "what", Label: "Information", Kind: "select", Default: "summary", Options: opts("summary", "Résumé", "temp", "Température actuelle", "min", "Minimum du jour", "max", "Maximum du jour", "rain", "Risque de pluie (%)", "condition", "Ciel")},
		}},
	{Type: "download", Name: "Télécharger un fichier", Category: catWeb, Glyph: "download",
		Description: "Télécharge une adresse web dans un dossier. Le chemin du fichier devient le résultat.", Produces: true, Summary: "{url}",
		Fields: []Field{
			{Key: "url", Label: "Adresse", Kind: "text", Template: true, Placeholder: "https://…"},
			{Key: "folder", Label: "Dossier", Kind: "text", Template: true, Default: "{{téléchargements}}"},
		}},
	{Type: "discord", Name: "Message Discord", Category: catWeb, Glyph: "chat",
		Description: "Publie un message dans un salon Discord via un webhook (Paramètres du salon > Intégrations > Webhooks).",
		Summary:     "{message}",
		Fields: []Field{
			{Key: "webhook", Label: "Adresse du webhook", Kind: "text", Placeholder: "https://discord.com/api/webhooks/…"},
			{Key: "message", Label: "Message", Kind: "textarea", Template: true, Default: "{{résultat}}"},
		}},

	// ------------------------------------------------------------ iPhone
	{Type: "ask_iphone", Name: "Demander sur le téléphone", Category: catPhone, Glyph: "phone",
		Description: "Pose une question en notification sur le téléphone, avec des boutons. La réponse revient au PC (iPhone sur le Wi-Fi de la maison, ntfy réglé).",
		Produces:    true, Summary: "« {question} »",
		Fields: []Field{
			{Key: "question", Label: "Question", Kind: "text", Template: true, Default: "On y va ?"},
			{Key: "choices", Label: "Réponses (3 maximum, une par ligne)", Kind: "textarea", Template: true, Default: "Oui\nNon"},
			{Key: "timeout", Label: "Attendre (minutes)", Kind: "text", Default: "2"},
			{Key: "onTimeout", Label: "Sans réponse", Kind: "select", Default: "stop", Options: opts("stop", "Arrêter le raccourci", "continue", "Continuer (résultat vide)")},
		}},
}

// Nouvelle répartition des actions existantes.
var recategorize = map[string]string{
	"open": catApps, "kill": catApps, "run": catApps,
	"screenshot": catImages, "copy_image": catImages, "ocr": catText,
	"file_append": catFiles, "file_read": catFiles, "sort_downloads": catFiles,
	"condition": catLogic, "run_shortcut": catLogic, "stop_shortcut": catLogic,
	"ntfy": catPhone, "send_iphone": catPhone,
}

// Ordre d'affichage des catégories dans le catalogue.
var categoryOrder = []string{catLogic, catApps, catFiles, catImages, catDocs, catText, catData, catSystem, catInter, catWeb, catPhone}

func init() {
	catalog = append(catalog, catalogMore...)
	catalog = append(catalog, catalogScreen...)
	catalog = append(catalog, catalogScenes...)
	catalog = append(catalog, catalogBasket...)
	catalog = append(catalog, catalogDocs...)
	catalog = append(catalog, catalogQR...)
	catalog = append(catalog, catalogLAN...)
	catalog = append(catalog, catalogSystem...)
	catalog = append(catalog, catalogButtons...)
	catalog = append(catalog, pluginCatalog()...)
	for i := range catalog {
		if catalog[i].Fields == nil {
			catalog[i].Fields = []Field{}
		}
		if c, ok := recategorize[catalog[i].Type]; ok {
			catalog[i].Category = c
		}
	}
	// tri stable par catégorie
	rank := map[string]int{}
	for i, c := range categoryOrder {
		rank[c] = i
	}
	sorted := make([]ActionDef, 0, len(catalog))
	for _, c := range append(categoryOrder, catHidden) {
		for _, d := range catalog {
			if d.Category == c {
				sorted = append(sorted, d)
			}
		}
	}
	for _, d := range catalog {
		if _, ok := rank[d.Category]; !ok && d.Category != catHidden {
			sorted = append(sorted, d)
		}
	}
	catalog = sorted
	// Champs de chemin : bouton « Choisir » relié à la recherche.
	for i := range catalog {
		for j := range catalog[i].Fields {
			f := &catalog[i].Fields[j]
			if f.Pick != "" || (f.Kind != "text" && f.Kind != "textarea") {
				continue
			}
			switch {
			case catalog[i].Type == "open" && f.Key == "target":
				f.Pick = "app"
			case f.Key == "process":
				f.Pick = "process"
			case f.Key == "folder":
				f.Pick = "folder"
			case f.Key == "path" && catalog[i].Type != "json_get" && catalog[i].Type != "mkdir":
				f.Pick = "file"
			case f.Key == "path" && catalog[i].Type == "mkdir":
				f.Pick = "folder"
			}
		}
	}
	catalogByType = map[string]*ActionDef{}
	for i := range catalog {
		catalogByType[catalog[i].Type] = &catalog[i]
	}
}
