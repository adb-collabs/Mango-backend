package route

import (
	"net/http"

	"crlpoksi.local/gocroot/controller"
	"crlpoksi.local/gocroot/helper"
)

// handleAdmin: semua rute memerlukan role admin.
//
//	GET  /admin, /admin/dashboard
//	GET  /admin/users, /admin/users/:id
//	POST /admin/users/:id/toggle-active, /admin/users/:id/change-role,
//	     /admin/users/:id/revoke-sessions
//	GET|POST /admin/invite-codes; POST /admin/invite-codes/:id/toggle; PATCH /admin/invite-codes/:id
//	GET  /admin/enrollments; POST /admin/enrollments/:id/{approve,revoke}
//	GET|POST /admin/poksi
//	GET  /admin/crl, /admin/crl.csv, /admin/crl/:id; PUT /admin/crl/:id/masukan
func handleAdmin(w http.ResponseWriter, r *http.Request) {
	m, p := r.Method, r.URL.Path
	admin := helper.RequireAdmin
	switch {
	case m == http.MethodGet && (p == "/admin" || p == "/admin/dashboard"):
		admin(controller.AdminDashboard)(w, r)

	case m == http.MethodGet && p == "/admin/users":
		admin(controller.AdminUsers)(w, r)
	case m == http.MethodPost && helper.URLParam(p, "/admin/users/:id/toggle-active"):
		admin(controller.AdminToggleActive)(w, r)
	case m == http.MethodPost && helper.URLParam(p, "/admin/users/:id/revoke-sessions"):
		admin(controller.AdminRevokeSessions)(w, r)
	case m == http.MethodPost && helper.URLParam(p, "/admin/users/:id/change-role"):
		admin(controller.AdminChangeRole)(w, r)
	case m == http.MethodGet && helper.URLParam(p, "/admin/users/:id"):
		admin(controller.AdminUserDetail)(w, r)

	case m == http.MethodGet && p == "/admin/invite-codes":
		admin(controller.AdminListInviteCodes)(w, r)
	case m == http.MethodPost && p == "/admin/invite-codes":
		admin(controller.AdminCreateInviteCode)(w, r)
	case m == http.MethodPost && helper.URLParam(p, "/admin/invite-codes/:id/toggle"):
		admin(controller.AdminToggleInviteCode)(w, r)
	case m == http.MethodPatch && helper.URLParam(p, "/admin/invite-codes/:id"):
		admin(controller.AdminUpdateInviteCode)(w, r)

	case m == http.MethodGet && p == "/admin/enrollments":
		admin(controller.AdminListEnrollments)(w, r)
	case m == http.MethodPost && helper.URLParam(p, "/admin/enrollments/:id/approve"):
		admin(controller.AdminApproveEnrollment)(w, r)
	case m == http.MethodPost && helper.URLParam(p, "/admin/enrollments/:id/revoke"):
		admin(controller.AdminRevokeEnrollment)(w, r)

	case m == http.MethodGet && p == "/admin/poksi":
		admin(controller.AdminListPoksi)(w, r)
	case m == http.MethodPost && p == "/admin/poksi":
		admin(controller.AdminCreatePoksi)(w, r)

	case m == http.MethodGet && p == "/admin/crl":
		admin(controller.AdminRekapCRL)(w, r)
	case m == http.MethodGet && p == "/admin/crl.csv":
		admin(controller.AdminRekapCSV)(w, r)
	case m == http.MethodPut && helper.URLParam(p, "/admin/crl/:id/masukan"):
		admin(controller.AdminMasukanCRL)(w, r)
	case m == http.MethodGet && helper.URLParam(p, "/admin/crl/:id"):
		admin(controller.AdminDetailCRL)(w, r)

	default:
		controller.NotFound(w, r)
	}
}
