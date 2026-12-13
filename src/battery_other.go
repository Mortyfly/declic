//go:build !windows

package main

// Hors Windows (tests) : aucun appareil réel.
func readBatteries() []batteryDevice { return nil }
