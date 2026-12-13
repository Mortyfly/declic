# How a release is made

Releases are built by GitHub Actions, never on a personal PC, so anyone can check what went into an exe.

1. The maintainer adds an entry at the top of `NOUVEAUTES.txt` (the changelog shown in the app).
2. **Actions › Publier une version › Run workflow**, with the version number, two or three lines on what changed, and whether it's a beta.
3. The workflow ([release.yml](../.github/workflows/release.yml)) then:
   - writes the version number into the code and tests it;
   - builds `Declic.exe` and its `.sha256` checksum;
   - commits « Version X.Y.Z » and tags `vX.Y.Z`;
   - publishes the release in [Mortyfly/declic-versions](https://github.com/Mortyfly/declic-versions/releases). The app checks that repository for updates and verifies the checksum before installing;
   - builds the Microsoft Store package (`.msix`) as an artifact.

The only non-GitHub action (the release uploader) is pinned to a commit hash. Publishing to the releases repository uses a separate token limited to that repository.

Users on the beta channel ("Also get beta versions" in Settings) also get the releases marked as beta.
