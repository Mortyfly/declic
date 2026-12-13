# Declic

<p align="center"><b>Français</b> · <a href="#english">English</a></p>

**Raccourcis, télécommande et automatisations pour Windows, avec le téléphone en renfort (iPhone, iPad, Android).**

<p align="center">
  <a href="https://declic.run/"><img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/video/apercu-fr.jpg" alt="Présentation vidéo de Declic (78 s)" width="100%"></a><br>
  <sub>▶ Présentation en vidéo (78 s) et captures : <a href="https://declic.run/">le site de Declic</a></sub>
</p>

<p align="center">
  <a href="https://github.com/Mortyfly/declic-versions/releases/latest/download/Declic.exe"><b>⬇ Télécharger Declic pour Windows</b></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Mortyfly/declic-versions/releases/latest">Toutes les versions</a>
</p>

<p align="center">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/fr/02-telecommande.png" alt="La télécommande sur le téléphone" width="49%">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/fr/03-raccourcis.png" alt="L'éditeur de raccourcis" width="49%">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/fr/04-recherche.png" alt="La recherche au clavier" width="49%">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/fr/05-pc-telephone.png" alt="PC et téléphone" width="49%">
</p>

> Ce dépôt contient le **code source**. L'appli prête à l'emploi (`Declic.exe`) se télécharge depuis
> [Mortyfly/declic-versions](https://github.com/Mortyfly/declic-versions/releases/latest), qui est aussi
> l'adresse des mises à jour automatiques.

Declic tient dans un seul fichier, `Declic.exe`, sans installation ni compte.

- **Raccourcis** : des étapes à enchaîner (près de 80 actions : fichiers, images, presse-papier, Windows, web, iPhone) avec de la vraie logique (Si/Sinon, Répéter, Menu, variables, calculs, dates, listes, JSON).
- **Accueil** façon Stream Deck, **recherche** façon Spotlight (Ctrl+Alt+Espace : applis, fichiers, réglages, calculs), raccourcis clavier, icônes Windows, menu près de l'horloge, iPhone.
- **Automatisations** : au démarrage, à heure fixe, quand une appli s'ouvre ou se ferme, quand une clé USB est branchée, quand un fichier arrive de l'iPhone.
- **Pont iPhone** (sur le Wi-Fi de la maison) : télécommande à ajouter à l'écran d'accueil, presse-papier partagé (texte et images), photos et fichiers dans les deux sens, menu « Envoyer vers > iPhone » de l'Explorateur.
- **Notifications sur le téléphone**, même hors de chez soi : envoyées directement par le PC, chiffrées de bout en bout, sans compte ni appli à installer (ntfy reste possible en option).
- **Outils du quotidien** : historique du presse-papier, reconnaissance de texte (OCR) hors ligne, rangement automatique des téléchargements (jamais de suppression).
- **Abréviations** (« ;adr » → adresse complète, partout) et **menu du texte sélectionné** (Ctrl+Alt+X : majuscules, nettoyer, traduire, envoyer au téléphone…).
- **Plusieurs PC** pilotés depuis la même télécommande (appairage par code), joints par leur nom réseau `declic-nom.local` : l'adresse IP peut changer.
- **Galerie** de raccourcis prêts à l'emploi, **partage** par fichiers `.declic`, **corbeille** de 30 jours.

## Installation

1. Télécharger `Declic.exe` depuis la page [des versions](https://github.com/Mortyfly/declic-versions/releases/latest).
2. Le ranger dans un dossier fixe (par exemple `Documents\Declic`), puis le lancer.
3. Windows SmartScreen peut prévenir que l'éditeur est inconnu : « Informations complémentaires » puis « Exécuter quand même ». Autoriser ensuite Declic dans le pare-feu pour les réseaux privés (nécessaire pour l'iPhone).

Configuration requise : Windows 10 ou 11, 64 bits. La fenêtre utilise WebView2 (présent sur Windows 11 et les Windows 10 à jour) ; à défaut, Declic s'ouvre dans Edge.

## Sécurité et confidentialité

- L'éditeur n'écoute que sur `127.0.0.1` et exige un secret local.
- Le pont iPhone écoute sur le réseau local et exige un jeton (modifiable à tout moment). Seuls les raccourcis marqués « Accessible depuis l'iPhone » peuvent être lancés à distance.
- Aucune donnée ne quitte le PC, sauf les notifications choisies : chiffrées pour le téléphone, elles passent par le service de notifications d'Apple ou de Google sans pouvoir y être lues (ou par ntfy, au choix).
- Les données (raccourcis, réglages, journal) sont dans `%APPDATA%\Declic`.

## Licence et contributions

Declic est un logiciel libre sous licence [GNU GPL v3](LICENSE) (ou toute version ultérieure) : libre de l'utiliser, l'étudier, le modifier et le redistribuer, en gardant la même licence. Les bibliothèques intégrées gardent leurs propres licences, voir [LICENCES-TIERS.txt](LICENCES-TIERS.txt).

Projet personnel, gratuit, en bêta et sans garantie. Bugs : [Issues](https://github.com/Mortyfly/declic-versions/issues). Idées, raccourcis et connexions partagés : [forum](https://github.com/Mortyfly/declic-versions/discussions). Créer une connexion : [guide](src/web/dev/CONNEXIONS.md). S'il rend service : [un café sur Ko-fi](https://ko-fi.com/mortyfly), du montant de son choix.

## Compiler

```sh
./build.sh
```

Go 1.24 ou plus récent ; les dépendances sont incluses dans `vendor/`. Publier une version (mise à jour en un clic chez les utilisateurs) : voir [PUBLIER.md](PUBLIER.md).

Retoucher l'interface sans recompiler : lancer Declic avec `DECLIC_WEBDIR` pointant sur le dossier `src/web/` (les pages et `/static/` sont alors lus sur le disque) et, pour ne pas toucher aux vraies données, `DECLIC_DATA` sur un dossier de test. Réservé au développement.

## Organisation du code

Le code de l'appli est dans [`src/`](src) (les chemins du tableau sont relatifs à ce dossier). À la racine : la documentation, [`pages/`](pages) (site [declic.run](https://declic.run/) et page des notifications), [`packaging/`](packaging) (édition Microsoft Store) et `vendor/` (dépendances).

| Fichier | Rôle |
| --- | --- |
| `engine.go`, `flow.go`, `textops.go` | Moteur d'exécution, blocs (Si, Répéter, Menu), variables `{{…}}` |
| `catalog2.go`, `actions2.go`, `calc.go`, `fileops.go`, `webops.go` | Actions 0.4 : logique, listes, fichiers, images, Windows, web, iPhone |
| `server4.go` | Lanceur, partage `.declic`, rapport de problème |
| `update.go` | Mises à jour en un clic (GitHub Releases, empreinte SHA-256, retour arrière) |
| `docs.go`, `docs_actions.go`, `pdf_windows.go`, `scan.go`, `qr.go` | PDF, Office, tableaux, scanner iPhone, QR codes |
| `automation2.go`, `sense_windows.go` | Déclencheurs : appareils, Wi-Fi, alimentation, verrouillage, dossiers, presse-papier |
| `theme_windows.go` | Thème Windows 11 : clair/sombre, couleur d'accent, barre de titre |
| `mdns.go`, `peers.go` | Nom réseau du PC (mDNS), découverte des autres PC, appairage d'un téléphone |
| `expander.go`, `textexpand_windows.go` | Abréviations (surveillance du clavier, remplacement) |
| `selection.go` | Menu du texte sélectionné |
| `trash.go` | Corbeille des raccourcis |
| `batteries.go`, `hidpp.go`, `hid_windows.go`, `battery_windows.go` | Batteries des appareils sans fil : Logitech (HID++ 2.0, d'après la spécification publique) et Bluetooth (niveau connu de Windows), dernier niveau gardé, alerte sous 15 % |
| `automation.go` | Déclencheurs automatiques |
| `server.go` | Éditeur local et pont iPhone (HTTP) |
| `outbox.go`, `ntfy.go` | Envois vers l'iPhone, notifications ntfy (option) |
| `webpush.go`, `push_routes.go` | Notifications web : clés du PC (VAPID), chiffrement (RFC 8291), inscription par la page HTTPS |
| `../pages/notif/` | Page « Declic Notifs » publiée avec le site (declic.run/notif) : autorise et reçoit les notifications |
| `media_fallback_windows.go` | Lecture en cours : lecteurs non déclarés à Windows (reconnus au son), durée lue chez Cider |
| `cliphistory.go`, `sorter.go` | Historique du presse-papier, rangement |
| `templates.go` | Galerie de modèles |
| `plugins.go`, `plugin_obs.go`, `ws.go`, `dpapi_windows.go` | Connexions (plugins) : manifeste, registre, secrets chiffrés, OBS Studio par WebSocket — format dans [PLUGINS.md](PLUGINS.md) |
| `*_windows.go` | Intégration Windows (zone de notification, presse-papier, raccourcis clavier, OCR, captures, fenêtre WebView2) |
| `platform_other.go` | Implémentation simulée pour les tests hors Windows |
| `web/` | Interface (HTML/CSS/JS sans framework) et télécommande iPhone |
| `web/console.css`, `web/console-mini.css` | Style « Console » (châssis, touches à voyant, écrans verts) : l'appli, puis les petites fenêtres (QR, appairage, dépôt, partage). Le mini-lanceur et la télécommande en ont une copie dans leur page |
| `web/fonts/` | Polices Barlow, Barlow Condensed et Doto (licence OFL, voir LICENCES-TIERS.txt), servies aussi par le pont du téléphone |
| `web/mascot.js` | Declic, la mascotte (pointeur en pixels, animations, humeurs, poses, accessoires), sur le PC et le téléphone |
| `web/mascot-roam.js` | Ses balades dans l'appli (rebords, murs, barres, sieste, réactions, attraper-lancer), PC et téléphone |
| `tools/mascot/icons.go` | Génère les icônes (`assets/app.ico`, `web/icon-*.png`, images du Store) depuis le même dessin : `go run tools/mascot/icons.go` |
| `tools/winres/res2syso.go` | Refait `rsrc_windows_amd64.syso` (icône, manifeste, infos de version de l'exe) sous Windows sans windres : `rc.exe` du SDK Windows, puis ce convertisseur |

Bibliothèques tierces : [go-webview2](https://github.com/jchv/go-webview2) (MIT), [go-winloader](https://github.com/jchv/go-winloader) (ISC), [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) (BSD), [qrcode-generator](https://github.com/kazuhikoarase/qrcode-generator) (MIT), [pdfcpu](https://github.com/pdfcpu/pdfcpu) (Apache 2.0), [Fluent UI System Icons](https://github.com/microsoft/fluentui-system-icons) (MIT).

---

## English

**Shortcuts, a phone remote and automations for Windows.** Declic is a free, open-source (GPL v3) app in one
`Declic.exe`: build shortcuts without code, turn an iPhone, iPad or Android phone into a Stream Deck-style
remote, search from the keyboard, share the clipboard and files with the phone, and let automations run on
their own. Interface in English and French.

<p align="center">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/en/02-remote.png" alt="The phone remote" width="49%">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/en/03-shortcuts.png" alt="The shortcut editor" width="49%">
</p>

- [Download Declic for Windows](https://github.com/Mortyfly/declic-versions/releases/latest/download/Declic.exe) · [Website and 78-second video](https://declic.run/en/)
- This repository holds the source code; releases and automatic updates come from [Mortyfly/declic-versions](https://github.com/Mortyfly/declic-versions/releases/latest).
- Build: `./build.sh` (Go 1.24+, dependencies vendored). The app's code lives in [`src/`](src). Bugs: [Issues](https://github.com/Mortyfly/declic-versions/issues). Ideas and shared shortcuts or connections: [forum](https://github.com/Mortyfly/declic-versions/discussions). Build a connection: [guide](src/web/dev/CONNECTIONS.md).
- If it's useful: [a coffee on Ko-fi](https://ko-fi.com/mortyfly), any amount.

