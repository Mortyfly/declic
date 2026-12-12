//go:build ignore

// Ressources Windows de Declic.exe (icône, manifeste, infos de version) sans
// windres : rc.exe du SDK Windows compile assets/app.rc en .res, ce programme
// le change en objet COFF que l'éditeur de liens de Go intègre tout seul
// (rsrc_windows_amd64.syso). Bibliothèque standard seulement.
//
//	"C:/Program Files (x86)/Windows Kits/10/bin/<version>/x64/rc.exe" /nologo /c65001 /fo assets/app.res assets/app.rc
//	go run tools/winres/res2syso.go assets/app.res rsrc_windows_amd64.syso
//
// Le workflow de publication, lui, passe toujours par windres (Linux).
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
)

type resName struct {
	id  uint16
	str []uint16 // nom en texte (sinon id)
}

func (n resName) less(o resName) bool {
	// Les noms en texte d'abord (triés), puis les numéros (croissants).
	if (n.str != nil) != (o.str != nil) {
		return n.str != nil
	}
	if n.str != nil {
		for i := 0; i < len(n.str) && i < len(o.str); i++ {
			if n.str[i] != o.str[i] {
				return n.str[i] < o.str[i]
			}
		}
		return len(n.str) < len(o.str)
	}
	return n.id < o.id
}

type res struct {
	typ, name resName
	lang      uint16
	data      []byte
}

func readName(b []byte, p int) (resName, int) {
	if binary.LittleEndian.Uint16(b[p:]) == 0xFFFF {
		return resName{id: binary.LittleEndian.Uint16(b[p+2:])}, p + 4
	}
	var s []uint16
	for {
		c := binary.LittleEndian.Uint16(b[p:])
		p += 2
		if c == 0 {
			break
		}
		s = append(s, c)
	}
	return resName{str: s}, p
}

