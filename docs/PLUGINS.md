# Connexions (plugins) — format

Une **connexion** permet à Declic de piloter une autre appli. Elle apporte :

| Élément | Devient dans Declic | Exemple OBS |
| --- | --- | --- |
| **Actions** | des étapes de raccourci (« Ajouter une étape ») | Changer de scène |
| **États** | des variables `{{id.état}}` et des conditions | `{{obs.scene}}`, `{{obs.recording}}` |
| **Événements** | des automatisations (« Quand… ») | Quand le stream démarre |
| **Réglages** | un formulaire dans la page Connexions | adresse, port, mot de passe |

OBS Studio est la première connexion. Elle est intégrée à `Declic.exe`, mais
décrite avec le même manifeste que celui prévu pour les connexions de la
communauté : si le format suffit pour OBS, il suffira pour les autres.

## Le manifeste (`plugin.json`)

```json
{
  "id": "obs",
  "name": "OBS Studio",
  "version": "1.0",
  "author": "Declic",
  "description": "Scènes, enregistrement, stream…",
  "glyph": "video",
  "color": "#302E31",
  "help": "Dans OBS : Outils › Paramètres du serveur WebSocket…",
  "settings": [
    { "key": "host", "label": "Adresse", "kind": "text", "default": "127.0.0.1" },
    { "key": "password", "label": "Mot de passe", "kind": "password" }
  ],
  "actions": [
    { "id": "scene", "name": "Changer de scène", "description": "Passe OBS sur une scène.",
      "summary": "Scène {scene}",
      "fields": [ { "key": "scene", "label": "Scène", "kind": "text", "template": true, "suggest": "scenes" } ] },
    { "id": "record", "name": "Enregistrement", "produces": true,
      "fields": [ { "key": "op", "label": "Action", "kind": "select", "default": "toggle",
                    "options": [ { "value": "start", "label": "Lancer" }, { "value": "stop", "label": "Arrêter" } ] } ] }
  ],
  "states": [ { "id": "scene", "name": "Scène en cours", "kind": "text" },
              { "id": "recording", "name": "Enregistrement en cours", "kind": "bool" } ],
  "events": [ { "id": "scene_changed", "name": "Quand la scène change",
                "match": "Nom de la scène (vide = toutes)", "description": "Le nom de la scène est dans {{entrée}}." } ]
}
```

- `id` : minuscules, chiffres et tirets. Une action devient l'étape `id.action`
  (`obs.scene`), un événement le déclencheur `id.événement`, un état la
  variable `{{id.état}}`.
- Champs (`settings` et `fields`) : mêmes types que les étapes de Declic —
  `text`, `textarea`, `number`, `select`, `bool`, `password` (réglages
  seulement : chiffré pour le compte Windows, jamais renvoyé à l'interface).
  `template: true` accepte les variables ; `suggest` demande une liste de
  choix à la connexion (scènes, sources…).
- `produces: true` : le résultat de l'action devient `{{résultat}}`.
- États `bool` : valent « oui » ou « non » ; les conditions « est vrai » et
  « est faux » de l'étape « Si » s'en servent. Avec `setOn` / `setOff`
  (`{"action": "record", "params": {"op": "start"}}`), l'état devient une
  source de **bouton à états** : la touche montre l'état et un appui le
  change. `onName`, `offName`, `onColor`, `glyph` : son apparence par défaut.
- Événements : `match` (facultatif) ajoute un filtre au déclencheur ; le
  texte transmis arrive dans `{{entrée}}`.

## Comportement attendu d'une connexion

- Elle tourne en arrière-plan une fois activée, se reconnecte toute seule
  (appli fermée puis rouverte) et indique son état : `connecting`, `ok`,
  `waiting` (appli fermée), `error` (mot de passe refusé…), avec un message
  lisible.
- Une action qui ne peut pas aboutir renvoie une erreur claire, en français
  (« la source « Webcam » n'est pas dans la scène « Jeu » »).
- Lancer ce qui tourne déjà, ou arrêter ce qui est arrêté, n'est pas une
  erreur.

## Connexions « web » (fichier `.declicplugin`)

Depuis la 0.17, une connexion peut être **un simple fichier JSON**, sans
programme : le même manifeste, plus une section `http` (adresse de l'appli),
une `request` par action et un `poll` par état. Declic envoie les requêtes
décrites, et seulement à l'adresse des réglages. Elles s'installent par
glisser-déposer ou « Importer une connexion », se testent en mode
développeur (Réglages › Avancé), et peuvent déclarer des **widgets**
(`value`, `stats`, `toggle`, `buttons`, avec jauges et alertes) que Declic dessine sur l'Accueil et le
téléphone, et des **extensions du mini-lanceur** (section `launcher` : un
mot-clé comme « ia » envoie la suite de la saisie à une action, la réponse
s'affiche dans la recherche ; code dans `src/launcher_ext.go`).

Dans un widget `stats`, chaque mesure peut devenir un **curseur** (`slider`),
avec un bouton muet (`mute`) et un texte vivant (`live`), et tout widget de
connexion peut occuper une page entière (`full`) :

```json
{ "label": "Jeu", "state": "jeu", "unit": "%", "max": 100,
  "slider": { "action": "volume", "param": "niveau", "params": { "canal": "jeu" }, "min": 0, "max": 100, "step": 1 },
  "mute": { "action": "muet", "params": { "canal": "jeu" }, "state": "jeu_muet" },
  "live": "jeu_onde" }
```

Une version plus ancienne de Declic (0.36 et avant) ignore ces trois champs et
montre la mesure avec sa jauge.

La documentation complète est dans `src/web/dev/CONNEXIONS.md` (anglais : `src/web/dev/CONNECTIONS.md`)
(aussi donnée par le bouton « Exemple et documentation » de la page
Connexions en mode développeur), avec l'exemple `src/web/dev/exemple.declicplugin` (anglais : `example.declicplugin`).
Le moteur est dans `src/plugin_http.go`.

## Plus tard : connexions avec programme

Pour ce qu'une API HTTP ne permet pas (WebSocket, DLL…), une connexion
pourra apporter un programme, lancé par Declic et qui dialogue en JSON, une
ligne par message, sur son entrée et sa sortie standard :
| Sens | Message |
| --- | --- |
| Declic → plugin | `{"type":"start","settings":{…}}`, `{"type":"stop"}` |
| Declic → plugin | `{"type":"action","id":"42","action":"scene","params":{…}}` |
| Declic → plugin | `{"type":"options","id":"43","source":"scenes"}` |
| plugin → Declic | `{"type":"result","id":"42","ok":true,"result":"…"}` ou `"error":"…"` |
| plugin → Declic | `{"type":"status","status":"ok","message":""}` |
| plugin → Declic | `{"type":"state","id":"scene","value":"Jeu"}` |
| plugin → Declic | `{"type":"event","id":"scene_changed","detail":"Jeu","input":"Jeu"}` |

N'importe quel langage fait l'affaire (Node, Python, C#, Go…), et un plugin
qui plante ne fait pas tomber Declic. Avant installation, Declic affichera
ce que le plugin demande et préviendra qu'il exécute du code sur le PC.
