# Contributing to Declic

*Version française plus bas.*

Thanks for taking a look! Declic is a one-person project, so I keep things simple.

## Before writing code

Please **open an issue or a forum thread first** for anything bigger than a small fix. That way we can agree on the idea before you spend time on it. Bugs go to the [Issues](https://github.com/Mortyfly/declic-versions/issues); ideas go to the [forum](https://github.com/Mortyfly/declic-versions/discussions).

**You don't need to touch the code to add a connection** to another app. A `.declicplugin` file (JSON) is enough, see the [guide](src/web/dev/CONNECTIONS.md). Share it in the forum's *Show and tell* section.

## A few house rules

- **Everything is optional.** A new feature goes into the module system (it can be hidden), not straight onto the home screen.
- **Nothing is ever deleted automatically** on the user's PC: use the 30-day trash, and make it undoable.
- **Every UI string is translated**: French in the code, English in `src/web/i18n/en.json`. `go test ./...` checks that nothing is missing.
- **French UI text is impersonal**: no « tu », no « vous » (« Choisir un dossier », « Rien n'est supprimé »).
- **Security first**: the editor stays on `127.0.0.1`, the phone bridge stays on the local network, and nothing new runs remotely unless the user allowed it.
- No new dependency without talking about it first. They are vendored in `vendor/`.

## Checking your change

```sh
go test ./...
./build.sh
```

`*_windows.go` files hold the real Windows integration. `platform_other.go` and the `*_other.go` files simulate it, so the tests also run on Linux (that's what CI does).

By contributing, you agree that your code is released under the [GPL v3](LICENSE).

---

# Contribuer à Declic

Merci de passer par ici ! Declic est le projet d'une seule personne, alors je fais simple.

- **Ouvrir d'abord une Issue ou un sujet sur le forum** pour tout ce qui dépasse une petite correction, afin qu'on se mette d'accord sur l'idée.
- **Pas besoin de toucher au code pour ajouter une connexion** : un fichier `.declicplugin` suffit, voir le [guide](src/web/dev/CONNEXIONS.md).
- Les règles de la maison sont celles ci-dessus : tout est à la carte, rien n'est supprimé automatiquement, chaque texte est traduit, les textes français restent impersonnels (ni « tu » ni « vous »), la sécurité passe d'abord, et pas de nouvelle dépendance sans en parler.
- Pour vérifier une modification, lancer `go test ./...` puis `./build.sh`.
