#!/bin/sh
# Compile dist/Declic.exe (Windows 64 bits) depuis Linux, macOS ou Windows.
# Prérequis : Go 1.24+. Les dépendances sont incluses (dossier vendor).
# Pour modifier l'icône ou les infos de version : src/assets/app.rc, puis
#   (cd src/assets && x86_64-w64-mingw32-windres --preprocessor=cpp -c 65001 -O coff -i app.rc -o ../rsrc_windows_amd64.syso)
# Sous Windows sans windres : rc.exe du SDK Windows puis src/tools/winres/res2syso.go
# (mode d'emploi en tête de ce fichier).
set -e
cd "$(dirname "$0")"
go test ./...
GOOS=windows GOARCH=amd64 go vet ./src
# DECLIC_REPO=propriétaire/dépôt active les mises à jour en un clic depuis GitHub.
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w -X main.updateRepo=${DECLIC_REPO:-}" -o dist/Declic.exe ./src
(cd dist && sha256sum Declic.exe > Declic.exe.sha256)
echo "OK : dist/Declic.exe"
