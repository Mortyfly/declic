# Créer une connexion pour Declic

Une connexion permet à Declic de piloter une appli ou un appareil : ses
**actions** deviennent des étapes de raccourci, ses **états** des variables
(`{{id.état}}`) et des boutons à états, ses **widgets** des cases de
l'Accueil et du téléphone.

Une connexion « web » est **un seul fichier JSON** (`.declicplugin`), sans
programme : Declic envoie les requêtes qu'il décrit, uniquement à l'adresse
indiquée dans ses réglages. Elle convient à toute appli qui a une API HTTP
locale ou en ligne : Home Assistant, WLED, Shelly, Elgato, VLC, Philips Hue…

## Essayer

1. Réglages › Avancé › **Mode développeur**.
2. Page Connexions › « Essayer un manifeste » : coller le JSON, « Vérifier »,
   puis « Installer ».
3. Activer la connexion, remplir ses réglages, puis « Outils développeur » :
   choisir une action, ses paramètres, « Essayer ». La réponse brute et le
   journal (états, erreurs) s'affichent.
4. Partager : le fichier `.declicplugin` s'installe par glisser-déposer dans
   Declic, ou par « Importer une connexion ».

Les connexions partagées sont bienvenues sur le forum, catégorie « Show and
tell » : https://github.com/Mortyfly/declic-versions/discussions

## Le manifeste

```json
{
  "id": "ma-lampe",
  "name": "Ma lampe",
  "version": "1.0",
  "author": "Pseudo",
  "description": "Ce que fait la connexion, en une phrase.",
  "glyph": "bolt",
  "color": "#FF9500",
  "help": "Comment préparer l'appli (activer l'API, trouver l'adresse…).",
  "settings": [ … ],
  "http": { … },
  "actions": [ … ],
  "states": [ … ],
  "options": { … },
  "widgets": [ … ],
  "launcher": [ … ]
}
```

- `id` : minuscules, chiffres, tirets (2 à 30). Une action `power` devient
  l'étape `ma-lampe.power`, un état `on` la variable `{{ma-lampe.on}}`.
- `glyph` : une icône de Declic (bolt, play, mic, wifi, video, home…).

### Réglages

```json
"settings": [
  { "key": "host", "label": "Adresse", "kind": "text", "default": "192.168.1.50" },
  { "key": "token", "label": "Jeton", "kind": "password", "help": "Profil › Jetons." }
]
```

`kind` : `text`, `number`, `password` (chiffré pour le compte Windows,
jamais réaffiché). Chaque réglage s'utilise ensuite comme `{{host}}`,
`{{token}}`.

### Adresse de l'appli

```json
"http": {
  "base": "http://{{host}}:8123",
  "headers": { "Authorization": "Bearer {{token}}" },
  "timeout": 5,
  "every": 5,
  "check": "/api/",
  "insecure": false
}
```

- `base` : seule adresse contactée (http ou https). Une requête ne peut pas
  sortir de cette adresse.