func parseRes(b []byte) []res {
	var out []res
	for p := 0; p+32 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[p:]))
		hsize := int(binary.LittleEndian.Uint32(b[p+4:]))
		q := p + 8
		typ, q := readName(b, q)
		name, q := readName(b, q)
		q = (q + 3) &^ 3
		lang := binary.LittleEndian.Uint16(b[q+6:]) // DataVersion(4) MemoryFlags(2) LanguageId(2)
		data := b[p+hsize : p+hsize+size]
		// La première entrée d'un .res est vide (type 0) : à ignorer.
		if !(typ.str == nil && typ.id == 0) {
			out = append(out, res{typ, name, lang, data})
		}
		p = (p + hsize + size + 3) &^ 3
	}
	return out
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage : go run tools/winres/res2syso.go app.res sortie.syso")
		os.Exit(2)
	}
	in, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	list := parseRes(in)
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.typ.less(b.typ) || b.typ.less(a.typ) {
			return a.typ.less(b.typ)
		}
		if a.name.less(b.name) || b.name.less(a.name) {
			return a.name.less(b.name)
		}
		return a.lang < b.lang
	})

	// Arbre type → nom → langue.
	type langE struct {
		lang uint16
		idx  int
	}
	type nameE struct {
		name  resName
		langs []langE
	}
	type typeE struct {
		typ   resName
		names []*nameE
	}
	var types []*typeE
	same := func(a, b resName) bool { return !a.less(b) && !b.less(a) }
	for i, r := range list {
		if len(types) == 0 || !same(types[len(types)-1].typ, r.typ) {
			types = append(types, &typeE{typ: r.typ})
		}
		t := types[len(types)-1]
		if len(t.names) == 0 || !same(t.names[len(t.names)-1].name, r.name) {
			t.names = append(t.names, &nameE{name: r.name})
		}
		n := t.names[len(t.names)-1]
		n.langs = append(n.langs, langE{r.lang, i})
	}

	// Disposition : tables de répertoires, puis chaînes, puis entrées de
	// données, puis les données (alignées sur 8).
	dirSize := func(n int) int { return 16 + 8*n }
	off := dirSize(len(types))
	typeDir := make([]int, len(types))
	nameDir := map[*nameE]int{}
	for i, t := range types {
		typeDir[i] = off
		off += dirSize(len(t.names))
	}
	for _, t := range types {
		for _, n := range t.names {
			nameDir[n] = off
			off += dirSize(len(n.langs))
		}
	}
	key := func(s []uint16) string { return fmt.Sprint(s) }
	strOff := map[string]int{}
	var strs [][]uint16
	addStr := func(s []uint16) {
		if _, ok := strOff[key(s)]; ok {
			return
		}
		strOff[key(s)] = off
		strs = append(strs, s)
		off += 2 + 2*len(s)
	}
	for _, t := range types {
		if t.typ.str != nil {
			addStr(t.typ.str)
		}
		for _, n := range t.names {
			if n.name.str != nil {
				addStr(n.name.str)
			}
		}
	}
	off = (off + 3) &^ 3
	entryOff := off
	off += 16 * len(list)
	dataOff := make([]int, len(list))
	for i, r := range list {
		off = (off + 7) &^ 7
		dataOff[i] = off
		off += len(r.data)
	}
	sec := make([]byte, (off+3)&^3)
	le := binary.LittleEndian
	writeDir := func(at, named, ids int) {
		le.PutUint16(sec[at+12:], uint16(named))
		le.PutUint16(sec[at+14:], uint16(ids))
	}
	nameField := func(n resName) uint32 {
		if n.str != nil {
			return 0x80000000 | uint32(strOff[key(n.str)])
		}
		return uint32(n.id)
	}
	count := func(names []resName) (int, int) {
		a, b := 0, 0
		for _, n := range names {
			if n.str != nil {
				a++
			} else {
				b++
			}
		}
		return a, b
	}
	var tn []resName
	for _, t := range types {
		tn = append(tn, t.typ)
	}
	a, b := count(tn)
	writeDir(0, a, b)
	for i, t := range types {
		e := 16 + 8*i
		le.PutUint32(sec[e:], nameField(t.typ))
		le.PutUint32(sec[e+4:], 0x80000000|uint32(typeDir[i]))
		var nn []resName
		for _, n := range t.names {
			nn = append(nn, n.name)
		}
		a, b := count(nn)
		writeDir(typeDir[i], a, b)
		for j, n := range t.names {
			e := typeDir[i] + 16 + 8*j
			le.PutUint32(sec[e:], nameField(n.name))
			le.PutUint32(sec[e+4:], 0x80000000|uint32(nameDir[n]))
			writeDir(nameDir[n], 0, len(n.langs))
			for k, l := range n.langs {
				e := nameDir[n] + 16 + 8*k
				le.PutUint32(sec[e:], uint32(l.lang))
				le.PutUint32(sec[e+4:], uint32(entryOff+16*l.idx))
			}
		}
	}
	for _, s := range strs {
		at := strOff[key(s)]
		le.PutUint16(sec[at:], uint16(len(s)))
		for i, c := range s {
			le.PutUint16(sec[at+2+2*i:], c)
		}
	}
	for i, r := range list {
		e := entryOff + 16*i
		le.PutUint32(sec[e:], uint32(dataOff[i])) // corrigé par la relocation
		le.PutUint32(sec[e+4:], uint32(len(r.data)))
		copy(sec[dataOff[i]:], r.data)
	}

	// Objet COFF : en-tête, une section .rsrc, ses relocations, un symbole.
	const hdr, shdr, rel = 20, 40, 10
	secPtr := hdr + shdr
	relPtr := secPtr + len(sec)
	symPtr := relPtr + rel*len(list)
	var o bytes.Buffer
	w := func(v any) { binary.Write(&o, le, v) }
	w(uint16(0x8664)) // AMD64
	w(uint16(1))      // sections
	w(uint32(0))      // date
	w(uint32(symPtr)) // table des symboles
	w(uint32(1))      // symboles
	w(uint16(0))      // en-tête optionnel
	w(uint16(0))      // caractéristiques
	o.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))          // VirtualSize
	w(uint32(0))          // VirtualAddress
	w(uint32(len(sec)))   // SizeOfRawData
	w(uint32(secPtr))     // PointerToRawData
	w(uint32(relPtr))     // PointerToRelocations
	w(uint32(0))          // PointerToLinenumbers
	w(uint16(len(list)))  // relocations
	w(uint16(0))          // numéros de ligne
	w(uint32(0x40000040)) // données initialisées, lecture
	o.Write(sec)
	for i := range list {
		w(uint32(entryOff + 16*i)) // adresse à corriger
		w(uint32(0))               // symbole .rsrc
		w(uint16(3))               // IMAGE_REL_AMD64_ADDR32NB
	}
	o.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))   // valeur
	w(uint16(1))   // section 1
	w(uint16(0))   // type
	o.WriteByte(3) // IMAGE_SYM_CLASS_STATIC
	o.WriteByte(0) // pas d'auxiliaire
	w(uint32(4))   // table des chaînes vide
	if err := os.WriteFile(os.Args[2], o.Bytes(), 0o644); err != nil {
		panic(err)
	}
	fmt.Printf("%s : %d ressources\n", os.Args[2], len(list))
}
