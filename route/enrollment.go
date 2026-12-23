package route

import (
	"net/http"

	"crlpoksi.local/gocroot/controller"
	"crlpoksi.local/gocroot/helper"
)

// handleEnrollment:
//
//	Profil lengkap: POST /api/enroll
//	Terlindungi:    GET /api/enrollments
func handleEnrollment(w http.ResponseWriter, r *http.Request) {
	m, p := r.Method, r.URL.Path
	switch {
	case m == http.MethodPost && p == "/api/enroll":
		helper.RequireProfile(controller.Enroll)(w, r)
	case m == http.MethodGet && p == "/api/enrollments":
		helper.RequireAuth(controller.ListMyEnrollments)(w, r)
	default:
		controller.NotFound(w, r)
	}
}
