# Contenu à publier dans le dépôt des versions (Mortyfly/declic-versions)

Ce dossier `pages/` reprend l'arborescence du dépôt public des versions :

- `notif/` : la page « Déclic Notifs » (GitHub Pages) qui autorise les
  notifications web sur le téléphone. Adresse attendue par l'appli :
  `https://mortyfly.github.io/declic-versions/notif/` (modifiable à la
  compilation : `-X main.pushPageURL=…`).
- `CONFIDENTIALITE.md` : politique de confidentialité à jour.
- `.github/ISSUE_TEMPLATE/` : formulaires de signalement (bug, idée).
- `.nojekyll` : sert les fichiers tels quels.

Publication : copier ces fichiers à la racine du dépôt des versions, puis
Settings › Pages › Deploy from a branch › `main` / `(root)`.
Ce fichier-ci ne se copie pas.
