//go:build !windows

package main

func topApps() []AppLoad {
	return []AppLoad{{"Declic", 1.2, 88}, {"Navigateur", 12.4, 1840}, {"Discord", 2.1, 412}}
}
