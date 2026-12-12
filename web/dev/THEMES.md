# Créer un thème pour Déclic

Un thème est un fichier texte `.declictheme` (du JSON). Il s'importe dans
Réglages › Apparence › « Importer un thème… », ou en le déposant sur la
fenêtre de Déclic. Le plus simple pour commencer : « Personnaliser » un thème
fourni, puis « Exporter » ; le fichier arrive dans Téléchargements.

Un thème ne contient que des couleurs et quelques réglages d'affichage : pas
de CSS libre, pas d'image, pas d'adresse. Il peut donc s'échanger sans risque.

## Exemple

```json
{
  "id": "minuit",
  "name": "Minuit",
  "author": "Pseudo",
  "version": "1.0",
  "description": "Bleu nuit, accent cyan.",
  "base": "dark",
  "colors": {
    "accent": "#38bdf8",
    "background": "#0f172a",
    "surface": "#1e293b",
    "text": "#e2e8f0",
    "muted": "#94a3b8",
    "line": "#334155"
  },
  "effect": "none",
  "radius": 8,
  "font": "Segoe UI"
}
```

## Champs

- `id` : minuscules, chiffres et tirets (2 à 30). Un thème importé avec le même
  `id` qu'un thème déjà installé le met à jour. Les `id` des thèmes fournis
  (verre, mica, minuit…) sont réservés.
- `name` : 1 à 40 caractères. `author`, `version`, `description` : facultatifs.
- `base` : `auto` (clair ou sombre comme Windows), `light` ou `dark`.
- `colors` : toutes facultatives, en `#rrggbb` (ou `#rgb`). Une couleur absente
  reste celle de Windows.
  - `background` : le fond de la fenêtre ;
  - `surface` : les cartes, champs et boutons ;
  - `text` et `muted` : le texte et le texte secondaire ;
  - `line` : les bordures ;
  - `accent` : boutons principaux, sélection. Le texte posé dessus (noir ou
    blanc) est choisi par Déclic pour rester lisible.
- `darkColors` : avec `base: "auto"`, les couleurs utilisées quand Windows est
  en sombre (sinon `colors` sert dans les deux cas).
- `effect` : `none`, `acrylic` (ce qui est derrière la fenêtre, flouté) ou
  `mica` (la teinte du fond d'écran). Les deux demandent Windows 11 version
  22H2 ou plus récente ; ailleurs, le thème reste opaque, avec ses couleurs.
- `opacity` : avec un effet, l'opacité du fond, de 0,15 (très transparent) à 1.
- `radius` : arrondi des cartes et boutons, de 0 à 20 px.
- `font` : nom d'une police installée sur le PC (lettres, chiffres, espaces,
  tirets). Absente du PC, Déclic reprend Segoe UI.

L'appli et le mini-lanceur peuvent avoir des thèmes différents (Réglages ›
Apparence › Thème du mini-lanceur).

## Conseils

- Vérifier le contraste : `text` sur `surface` doit rester lisible (4,5:1 au
  moins), `muted` aussi.
- Avec un effet, garder des cartes assez opaques : Déclic ajoute de lui-même
  un peu d'opacité aux cartes par rapport au fond.
- Les couleurs des touches de raccourcis ne changent pas : elles restent
  celles choisies pour chaque raccourci.
