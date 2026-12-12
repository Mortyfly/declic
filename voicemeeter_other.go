//go:build !windows

package main

import "errors"

func vmLogin() error                     { return errors.New("Voicemeeter n'existe que sous Windows") }
func vmLogout()                          {}
func vmGet(name string) (float32, error) { return 0, vmLogin() }
func vmSet(script string) error          { return vmLogin() }
