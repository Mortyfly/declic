# Declic — Politique de confidentialité

*Dernière mise à jour : 22 décembre 2026. Éditeur : MortyFly.*

Declic est une application Windows de raccourcis, avec une télécommande pour
le téléphone. Elle fonctionne sur l'ordinateur de la personne qui l'utilise.

## Ce que Declic ne fait pas

- Aucun compte, aucune inscription.
- Aucune donnée personnelle envoyée à l'éditeur : pas de statistiques
  d'usage, pas de publicité, pas de traceur. L'éditeur n'a aucun serveur
  qui recevrait des données des utilisateurs.

## Ce qui reste sur l'ordinateur

Raccourcis, réglages, historique du presse-papier (si activé), index de la
recherche de fichiers et journal de diagnostic sont enregistrés localement,
dans le dossier des données de Declic. Ils peuvent être supprimés à tout
moment (Réglages › Réinitialiser, ou désinstallation).

Pour le tempo et la forme d'onde, Declic mesure le niveau du son joué par
l'ordinateur, jamais celui du micro ; aucun son n'est enregistré.
L'enregistreur de gestes n'écoute le clavier et la souris que pendant un
enregistrement lancé à la main, et laisse de côté les champs de mot de passe.

## Réseau

- **Téléphone** : la télécommande se connecte directement à l'ordinateur sur
  le réseau local (Wi-Fi de la maison), protégée par un jeton secret. Rien
  ne passe par un serveur de l'éditeur.
- **Notifications vers le téléphone** (si activées) : l'ordinateur chiffre
  chaque notification pour le téléphone, puis la remet au service de
  notifications du téléphone (Apple, Google ou Mozilla), qui l'achemine sans
  pouvoir la lire. La page « Declic Notifs » qui sert à les activer est une
  page fixe hébergée sur GitHub Pages : elle ne collecte rien, et
  l'abonnement du téléphone est renvoyé à l'ordinateur par le Wi-Fi. Les
  dernières notifications restent sur le téléphone.
- **Fonctions choisies par l'utilisateur** : certaines actions contactent un
  service seulement quand elles sont utilisées (météo et heures du soleil par
  Open-Meteo, taux de change par Frankfurter, adresse IP publique par ipify,
  notifications ntfy si ntfy est réglé, recherche web, page web surveillée, assistant IA local ou en ligne réglé par
  l'utilisateur, connexions comme OBS ou Home Assistant). Les données
  échangées sont celles nécessaires à l'action, avec le service choisi.
- **Extension de navigateur** (facultative) : elle lit le titre, la pochette,
  la file d'attente et l'état de lecture, seulement sur les sites autorisés
  un par un (YouTube, Spotify, Deezer…), et ne les transmet qu'à Declic, sur
  le même ordinateur. Les pochettes sont chargées depuis les serveurs
  d'images de ces sites.
- **Mises à jour** : la version téléchargée demande à GitHub, peu après le
  démarrage, quelle est la dernière version publiée (une simple lecture, rien
  d'autre n'est envoyé) ; la version Microsoft Store est mise à jour par le
  Store.

## Diagnostic

« Signaler un problème » crée un rapport sur l'ordinateur. Il n'est envoyé à
personne : c'est l'utilisateur qui choisit de le partager.

## Contact

Les questions et les problèmes se signalent sur GitHub, dans les « Issues »
du dépôt des versions : https://github.com/Mortyfly/declic-versions/issues

*English version: [PRIVACY.md](PRIVACY.md).*
