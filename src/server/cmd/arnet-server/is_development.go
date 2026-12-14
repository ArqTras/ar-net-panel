//go:build !production

package main

func isProductionBuild() bool {
	return false
}
