// genkeys membuat pasangan kunci PASETO V4 public (Ed25519) dalam hex.
//
//	go run ./tools/genkeys
//
// Keluaran dicetak ke terminal; simpan ke .env (lokal) atau Secret Manager
// (produksi). Jangan pernah commit nilai ini.
package main

import (
	"fmt"

	"aidanwoods.dev/go-paseto"
)

func main() {
	sk := paseto.NewV4AsymmetricSecretKey()
	fmt.Printf("PASETO_PRIVATE_KEY=%s\n", sk.ExportHex())
	fmt.Printf("PASETO_PUBLIC_KEY=%s\n", sk.Public().ExportHex())
}
