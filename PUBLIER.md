# Publier Declic (sans aide)

Une fois en place (20 minutes, une seule fois), une version se publie en 3 clics depuis le site de GitHub, même depuis un téléphone. Les PC des utilisateurs la proposent alors en un clic.

## Mise en place (une fois)

1. **Compte GitHub** : à créer sur github.com (gratuit).
2. **Dépôt du code, public** : « New repository », nom `declic`, cocher **Public** (logiciel libre, licence GPL v3). Y envoyer tout le dossier du code source (le plus simple : GitHub Desktop, « Add local repository », puis « Publish »).
3. **Dépôt des versions, public** : « New repository », nom `declic-versions`, cocher **Public** et « Add a README ». Seuls les `Declic.exe` publiés, la présentation et la page des notifications y apparaissent. Les PC des utilisateurs y cherchent les mises à jour (un dépôt privé leur serait invisible).
4. **Clé de publication** : avatar › Settings › Developer settings › Personal access tokens › **Fine-grained tokens** › Generate new token.
   - Repository access : *Only select repositories* › `declic-versions`.
   - Permissions › Repository permissions › **Contents : Read and write**.
   - Expiration : 1 an (noter la date : il faudra la renouveler).
   - Copier le jeton affiché (il ne sera plus montré).
5. **Dans le dépôt `declic`** : Settings › Secrets and variables › Actions.
   - Onglet *Secrets* › New repository secret : nom `RELEASES_TOKEN`, valeur : le jeton.
   - Onglet *Variables* › New repository variable : nom `RELEASES_REPO`, valeur `pseudo/declic-versions`.

## Publier une version

1. Dépôt `declic` › onglet **Actions** › **Publier une version** › **Run workflow**.
2. Remplir :
   - **Numéro** : par exemple `0.9.1` (toujours plus grand que le précédent).
   - **Ce qui change** : 2 ou 3 lignes simples. C'est ce que les utilisateurs liront avant d'installer.
   - **Version bêta** : cocher pour ne la proposer qu'aux personnes qui ont activé « Recevoir aussi les versions bêta ».
3. **Run workflow**. En 3 à 5 minutes : tests, compilation, publication. Pastille verte = c'est en ligne.

Si c'est rouge, ouvrir l'exécution pour lire l'étape en échec : le plus souvent, un numéro déjà utilisé, ou le jeton expiré (refaire l'étape 4 et mettre le nouveau jeton dans le secret).

## Bon à savoir

- Les PC vérifient une fois au démarrage (20 secondes après), puis à la demande dans Réglages › Mises à jour.
- Chaque version publie `Declic.exe` et son empreinte `Declic.exe.sha256` : Declic refuse un fichier qui ne correspond pas.
- Le lien de téléchargement à donner aux testeurs : `https://github.com/pseudo/declic-versions/releases/latest`.
- Retirer une version ratée : dans `declic-versions` › Releases, la supprimer (ou la repasser en *Pre-release*) : les PC reviennent à la précédente comme dernière version proposée. Ceux qui l'ont déjà installée auront la suivante.
- Sans dépôt séparé : ni secret ni variable, tout se publie alors dans `declic`.
- Compiler sur un PC sans GitHub : `./build.sh` (Go 1.24). Avec `DECLIC_REPO=pseudo/declic-versions ./build.sh`, l'exe sait où chercher ses mises à jour.

## Site de présentation

