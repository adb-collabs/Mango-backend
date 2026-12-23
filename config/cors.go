package config

import (
	"net/http"
	"strings"
)

// SetAccessControlHeaders memasang header CORS dan mengembalikan true bila
// permintaan adalah preflight (OPTIONS) yang sudah dijawab.
//
// Hanya header Authorization yang diizinkan untuk token; tidak ada cookie,
// jadi Access-Control-Allow-Credentials sengaja tidak dikirim.
func SetAccessControlHeaders(w http.ResponseWriter, r *http.Request) bool {
	h := w.Header()
	h.Add("Vary", "Origin")

	if origin := r.Header.Get("Origin"); origin != "" && IsAllowedOrigin(origin) {
		h.Set("Access-Control-Allow-Origin", origin)
	}
	h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	h.Set("Access-Control-Max-Age", "3600")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

// IsAllowedOrigin membandingkan origin (tanpa membedakan huruf besar-kecil)
// dengan daftar ALLOWED_ORIGINS.
func IsAllowedOrigin(origin string) bool {
	origin = strings.TrimRight(origin, "/")
	for _, o := range AllowedOrigins {
		if strings.EqualFold(o, origin) {
			return true
		}
	}
	return false
}
