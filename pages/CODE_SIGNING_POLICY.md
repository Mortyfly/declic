# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io/),
certificate by [SignPath Foundation](https://signpath.org/).

*Status: code signing through SignPath Foundation is being set up. Releases
published so far are not signed yet.*

## What is signed

`Declic.exe`, built from the public source code in
[Mortyfly/declic](https://github.com/Mortyfly/declic) by the GitHub Actions
workflow "Publier une version" of that repository, and published in
[Mortyfly/declic-versions](https://github.com/Mortyfly/declic-versions/releases).
No file built elsewhere is signed.

## Team roles

Declic is maintained by one person.

- Committers and reviewers: [MortyFly](https://github.com/Mortyfly)
- Approvers: [MortyFly](https://github.com/Mortyfly)

Changes proposed by others (pull requests) are reviewed before being merged.
Every signing request is approved manually.

## Privacy

Declic sends no data to its publisher: no account, no analytics, no trackers.
It only contacts other systems for the features the user turns on, and asks
GitHub for the latest version number to offer updates. Details:
[privacy policy](PRIVACY.md) (français : [CONFIDENTIALITE.md](CONFIDENTIALITE.md)).