Le site (https://mortyfly.github.io/declic-versions/) est servi par GitHub Pages depuis le dépôt `declic-versions`. Sa source est dans `pages/site/` : `build.py` (textes FR et EN, structure), `site.css`, `site.js` ; Clic vient tel quel de `web/mascot.js`.

1. Cloner `declic-versions`, puis : `python pages/site/build.py CHEMIN/declic-versions`.
2. Vérifier en local (`python -m http.server` dans ce dossier), puis commiter et pousser `declic-versions`.

Images (`assets/shots/fr|en/1..8.webp`, découpées dans les captures du Store) et vidéos (`video/`) restent dans `declic-versions`.

## Antivirus (Windows Defender)

Tant que `Declic.exe` n'est pas signé (Microsoft Store ou certificat de signature), Defender peut le prendre pour un programme suspect (alerte « Bearfoos!ml » : une supposition de son modèle, pas un virus connu). Après chaque publication, avant de donner le lien aux testeurs :

1. Télécharger le `Declic.exe` publié.
2. Ouvrir https://www.microsoft.com/wdsi/filesubmission › **Software developer** › se connecter avec un compte Microsoft.
3. Produit : *Microsoft Defender Antivirus*, déposer l'exe, choisir **Incorrectly detected**, puis une phrase : « Declic, utilitaire de raccourcis pour Windows, éditeur : MortyFly ».

Microsoft répond en général sous quelques jours ; une fois validé, ce fichier précis n'est plus signalé. Chaque version étant un nouveau fichier, c'est à refaire à chaque publication tant que l'exe n'est pas signé.

## Version Microsoft Store

Chaque exécution de « Publier une version » produit aussi le paquet Store,
`Declic-X.Y.Z.msix` : dans l'exécution terminée, en bas de la page, rubrique
**Artifacts** › `Declic-Store-X.Y.Z` (un .zip qui contient le .msix). La
version GitHub ne change pas.

Différences de la version Store (même code, compilé avec `-tags store`) :
Windows isole le dossier AppData et le registre de l'utilisateur pour une
appli du Store (l'autorisation `unvirtualizedResources` a été refusée en
octobre 2026). Donc, dans la version Store :

- pas de mise à jour par GitHub (le Store s'en charge) ;
- démarrage avec Windows déclaré dans le paquet (Paramètres › Applications ›
  Démarrage) ;
- icônes de raccourcis sur le Bureau seulement (pas dans le menu Démarrer) ;
- pas d'entrée « Envoyer vers › Téléphone » ni d'entrées au clic droit de
  l'Explorateur, pas de réglage « menu clic droit complet » ;
- fichiers `.declic` ouverts par double-clic (déclarés dans le paquet).

Données : la version Store a son propre dossier (rangé par Windows dans
`%LOCALAPPDATA%\Packages\MortyFly.Dclic_…\LocalCache\Roaming\Declic`).
Au premier lancement, elle voit les raccourcis de la version téléchargée.
Ensuite, les échanges se font depuis la version téléchargée : Réglages ›
Sauvegarde et partage › « Version Microsoft Store » (reprendre ou copier,
avec une sauvegarde à chaque fois). Ne lancer qu'une version à la fois.

### Première soumission (une seule fois)

Partner Center › Applications et jeux › Declic › **Démarrer la soumission** :

1. **Tarification et disponibilité** : Gratuit. Visibilité : **Audience
   privée**, avec un groupe de clients (Impliquer › Groupes de clients) qui
   contient les adresses de compte Microsoft des testeurs.
2. **Propriétés** : catégorie *Productivité* (ou *Utilitaires et outils*).
   **URL de la politique de confidentialité** obligatoire : publier le texte
   de `packaging/store/CONFIDENTIALITE.md` (par exemple comme page du dépôt
   public `declic-versions`) après y avoir mis une adresse de contact.
3. **Classifications par âge** : questionnaire (pas de contenu sensible ;
   l'appli communique en réseau local).
4. **Packages** : déposer le `.msix`.
5. **Fiche du Store** (français) : description, au moins une capture d'écran
   (1366×768 ou plus).
6. **Options de soumission** › justification de la fonction restreinte, à
   coller tel quel :

   > runFullTrust: Declic is a classic Win32 desktop app (shortcut launcher
   > and automation tool, like Apple Shortcuts). It needs full trust to run
   > user-defined actions: open apps and files, global hotkeys, system tray
   > icon, local network server for the user's own phone remote.

   (`unvirtualizedResources` n'est plus demandée.)

Les versions suivantes : nouvelle soumission, seul le paquet change. (Plus
tard, cette étape pourra être automatisée depuis GitHub avec des
identifiants Partner Center.)
