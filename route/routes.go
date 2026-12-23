// Package route berisi dispatcher bergaya GoCroot: satu entri URL() yang
// memilih sub-router berdasarkan awalan path. URL() dipakai oleh GCF
// (main.go) dan server lokal (run/main.go).
package route

import (
	"log"
	"net/http"
	"strings"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/controller"
	"crlpoksi.local/gocroot/helper"
)

// URL adalah dispatcher utama, dipanggil per permintaan HTTP.
func URL(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[panic] %s %s: %v", r.Method, r.URL.Path, rec)
			helper.WriteError(w, http.StatusInternalServerError, "terjadi kesalahan pada server")
		}
	}()
	if config.SetAccessControlHeaders(w, r) {
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")

	p := r.URL.Path
	switch {
	case p == "/":
		controller.Health(w, r)

	case p == "/register" || p == "/login" || p == "/logout" || strings.HasPrefix(p, "/auth/") || p == "/me" || strings.HasPrefix(p, "/me/"):
		handleAuth(w, r)

	case p == "/api/enroll" || p == "/api/enrollments":
		handleEnrollment(w, r)

	case p == "/instrumen":
		if r.Method != http.MethodGet {
			controller.NotFound(w, r)
			return
		}
		controller.Instrumen(w, r)

	case p == "/asesmen/saya" || p == "/asesmen/saya/kirim":
		handleAsesmen(w, r)

	case p == "/admin" || strings.HasPrefix(p, "/admin/"):
		handleAdmin(w, r)

	default:
		controller.NotFound(w, r)
	}
}
