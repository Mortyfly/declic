# Declic

<p align="center"><a href="README.md">English</a> · <b>Français</b></p>

<p align="center"><a href="https://ko-fi.com/mortyfly"><img src="https://img.shields.io/badge/Ko--fi-soutenir%20Declic-FF5E5B?logo=ko-fi&logoColor=white" alt="Soutenir Declic sur Ko-fi"></a></p>

**Raccourcis, télécommande et automatisations pour Windows, avec le téléphone en renfort.**

Je voulais l'appli Raccourcis de l'iPhone sur mon PC, et un Stream Deck sans avoir à en acheter un. J'ai donc fait Declic : une appli libre et gratuite qui tient dans un seul `Declic.exe`, sans installation ni compte. Elle existe en français et en anglais.

<p align="center">
  <a href="https://declic.run/"><img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/video/apercu-fr.jpg" alt="Présentation vidéo de Declic (78 s)" width="100%"></a><br>
  <sub>▶ Vidéo de 78 s et captures sur <a href="https://declic.run/">declic.run</a></sub>
</p>

<p align="center">
  <a href="https://github.com/Mortyfly/declic-versions/releases/latest/download/Declic.exe"><b>⬇ Télécharger Declic pour Windows</b></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Mortyfly/declic-versions/releases/latest">Toutes les versions</a>
</p>

<p align="center">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/fr/02-telecommande.png" alt="La télécommande sur le téléphone" width="49%">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/fr/03-raccourcis.png" alt="L'éditeur de raccourcis" width="49%">
</p>

## Ce que ça fait

- **Raccourcis** : des étapes à enchaîner sans écrire de code. Il y en a environ 130 (fichiers, images, presse-papier, réglages Windows, web, téléphone), avec de la vraie logique : Si/Sinon, Répéter, Menu, variables, calculs, dates, listes, JSON.
- **Télécommande sur le téléphone** : l'iPhone, l'iPad ou l'Android devient un panneau façon Stream Deck. Tout passe par le navigateur, rien à installer sur le téléphone.
- **PC ↔ téléphone** : presse-papier partagé (texte et images), photos et fichiers dans les deux sens, notifications sur le téléphone même hors de chez soi.
- **Recherche au clavier** façon Spotlight (Ctrl+Alt+Espace) : applis, fichiers, réglages, calculs.
- **Automatisations** : au démarrage, à heure fixe, quand une appli s'ouvre, quand une clé USB est branchée, quand un fichier arrive du téléphone…
- **Widgets** : musique, performances, météo, horloge… sur le PC, le téléphone ou la tablette, à la taille voulue, jusqu'à la page entière où l'horloge prend le relais quand rien ne joue.
- **Connexions** à d'autres applis : OBS, Home Assistant, Steam, Voicemeeter, Discord, ou la sienne avec un petit fichier JSON ([guide](src/web/dev/CONNEXIONS.md)).
- Des petits outils du quotidien : historique du presse-papier, reconnaissance de texte (OCR) hors ligne, abréviations, rangement des téléchargements (rien n'est jamais supprimé).

Tout est à la carte : on choisit un profil (Essentiel, Gamer-streamer, Bureau-études, Tout) et on masque ce qui ne sert pas.

## Confidentialité et sécurité, en bref

- L'éditeur n'écoute que sur `127.0.0.1` et exige un secret local.
- Le pont du téléphone ne répond que sur le réseau local, avec un jeton modifiable à tout moment. Seuls les raccourcis marqués « accessible depuis le téléphone » peuvent être lancés à distance.
- Rien n'est envoyé à l'éditeur. Declic ne contacte un service extérieur que pour les fonctions qui en ont besoin (météo, taux de change, mises à jour, connexions réglées). Les notifications vers le téléphone sont chiffrées de bout en bout.
- L'extension de navigateur, facultative, ne lit que les sites autorisés et ne parle qu'à Declic sur `127.0.0.1`, avec une clé à elle. Les pochettes viennent des serveurs d'images de ces sites.
- Les données sont dans `%APPDATA%\Declic`.

Pour signaler un problème de sécurité, merci de le faire en privé : voir [SECURITY.md](.github/SECURITY.md).

## Compiler

Il faut Go 1.24 ou plus récent. Les dépendances sont incluses dans `vendor/`, rien à télécharger.

```sh
./build.sh          # tests + dist/Declic.exe
go test ./...       # tests seuls
```

Le code de l'appli est dans [`src/`](src). Le plan du code se trouve dans [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Participer

- Bugs : [Issues](https://github.com/Mortyfly/declic-versions/issues)
- Idées, raccourcis et connexions partagés : [le forum](https://github.com/Mortyfly/declic-versions/discussions)
- Code : voir [CONTRIBUTING.md](CONTRIBUTING.md)

Declic est un projet personnel, gratuit, en bêta et sans garantie. S'il rend service, [un café sur Ko-fi](https://ko-fi.com/mortyfly) fait toujours plaisir, mais n'est jamais attendu.

## Licence

[GNU GPL v3](LICENSE) ou toute version ultérieure. Les bibliothèques intégrées gardent leurs propres licences : voir [LICENCES-TIERS.txt](LICENCES-TIERS.txt).
