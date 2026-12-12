module declic

go 1.24

require (
	github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808
	github.com/pdfcpu/pdfcpu v0.9.1
	golang.org/x/sys v0.0.0-20210218145245-beda7e5e158e
)

require (
	github.com/hhrutter/lzw v1.0.0 // indirect
	github.com/hhrutter/tiff v1.0.1 // indirect
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	github.com/mattn/go-runewidth v0.0.16 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	golang.org/x/image v0.21.0 // indirect
	golang.org/x/text v0.19.0 // indirect
	gopkg.in/yaml.v2 v2.4.0 // indirect
)

// golang.org/x/sys est récupéré depuis son miroir GitHub officiel.
replace golang.org/x/sys => github.com/golang/sys v0.30.0

// Bibliothèque PDF (pdfcpu, Apache 2.0) et ses dépendances, depuis leurs miroirs GitHub.
replace (
	golang.org/x/image => github.com/golang/image v0.21.0
	golang.org/x/text => github.com/golang/text v0.19.0
	gopkg.in/check.v1 => github.com/go-check/check v0.0.0-20161208181325-20d25e280405
	gopkg.in/yaml.v2 => github.com/go-yaml/yaml v2.4.0+incompatible
)
