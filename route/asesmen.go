package route

import (
	"net/http"

	"crlpoksi.local/gocroot/controller"
	"crlpoksi.local/gocroot/helper"
)

// handleAsesmen: akun yang sudah tertaut ke poksi.
//
//	GET /asesmen/saya, PUT /asesmen/saya, POST /asesmen/saya/kirim
func handleAsesmen(w http.ResponseWriter, r *http.Request) {
	m, p := r.Method, r.URL.Path
	poksi := helper.RequireEnrollment
	switch {
	case m == http.MethodGet && p == "/asesmen/saya":
		poksi(controller.GetAsesmenSaya)(w, r)
	case m == http.MethodPut && p == "/asesmen/saya":
		poksi(controller.SimpanAsesmenSaya)(w, r)
	case m == http.MethodPost && p == "/asesmen/saya/kirim":
		poksi(controller.KirimAsesmenSaya)(w, r)
	default:
		controller.NotFound(w, r)
	}
}
