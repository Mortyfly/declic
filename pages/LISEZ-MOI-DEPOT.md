# Contenu à publier dans le dépôt des versions (Mortyfly/declic-versions)

Ce dossier `pages/` reprend l'arborescence du dépôt public des versions :

- `notif/` : la page « Declic Notifs » (GitHub Pages) qui autorise les
  notifications web sur le téléphone. Adresse attendue par l'appli :
  `https://declic.run/notif/` (modifiable à la
  compilation : `-X main.pushPageURL=…`).
- `CONFIDENTIALITE.md` / `PRIVACY.md` : politique de confidentialité (FR / EN).
- `CODE_SIGNING_POLICY.md` : politique de signature (exigée par SignPath).
- `.github/ISSUE_TEMPLATE/` : formulaires de signalement (bug, idée).
- `.nojekyll` : sert les fichiers tels quels.
- `CNAME` : domaine du site (declic.run, DNS chez Cloudflare).

Publication : copier ces fichiers à la racine du dépôt des versions, puis
Settings › Pages › Deploy from a branch › `main` / `(root)`.
Ce fichier-ci ne se copie pas.
