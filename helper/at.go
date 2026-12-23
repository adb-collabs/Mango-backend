// Package helper berisi utilitas lintas paket: pencocok URL, I/O JSON,
// akses MongoDB, PASETO, middleware, throttle, dan email.
package helper

import (
	"encoding/json"
	"net/http"
	"strings"
)

// maxBodyBytes membatasi ukuran badan permintaan JSON.
const maxBodyBytes = 1 << 20

// URLParam menjawab apakah path cocok dengan pola berisi ":nama".
func URLParam(path, pattern string) bool {
	pathParts := strings.Split(strings.Trim(path, "/"), "/")
	patternParts := strings.Split(strings.Trim(pattern, "/"), "/")
	if len(pathParts) != len(patternParts) {
		return false
	}
	for i, p := range patternParts {
		if strings.HasPrefix(p, ":") {
			if pathParts[i] == "" {
				return false
			}
			continue
		}
		if p != pathParts[i] {
			return false
		}
	}
	return true
}

// URLParamValue mengambil nilai ":name" dari path menurut pola; "" bila tidak cocok.
func URLParamValue(path, pattern, name string) string {
	pathParts := strings.Split(strings.Trim(path, "/"), "/")
	patternParts := strings.Split(strings.Trim(pattern, "/"), "/")
	if len(pathParts) != len(patternParts) {
		return ""
	}
	for i, p := range patternParts {
		if p == ":"+name {
			return pathParts[i]
		}
	}
	return ""
}

// WriteJSON menulis respons JSON. Respons API tidak boleh di-cache.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		_, _ = w.Write([]byte(`{"status":"error","message":"gagal menyusun respons"}`))
	}
}

// WriteError menulis galat standar {status:"error", message}.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"status": "error", "message": message})
}

// WriteRedirectError menulis galat dengan petunjuk navigasi untuk frontend.
func WriteRedirectError(w http.ResponseWriter, status int, message, redirect string) {
	WriteJSON(w, status, map[string]string{"status": "error", "message": message, "redirect": redirect})
}

// ReadJSON mendekode badan permintaan (maks. 1 MiB) ke v.
func ReadJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// BearerToken mengambil token dari header "Authorization: Bearer <token>".
// Hanya jalur ini yang dipakai (header Token/Login dan cookie milik SLR dibuang).
func BearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if len(h) > len(prefix) && strings.EqualFold(h[:len(prefix)], prefix) {
		return strings.TrimSpace(h[len(prefix):])
	}
	return ""
}

// ClientIP mengambil alamat klien untuk throttle. Memakai entri paling kanan
// X-Forwarded-For (yang ditambahkan proxy tepercaya), lalu RemoteAddr.
// Ketepatannya di balik Cloud Run dibuktikan saat deploy staging; throttle
// per-email tetap membatasi kerusakan bila IP dipalsukan.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			if ip := strings.TrimSpace(parts[i]); ip != "" {
				return ip
			}
		}
	}
	addr := r.RemoteAddr
	if i := strings.LastIndex(addr, ":"); i > 0 {
		return strings.Trim(addr[:i], "[]")
	}
	return addr
}
