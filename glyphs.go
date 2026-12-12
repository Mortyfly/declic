package main

// Glyph associe une clé d'icône à un caractère des polices d'icônes Windows
// (Segoe Fluent Icons sous Windows 11, Segoe MDL2 Assets sous Windows 10).
type Glyph struct {
	Key   string `json:"key"`
	Code  string `json:"code"` // point de code hexadécimal
	Label string `json:"label"`
}

var glyphs = []Glyph{
	{"bolt", "E945", "Éclair"},
	{"game", "E7FC", "Jeu"},
	{"play", "E768", "Lecture"},
	{"pause", "E769", "Pause"},
	{"volume", "E767", "Volume"},
	{"mute", "E74F", "Muet"},
	{"music", "E8D6", "Audio"},
	{"mic", "E720", "Micro"},
	{"headphone", "E7F6", "Casque"},
	{"camera", "E722", "Caméra"},
	{"video", "E714", "Vidéo"},
	{"record", "E7C8", "Enregistrement"},
	{"micoff", "EC54", "Micro coupé"},
	{"keyboard", "E765", "Clavier"},
	{"wifioff", "E701", "Wi-Fi coupé"},
	{"moon", "E708", "Nuit"},
	{"view", "E7B3", "Afficher"},
	{"paste", "E77F", "Coller"},
	{"copy", "E8C8", "Copier"},
	{"edit", "E70F", "Modifier"},
	{"document", "E8A5", "Document"},
	{"folder", "E8B7", "Dossier"},
	{"download", "E896", "Téléchargement"},
	{"upload", "E898", "Envoi"},
	{"save", "E74E", "Enregistrer"},
	{"phone", "E8EA", "Téléphone"},
	{"send", "E724", "Envoyer"},
	{"mail", "E715", "Mail"},
	{"chat", "E8BD", "Message"},
	{"people", "E716", "Personnes"},
	{"globe", "E774", "Web"},
	{"link", "E71B", "Lien"},
	{"cloud", "E753", "Nuage"},
	{"search", "E721", "Recherche"},
	{"code", "E943", "Code"},
	{"settings", "E713", "Réglages"},
	{"lock", "E72E", "Cadenas"},
	{"power", "E7E8", "Alimentation"},
	{"brightness", "E706", "Luminosité"},
	{"wifi", "E701", "Wi-Fi"},
	{"bluetooth", "E702", "Bluetooth"},
	{"home", "E80F", "Maison"},
	{"calendar", "E787", "Calendrier"},
	{"recent", "E823", "Historique"},
	{"refresh", "E72C", "Actualiser"},
	{"sync", "E895", "Synchroniser"},
	{"print", "E749", "Imprimer"},
	{"delete", "E74D", "Corbeille"},
	{"star", "E734", "Étoile"},
	{"heart", "EB51", "Cœur"},
	{"flag", "E7C1", "Drapeau"},
	{"shop", "E719", "Boutique"},
	{"car", "E804", "Voiture"},
	{"airplane", "E709", "Avion"},
	{"lightbulb", "EA80", "Ampoule"},
	{"robot", "E99A", "Robot"},
}

func glyphCode(key string) (string, bool) {
	for _, g := range glyphs {
		if g.Key == key {
			return g.Code, true
		}
	}
	return "", false
}
