package helper

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"crlpoksi.local/gocroot/model"
	"go.mongodb.org/mongo-driver/bson"
)

// Rantai middleware (urutan dari luar ke dalam):
//
//	RequireAuth → RequireProfile → RequireEnrollment
//	RequireAuth → RequireAdmin
//
// Berbeda dari SLR: user dimuat satu kali di RequireAuth dan dipakai ulang;
// user tak ada menjadi 401 dan galat DB menjadi 503 (bukan lolos diam-diam);
// akun nonaktif, token yang terbit sebelum tokens_valid_after, dan token yang
// sesinya sudah diakhiri (logout, tergeser login di perangkat lain, atau
// dikeluarkan admin) ditolak.

type ctxKey string

const (
	ctxUser       ctxKey = "user"
	ctxSession    ctxKey = "session"
	ctxEnrollment ctxKey = "enrollment"
)

// Tujuan redirect yang dikirim ke frontend pada respons 403/409.
const (
	RedirectProfile = "/profile-complete/"
	RedirectPending = "/pending-approval/"
	RedirectEnroll  = "/enroll/"
)

// CurrentUser = user yang sudah terautentikasi (nil bila middleware tak terpasang).
func CurrentUser(r *http.Request) *model.User {
	u, _ := r.Context().Value(ctxUser).(*model.User)
	return u
}

func GetUserID(r *http.Request) string {
	if u := CurrentUser(r); u != nil {
		return u.ID
	}
	return ""
}

// CurrentEnrollment = pendaftaran akun ke poksi (diisi RequireEnrollment).
func CurrentEnrollment(r *http.Request) *model.Enrollment {
	e, _ := r.Context().Value(ctxEnrollment).(*model.Enrollment)
	return e
}

// WriteDBError memetakan galat penyimpanan: DB tak terjangkau menjadi 503,
// lainnya 500. Detail galat hanya masuk log, tidak ke klien.
func WriteDBError(w http.ResponseWriter, op string, err error) {
	log.Printf("[db] %s: %v", op, err)
	if errors.Is(err, ErrDBUnavailable) {
		WriteError(w, http.StatusServiceUnavailable, "layanan sedang tidak tersedia, coba lagi sebentar")
		return
	}
	WriteError(w, http.StatusInternalServerError, "terjadi kesalahan pada server")
}

func RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, err := DecodeToken(BearerToken(r))
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "sesi tidak valid atau sudah berakhir")
			return
		}
		user, err := GetOneDoc[model.User](model.CollUsers, bson.M{"_id": claims.UserID})
		if err != nil {
			if errors.Is(err, ErrNoDocument) {
				WriteError(w, http.StatusUnauthorized, "sesi tidak valid atau sudah berakhir")
				return
			}
			WriteDBError(w, "RequireAuth", err)
			return
		}
		if !user.IsActive {
			WriteError(w, http.StatusUnauthorized, "akun tidak aktif")
			return
		}
		// Presisi detik: token yang terbit pada detik yang sama setelah reset tetap sah.
		if claims.IssuedAt.Truncate(time.Second).Before(user.TokensValidAfter.Truncate(time.Second)) {
			WriteError(w, http.StatusUnauthorized, "sesi tidak valid atau sudah berakhir")
			return
		}
		sess, err := GetSession(claims.SessionID, user.ID)
		if err != nil {
			if errors.Is(err, ErrNoDocument) {
				WriteError(w, http.StatusUnauthorized, "sesi ini sudah diakhiri; silakan masuk lagi")
				return
			}
			WriteDBError(w, "RequireAuth.sesi", err)
			return
		}
		TouchSession(&sess)
		ctx := context.WithValue(r.Context(), ctxUser, &user)
		next(w, r.WithContext(context.WithValue(ctx, ctxSession, &sess)))
	}
}

// CurrentSession = sesi permintaan ini (nil bila middleware tak terpasang).
func CurrentSession(r *http.Request) *model.Session {
	s, _ := r.Context().Value(ctxSession).(*model.Session)
	return s
}

// RequireProfile: afiliasi wajib terisi sebelum mendaftar ke poksi.
func RequireProfile(next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		if len(strings.TrimSpace(CurrentUser(r).Affiliation)) < 2 {
			WriteRedirectError(w, http.StatusConflict, "afiliasi belum diisi", RedirectProfile)
			return
		}
		next(w, r)
	})
}

// RequireEnrollment: akun sudah mendaftar, disetujui, dan tertaut ke poksi.
func RequireEnrollment(next http.HandlerFunc) http.HandlerFunc {
	return RequireProfile(func(w http.ResponseWriter, r *http.Request) {
		u := CurrentUser(r)
		e, err := GetUserEnrollment(u.ID)
		if err != nil {
			if errors.Is(err, ErrNoDocument) {
				WriteRedirectError(w, http.StatusForbidden, "akun belum terdaftar ke Pusat Riset", RedirectEnroll)
				return
			}
			WriteDBError(w, "RequireEnrollment", err)
			return
		}
		if !e.HasAccess() {
			WriteRedirectError(w, http.StatusForbidden, "akun belum ditautkan ke Pusat Riset oleh ACC", RedirectPending)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxEnrollment, &e)))
	})
}

// RequireStaf: Dir ACC atau Superadmin (panel CRL, dasbor, masukan).
func RequireStaf(next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		if !model.RoleStaf(CurrentUser(r).Role) {
			WriteError(w, http.StatusForbidden, "akses staf ACC diperlukan")
			return
		}
		next(w, r)
	})
}

// RequireSuperadmin: akun, peran, kode undangan, penautan akun, dan daftar Pusat Riset.
func RequireSuperadmin(next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		if CurrentUser(r).Role != model.RoleSuperadmin {
			WriteError(w, http.StatusForbidden, "akses superadmin diperlukan")
			return
		}
		next(w, r)
	})
}
