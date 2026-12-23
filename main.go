// Package crlpoksi adalah entri Google Cloud Functions gen2 (pola
// gocroot/gcp: fungsi HTTP terdaftar di init(), entry point "WebHook").
//
// Deploy: lihat .github/workflows/main.yml.
package crlpoksi

import (
	"log"
	"net/http"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/route"
	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
)

func init() {
	config.SetEnv()
	if err := config.Validate(); err != nil {
		// Konfigurasi tidak lengkap: jangan berjalan dengan nilai bawaan yang
		// salah; setiap permintaan dijawab 503 dan penyebabnya masuk log.
		log.Printf("[init] KONFIGURASI TIDAK LENGKAP: %v", err)
		functions.HTTP("WebHook", func(w http.ResponseWriter, r *http.Request) {
			helper.WriteError(w, http.StatusServiceUnavailable, "konfigurasi server belum lengkap")
		})
		return
	}
	// Koneksi MongoDB dibuka lazy pada permintaan pertama (helper.DB) dan dicoba
	// ulang bila gagal; tidak ada koneksi di sini.
	functions.HTTP("WebHook", route.URL)
}
