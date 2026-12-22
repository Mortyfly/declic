package main

import "reflect"

// deepCopy copie une valeur avec ses listes, tables et pointeurs : modifier la
// copie ne touche jamais l'original. Beaucoup plus léger qu'un aller-retour
// JSON (la liste des raccourcis est copiée à chaque lecture), et sans oubli
// possible quand un champ s'ajoute.
func deepCopy[T any](v T) T {
	copyRefs(reflect.ValueOf(&v).Elem())
	return v
}

// copyRefs remplace, dans une valeur déjà copiée en surface, tout ce qui est
// partagé avec l'original.
func copyRefs(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		n := reflect.New(v.Type().Elem())
		n.Elem().Set(v.Elem())
		copyRefs(n.Elem())
		v.Set(n)
	case reflect.Slice:
		if v.IsNil() {
			return
		}
		n := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		reflect.Copy(n, v)
		if hasRefs(v.Type().Elem()) {
			for i := range n.Len() {
				copyRefs(n.Index(i))
			}
		}
		v.Set(n)
	case reflect.Map:
		if v.IsNil() {
			return
		}
		n := reflect.MakeMapWithSize(v.Type(), v.Len())
		refs := hasRefs(v.Type().Elem())
		for it := v.MapRange(); it.Next(); {
			e := it.Value()
			if refs {
				c := reflect.New(e.Type()).Elem()
				c.Set(e)
				copyRefs(c)
				e = c
			}
			n.SetMapIndex(it.Key(), e)
		}
		v.Set(n)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				copyRefs(f)
			}
		}
	}
}

// hasRefs : ce type peut-il contenir quelque chose de partagé ?
func hasRefs(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return true
	case reflect.Struct:
		for i := range t.NumField() {
			if hasRefs(t.Field(i).Type) {
				return true
			}
		}
	}
	return false
}
