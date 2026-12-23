package controller

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"time"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
)

const (
	resetTokenTTL = time.Hour
	resetCooldown = 2 * time.Minute // jeda minimal antarpermintaan per user (seperti SLR)

	resetSuccessMsg = "Jika email terdaftar, tautan reset kata sandi sudah dikirim. Periksa kotak masuk dan folder spam."
	resetInvalidMsg = "tautan reset tidak valid atau sudah kedaluwarsa; minta tautan baru"
)

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ForgotPassword — POST /auth/forgot-password. Body: {email}
//
// Respons selalu generik (tidak membocorkan apakah email terdaftar), dan
// kegagalan konfigurasi atau pengiriman email hanya masuk log, tidak ke klien.
func ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	email := normalizeEmail(req.Email)
	if !validEmail(email) {
		helper.WriteError(w, http.StatusBadRequest, "format email tidak valid")
		return
	}
	ipRule := helper.ThrottleRule{Key: helper.ThrottleKey("forgot", "ip", helper.ClientIP(r)), Limit: forgotIPLimit, Window: forgotIPWindow}
	if blocked, err := helper.Throttled(ipRule); err != nil {
		helper.WriteDBError(w, "Forgot.throttle", err)
		return
	} else if blocked {
		tooMany(w)
		return
	}
	_ = helper.ThrottleHit(ipRule)

	generic := func() {
		helper.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "message": resetSuccessMsg})
	}
	user, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"email": email})
	if err != nil {
		if errors.Is(err, helper.ErrNoDocument) {
			generic()
			return
		}
		helper.WriteDBError(w, "Forgot.cariUser", err)
		return
	}
	if !user.IsActive {
		generic()
		return
	}
	t := now()
	if recent, err := helper.GetOneDoc[model.PasswordResetToken](model.CollResetTokens, bson.M{"user_id": user.ID}); err == nil && t.Sub(recent.CreatedAt) < resetCooldown {
		generic()
		return
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		log.Printf("[reset] rand: %v", err)
		helper.WriteError(w, http.StatusInternalServerError, "terjadi kesalahan pada server")
		return
	}
	token := hex.EncodeToString(buf)
	// Satu token aktif per user (indeks unik user_id): upsert menimpa yang lama.
	err = helper.UpsertOneDoc(model.CollResetTokens, bson.M{"user_id": user.ID}, bson.M{
		"_id": uuid.NewString(), "user_id": user.ID, "token_hash": hashResetToken(token),
		"created_at": t, "expires_at": t.Add(resetTokenTTL),
	})
	if err != nil {
		helper.WriteDBError(w, "Forgot.simpanToken", err)
		return
	}

	link := config.FrontendBaseURL + "/reset-password/?token=" + url.QueryEscape(token)
	body := fmt.Sprintf(
		`<p>Halo %s,</p><p>Kami menerima permintaan reset kata sandi untuk akun Anda. Klik tautan berikut (berlaku 1 jam):</p><p><a href="%s">%s</a></p><p>Jika Anda tidak memintanya, abaikan email ini.</p>`,
		html.EscapeString(user.Name), html.EscapeString(link), html.EscapeString(link))
	if err := helper.DefaultMailer.Send(user.Email, user.Name, "Reset kata sandi", body); err != nil {
		log.Printf("[reset] kirim email gagal (user=%s): %v", user.ID, err)
	}
	generic()
}

// ResetPassword — POST /auth/reset-password. Body: {token, password}
//
// Menaikkan tokens_valid_after dan menghapus semua sesi, sehingga akun keluar
// dari semua perangkat.
func ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	failRule := helper.ThrottleRule{Key: helper.ThrottleKey("reset", "ip", helper.ClientIP(r)), Limit: resetFailLimit, Window: resetFailWindow}
	if blocked, err := helper.Throttled(failRule); err != nil {
		helper.WriteDBError(w, "Reset.throttle", err)
		return
	} else if blocked {
		tooMany(w)
		return
	}
	if msg := validPassword(req.Password); msg != "" {
		helper.WriteError(w, http.StatusBadRequest, msg)
		return
	}
	invalid := func() {
		_ = helper.ThrottleHit(failRule)
		helper.WriteError(w, http.StatusBadRequest, resetInvalidMsg)
	}
	if req.Token == "" || len(req.Token) > 256 {
		invalid()
		return
	}
	rt, err := helper.GetOneDoc[model.PasswordResetToken](model.CollResetTokens, bson.M{"token_hash": hashResetToken(req.Token)})
	if err != nil {
		if errors.Is(err, helper.ErrNoDocument) {
			invalid()
			return
		}
		helper.WriteDBError(w, "Reset.cariToken", err)
		return
	}
	t := now()
	if !t.Before(rt.ExpiresAt) {
		_, _ = helper.DeleteOneDoc(model.CollResetTokens, bson.M{"_id": rt.ID})
		invalid()
		return
	}
	user, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"_id": rt.UserID})
	if err != nil {
		if errors.Is(err, helper.ErrNoDocument) {
			invalid()
			return
		}
		helper.WriteDBError(w, "Reset.cariUser", err)
		return
	}
	if !user.IsActive {
		invalid()
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		log.Printf("[reset] hash: %v", err)
		helper.WriteError(w, http.StatusInternalServerError, "terjadi kesalahan pada server")
		return
	}
	if err := helper.UpdateOneDoc(model.CollUsers, bson.M{"_id": user.ID}, bson.M{
		"password_hash": hash, "tokens_valid_after": t, "updated_at": t,
	}); err != nil {
		helper.WriteDBError(w, "Reset.simpan", err)
		return
	}
	_, _ = helper.DeleteManyDocs(model.CollResetTokens, bson.M{"user_id": user.ID})
	if _, err := helper.DeleteUserSessions(user.ID); err != nil {
		log.Printf("[reset] hapus sesi (user=%s): %v", user.ID, err) // tokens_valid_after tetap menolak token lama
	}
	helper.ThrottleClear(failRule.Key)
	helper.WriteJSON(w, http.StatusOK, map[string]string{"status": "success", "message": "kata sandi diubah; silakan login"})
}
