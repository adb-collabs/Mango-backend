package route

import (
	"net/http"

	"crlpoksi.local/gocroot/controller"
	"crlpoksi.local/gocroot/helper"
)

// handleAuth:
//
//	Publik:   POST /register, /login, /auth/google, /auth/forgot-password, /auth/reset-password;
//	          GET|POST /logout
//	Terlindungi (Bearer): GET /me, POST /me/profile
func handleAuth(w http.ResponseWriter, r *http.Request) {
	m, p := r.Method, r.URL.Path
	switch {
	case m == http.MethodPost && p == "/register":
		controller.Register(w, r)
	case m == http.MethodPost && p == "/login":
		controller.Login(w, r)
	case m == http.MethodPost && p == "/auth/google":
		controller.GoogleSSO(w, r)
	case m == http.MethodPost && p == "/auth/forgot-password":
		controller.ForgotPassword(w, r)
	case m == http.MethodPost && p == "/auth/reset-password":
		controller.ResetPassword(w, r)
	case (m == http.MethodGet || m == http.MethodPost) && p == "/logout":
		controller.Logout(w, r)
	case m == http.MethodGet && p == "/me":
		helper.RequireAuth(controller.Me)(w, r)
	case m == http.MethodPost && p == "/me/profile":
		helper.RequireAuth(controller.UpdateProfile)(w, r)
	default:
		controller.NotFound(w, r)
	}
}