- `every` : relecture des états, en secondes (1 au minimum ; à 1 ou 2, les
  widgets de la connexion s'actualisent au même rythme). `check` : chemin lu pour
  savoir si l'appli répond quand la connexion n'a pas d'état.
- `insecure: true` : accepte un certificat auto-signé (appareil du réseau
  local).

### Actions

```json
{ "id": "toggle", "name": "Basculer une lumière", "description": "…",
  "summary": "{entity}",
  "fields": [ { "key": "entity", "label": "Lumière", "kind": "text", "template": true, "suggest": "lights" } ],
  "request": { "method": "POST", "path": "/api/services/light/toggle",
               "body": "{\"entity_id\": \"{{entity}}\"}", "result": "0.entity_id" },
  "produces": true }
```

- Champs : `text`, `textarea`, `number`, `select` (avec `options`), `bool`.
  `template: true` accepte les variables du raccourci ; `suggest` propose une
  liste lue dans l'appli (voir `options`).
- `request.path` et `body` reçoivent `{{champ}}` et `{{réglage}}`.
  Dans un corps JSON, `"{{x}}"` entre guillemets reçoit le texte échappé ;
  hors guillemets, `{{x}}` donne un nombre, `true`, `false` ou un texte entre
  guillemets.
- `result` : chemin JSON de la valeur rendue (`data.0.name`, `[].id` pour une
  liste) ; sans `result`, le texte de la réponse. Avec `produces: true`, il
  devient `{{résultat}}`.

### États

```json
{ "id": "on", "name": "Lumière allumée", "kind": "bool",
  "poll": { "path": "/api/states/{{entity}}", "value": "state", "on": "on" },
  "onName": "Allumée", "offName": "Éteinte", "onColor": "#FFCC00", "glyph": "bolt",
  "setOn": { "action": "toggle" }, "setOff": { "action": "toggle" } }
```

- `kind` : `bool` (oui / non) ou `text`.
- `poll.value` : chemin JSON ; `poll.on` : la valeur qui veut dire « oui »
  (sinon true, on, 1, yes).
- Avec `setOn` / `setOff`, l'état devient une source de **bouton à états**.

### Listes de choix

```json
"options": { "lights": { "path": "/api/states", "list": "[].entity_id" } }
```

### Widgets

Declic dessine les widgets (aucun code d'affichage) :

```json
"widgets": [
  { "id": "lampe", "name": "Salon", "kind": "toggle", "state": "on" },
  { "id": "temp", "name": "Température", "kind": "value", "state": "temp", "unit": "°C" },
  { "id": "pc", "name": "Performances", "kind": "stats", "values": [
    { "label": "GPU", "state": "gpu", "unit": "%", "max": 100, "alertAbove": 95 },
    { "label": "FPS", "state": "fps", "alertBelow": 30 },
    { "label": "VRAM", "state": "vram", "unit": "Go", "level": "vram_pct", "max": 100, "alertAbove": 95 } ] },
  { "id": "scenes", "name": "Ambiances", "kind": "buttons",
    "buttons": [ { "label": "Film", "action": "scene", "params": { "scene": "film" } } ] }
]
```

- `toggle` : un état `bool` et ses `setOn` / `setOff`.
- `value` : la valeur d'un état.
- `stats` : plusieurs mesures dans un seul widget (24 au plus). Seul sur sa page,
  il remplit l'écran du téléphone ou de la tablette. À préférer à un widget par
  mesure.
- Pour `value` et chaque mesure de `stats`, au choix : `max` ajoute une jauge
  (remplie à `max`) ; `alertAbove` / `alertBelow` passent la mesure en couleur
  d'alerte. Si l'état affiché est un texte (« 9,2 / 10,6 »), `level` désigne
  l'état chiffré à utiliser pour la jauge et l'alerte.
- `buttons` : chaque bouton appelle une action avec ses paramètres.

Les widgets s'ajoutent dans Accueil › Modifier la page › Ajouter un widget,
et apparaissent aussi sur le téléphone.

#### Curseurs, bouton muet et texte vivant

Chaque mesure de `stats` peut aussi se régler :

```json
"actions": [
  { "id": "volume", "name": "Régler le volume", "fields": [
      { "key": "canal", "label": "Canal", "kind": "text" },
      { "key": "niveau", "label": "Niveau", "kind": "number" } ],
    "request": { "method": "POST", "path": "/volume", "body": "{\"canal\":{{canal}},\"niveau\":{{niveau}}}" } },
  { "id": "muet", "name": "Couper ou rétablir", "fields": [
      { "key": "canal", "label": "Canal", "kind": "text" } ],
    "request": { "method": "POST", "path": "/muet", "body": "{\"canal\":{{canal}}}" } }
],
"states": [
  { "id": "jeu", "name": "Jeu", "kind": "text", "poll": { "path": "/etat", "value": "jeu.niveau" } },
  { "id": "jeu_muet", "name": "Jeu coupé", "kind": "bool", "poll": { "path": "/etat", "value": "jeu.muet" } },
  { "id": "jeu_onde", "name": "Jeu, niveau", "kind": "text", "poll": { "path": "/etat", "value": "jeu.onde" } },
  { "id": "cpu", "name": "Processeur", "kind": "text", "poll": { "path": "/etat", "value": "cpu" } }
],
"widgets": [
  { "id": "volumes", "name": "Volumes", "kind": "stats", "values": [
    { "label": "Jeu", "state": "jeu", "unit": "%", "max": 100,
      "slider": { "action": "volume", "param": "niveau", "params": { "canal": "jeu" }, "min": 0, "max": 100, "step": 1 },
      "mute": { "action": "muet", "params": { "canal": "jeu" }, "state": "jeu_muet" },
      "live": "jeu_onde" },
    { "label": "Processeur", "state": "cpu", "unit": "%", "max": 100 } ] }
]
```

- `slider` : la mesure devient un curseur. `action` : l'action appelée ;
  `param` : son champ qui reçoit la valeur ; `params` : ses autres champs,
  fixes. `min` (0), `max` (100) et `step` (1) sont facultatifs ; négatifs et
  décimales acceptés (`-60`, `0.5`). La valeur part avec un point décimal,
  ramenée dans les bornes et sur le pas.
- La position vient de `state`, ou de `level` s'il est présent (utile quand
  `state` est un texte). Illisible ou absente : curseur inactif, jamais 0.
- Pendant le geste : au plus dix envois par seconde, un seul à la fois, et la
  dernière valeur l'emporte. L'appli doit rendre la nouvelle valeur dans son
  état : passé deux secondes, le curseur revient à ce qu'elle annonce.
- `mute` : un bouton au bout de la ligne, allumé quand `state` vaut oui.
  L'action doit **basculer** (couper, puis rétablir).
- `live` : un état texte court, en petit sur la ligne (« ▂▃▅▇ »), relu toutes
  les `http.every` secondes. Première chose masquée quand la place manque.
- Mesures simples et curseurs se mélangent, 24 au plus par widget.
- À l'installation, Declic refuse avec un message clair une action inconnue,
  un `param` absent des champs de l'action, `min` ≥ `max`, `step` ≤ 0, et un
  état inconnu dans `mute` ou `live`.
- Une version plus ancienne de Declic (0.36 et avant) ignore `slider`, `mute`
  et `live` : elle montre la mesure et sa jauge. Garder `max` à côté de
  `slider` pour que cette jauge existe.

#### Une page entière pour un widget

Tout widget de connexion peut occuper une page entière, sur le PC, le
téléphone et la tablette : dans Accueil, une nouvelle page, « Un seul widget,
en plein ». Dans un fichier `.declic`, c'est le champ `full` de la page, et la
connexion est jointe à l'export :

```json
"page": { "name": "Volumes", "items": [], "full": "w:p.ma-connexion.volumes" }
```

Connexion désactivée, retirée ou widget disparu : la page l'explique, garde son
réglage et ses autres éléments, et revient avec la connexion.

### Mini-lanceur

Un mot-clé dans la recherche (Ctrl+Espace) appelle une action ; la réponse
s'affiche dans le mini-lanceur, prête à copier ou à coller :

```json
"launcher": [
  { "id": "ask", "keyword": "ia", "name": "Demander à l'IA",
    "hint": "« ia » puis la question, puis Entrée",
    "action": "ask", "param": "prompt", "mode": "answer" },
  { "id": "find", "keyword": "wiki", "name": "Wikipédia",
    "action": "search", "param": "q", "mode": "list",
    "list": { "title": "title", "sub": "description", "url": "url" } }
]
```

- `keyword` : le mot tapé en premier (« ia comment ça va ») ; le reste de la
  saisie devient le champ `param` de l'action.
- `mode: "answer"` : le résultat de l'action (`result`) est affiché en texte.
  Entrée copie, Ctrl+Entrée colle dans l'appli d'avant.
- `mode: "list"` : le résultat est un tableau JSON ; `list` dit quels champs
  donnent le titre, la ligne du dessous, l'adresse (http/https seulement) ou le
  texte à copier.
- Le mot-clé n'est actif que si la connexion est activée. La liste des mots-clés
  est visible dans Réglages › Recherche.

La connexion « Assistant IA » (`ia`) fournie avec Declic en est un exemple
complet : OpenAI, Mistral ou Ollama (à installer soi-même), avec l'adresse et la clé en réglages.

## Partager une page entière (`.declic`)

« Exporter la page » (Accueil › Modifier la page) crée **un seul fichier** avec
la page, ses raccourcis, leurs automatisations, les applis liées et les
connexions installées qu'elle utilise (sans réglages ni jetons). À l'import,
Declic ajoute d'abord les connexions, puis la page ; une connexion déjà
installée n'est mise à jour que si la version du fichier (`version`) est plus
récente et l'adresse (`base`) identique. À la main, c'est le champ `plugins` : la liste
des manifestes complets, à côté de `shortcuts` et `page`.

## L'appli n'a pas d'API HTTP

Une connexion ne lance aucun programme. Pour lire un journal, un capteur ou un
jeu, un petit script peut servir les valeurs en JSON sur `127.0.0.1` :

1. Écrire un script PowerShell qui répond à `GET /stats`, en écoutant
   **seulement** sur `127.0.0.1`, et qui s'arrête quand l'appli est fermée.
2. Créer un raccourci avec l'étape « Exécuter une commande » (« Attendre la
   fin » décoché) et le déclencheur « à l'ouverture d'une appli ». Le script
   tient dans l'étape : aucun fichier à garder à côté.
3. Déclarer la connexion avec `"base": "http://127.0.0.1:8797"`. Plusieurs états
   lus au même chemin ne coûtent qu'une requête.
4. Exporter la page : tout part dans un seul fichier. À l'import, Declic
   prévient que le raccourci peut exécuter des commandes.

## Bonnes pratiques

- Textes en français, impersonnels (« Choisir la lumière », pas « Choisis »).
- Une erreur claire vaut mieux qu'un silence : Declic affiche le code et le
  début de la réponse de l'appli.
- Ne jamais mettre de jeton dans le fichier : un réglage `password`.

L'exemple `exemple.declicplugin` (ruban WLED) montre tout cela.
