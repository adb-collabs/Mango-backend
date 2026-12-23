package controller

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"golang.org/x/crypto/bcrypt"
)

// Batas laju (nilai awal; lihat rancangan bagian 5, butir 8).
const (
	loginIPLimit      = 5  // gagal per email+IP
	loginEmailLimit   = 20 // gagal per email (menahan IP yang dipalsukan)
	loginWindow       = 15 * time.Minute
	registerIPLimit   = 100 // percobaan per IP
	registerWindow    = time.Hour
	resetFailLimit    = 10 // reset gagal per IP
	resetFailWindow   = 15 * time.Minute
	forgotIPLimit     = 10
	forgotIPWindow    = time.Hour
	googleFailLimit   = 10
	googleFailWindow  = 15 * time.Minute
	msgLoginGagal     = "email atau kata sandi salah"
	msgTerlaluBanyak  = "terlalu banyak percobaan, coba lagi beberapa menit lagi"
	retryAfterSeconds = "900"
)

func loginRules(email, ip string) []helper.ThrottleRule {
	return []helper.ThrottleRule{
		{Key: helper.ThrottleKey("login", "email-ip", email+"|"+ip), Limit: loginIPLimit, Window: loginWindow},
		{Key: helper.ThrottleKey("login", "email", email), Limit: loginEmailLimit, Window: loginWindow},
	}
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", retryAfterSeconds)
	helper.WriteError(w, http.StatusTooManyRequests, msgTerlaluBanyak)
}

func authError(w http.ResponseWriter, status int, msg string) {
	helper.WriteJSON(w, status, model.AuthResponse{Status: "error", Message: msg})
}

// Register — POST /register
// Body: {name, email, password, affiliation, invite_code?}
//
// Urutan dipilih agar tidak ada balapan: validasi → cek email → tebus kode
// (atomik) → sisip user (indeks unik email) → buat enrollment. Bila langkah
// sesudah penebusan gagal, kode dikembalikan dan user setengah jadi dihapus.
func Register(w http.ResponseWriter, r *http.Request) {
	ipRule := helper.ThrottleRule{Key: helper.ThrottleKey("register", "ip", helper.ClientIP(r)), Limit: registerIPLimit, Window: registerWindow}
	if blocked, err := helper.Throttled(ipRule); err != nil {
		helper.WriteDBError(w, "Register.throttle", err)
		return
	} else if blocked {
		tooMany(w)
		return
	}
	_ = helper.ThrottleHit(ipRule)

	var req model.RegisterRequest
	if err := helper.ReadJSON(w, r, &req); err != nil {
		authError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Email = normalizeEmail(req.Email)
	req.Affiliation = strings.TrimSpace(req.Affiliation)
	req.InviteCode = strings.ToUpper(strings.TrimSpace(req.InviteCode))

	switch {
	case len([]rune(req.Name)) < 2 || len([]rune(req.Name)) > 255:
		authError(w, http.StatusBadRequest, "nama harus 2-255 karakter")
		return
	case !validEmail(req.Email):
		authError(w, http.StatusBadRequest, "format email tidak valid")
		return
	case validPassword(req.Password) != "":
		authError(w, http.StatusBadRequest, validPassword(req.Password))
		return
	case len([]rune(req.Affiliation)) < 2 || len([]rune(req.Affiliation)) > 255:
		authError(w, http.StatusBadRequest, "afiliasi atau institusi wajib diisi (2-255 karakter)")
		return
	}

	if _, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"email": req.Email}); err == nil {
		authError(w, http.StatusConflict, "email sudah terdaftar")
		return
	} else if !errors.Is(err, helper.ErrNoDocument) {
		helper.WriteDBError(w, "Register.cekEmail", err)
		return
	}

	var code *model.InviteCode
	if req.InviteCode != "" {
		ic, err := helper.RedeemInviteCode(req.InviteCode)
		if err != nil {
			if st, msg := inviteErrorMessage(err); st != 0 {
				authError(w, st, msg)
				return
			}
			helper.WriteDBError(w, "Register.kode", err)
			return
		}
		code = &ic
	}
	release := func() {
		if code != nil {
			helper.ReleaseInviteCode(code.ID)
		}
	}

	hash, err := hashPassword(req.Password)
	if err != nil {
		release()
		log.Printf("[register] hash: %v", err)
		authError(w, http.StatusInternalServerError, "gagal memproses pendaftaran")
		return
	}
	t := now()
	user := model.User{
		ID: uuid.NewString(), Name: req.Name, Email: req.Email, PasswordHash: hash,
		Affiliation: req.Affiliation, Role: model.RoleUser, IsActive: true,
		CreatedAt: t, UpdatedAt: t,
	}
	if err := helper.InsertOneDoc(model.CollUsers, user); err != nil {
		release()
		if helper.IsDuplicateKey(err) {
			authError(w, http.StatusConflict, "email sudah terdaftar")
			return
		}
		helper.WriteDBError(w, "Register.sisipUser", err)
		return
	}
	enroll, err := helper.CreateEnrollment(helper.EnrollmentInput{UserID: user.ID, Code: code})
	if err != nil {
		_, _ = helper.DeleteOneDoc(model.CollUsers, bson.M{"_id": user.ID})
		release()
		helper.WriteDBError(w, "Register.enrollment", err)
		return
	}
	issueToken(w, r, http.StatusCreated, &user, registerMessage(enroll.Status), registerRedirect(enroll.Status))
}

func registerMessage(s model.EnrollmentStatus) string {
	if s == model.EnrollmentPending {
		return "pendaftaran berhasil; menunggu ACC menautkan akun Anda ke Pusat Riset"
	}
	return "pendaftaran berhasil; akun Anda langsung tertaut ke Pusat Riset pemilik kode undangan"
}

func registerRedirect(s model.EnrollmentStatus) string {
	if s == model.EnrollmentPending {
		return helper.RedirectPending
	}
	return pathBeranda
}

// issueToken membuka sesi baru (sesi terlama tergeser bila melebihi
// helper.MaxSessions) lalu menerbitkan token yang terikat pada sesi itu.
func issueToken(w http.ResponseWriter, r *http.Request, status int, u *model.User, msg, redirect string) {
	sess, err := helper.CreateSession(u.ID, r)
	if err != nil {
		log.Printf("[auth] CreateSession: %v", err)
		authError(w, http.StatusInternalServerError, "akun siap tetapi gagal membuat sesi; silakan login")
		return
	}
	token, err := helper.EncodeToken(u.ID, sess.ID)
	if err != nil {
		_ = helper.DeleteSession(sess.ID, u.ID)
		log.Printf("[auth] EncodeToken: %v", err)
		authError(w, http.StatusInternalServerError, "akun siap tetapi gagal membuat sesi; silakan login")
		return
	}
	out := *u
	out.PasswordHash = ""
	helper.WriteJSON(w, status, model.AuthResponse{Status: "success", Message: msg, Token: token, Redirect: redirect, User: &out})
}

// Login — POST /login
//
// Pesan gagal sama untuk email tak dikenal dan kata sandi salah, dan bcrypt
// tetap dijalankan untuk email tak dikenal. Status nonaktif baru dilaporkan
// setelah kata sandi benar.
func Login(w http.ResponseWriter, r *http.Request) {
	var req model.LoginRequest
	if err := helper.ReadJSON(w, r, &req); err != nil {
		authError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	email := normalizeEmail(req.Email)
	if email == "" || req.Password == "" || len(req.Password) > 1024 {
		authError(w, http.StatusBadRequest, "email dan kata sandi wajib diisi")
		return
	}
	rules := loginRules(email, helper.ClientIP(r))
	if blocked, err := helper.Throttled(rules...); err != nil {
		helper.WriteDBError(w, "Login.throttle", err)
		return
	} else if blocked {
		tooMany(w)
		return
	}

	fail := func() {
		_ = helper.ThrottleHit(rules...)
		authError(w, http.StatusUnauthorized, msgLoginGagal)
	}
	user, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"email": email})
	if err != nil {
		if errors.Is(err, helper.ErrNoDocument) {
			burnPasswordCheck(req.Password)
			fail()
			return
		}
		helper.WriteDBError(w, "Login.cariUser", err)
		return
	}
	if user.PasswordHash == "" { // akun hanya-Google
		burnPasswordCheck(req.Password)
		fail()
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		fail()
		return
	}
	if !user.IsActive {
		authError(w, http.StatusForbidden, "akun tidak aktif; hubungi admin")
		return
	}
	helper.ThrottleClear(rules[0].Key)

	redirect, err := nextRedirect(&user)
	if err != nil {
		helper.WriteDBError(w, "Login.redirect", err)
		return
	}
	issueToken(w, r, http.StatusOK, &user, "login berhasil", redirect)
}

// Logout — GET|POST /logout. Mengakhiri sesi milik token yang dikirim, sehingga
// token itu tidak dapat dipakai lagi. Tanpa token yang sah tetap dijawab ok.
func Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := helper.DecodeToken(helper.BearerToken(r)); err == nil {
		if err := helper.DeleteSession(c.SessionID, c.UserID); err != nil {
			log.Printf("[logout] hapus sesi: %v", err)
		}
	}
	helper.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "message": "logout berhasil"})
}

// Me — GET /me
func Me(w http.ResponseWriter, r *http.Request) {
	u := helper.CurrentUser(r)
	redirect, err := nextRedirect(u)
	if err != nil {
		helper.WriteDBError(w, "Me.redirect", err)
		return
	}
	enrollments, err := helper.ListUserEnrollments(u.ID)
	if err != nil {
		helper.WriteDBError(w, "Me.enrollments", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "user": u, "redirect": redirect,
		"enrollments": enrollmentViews(enrollments),
	})
}

// UpdateProfile — POST /me/profile. Body: {name?, affiliation?}
func UpdateProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        *string `json:"name"`
		Affiliation *string `json:"affiliation"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	u := helper.CurrentUser(r)
	set := bson.M{"updated_at": now()}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if l := len([]rune(n)); l < 2 || l > 255 {
			helper.WriteError(w, http.StatusBadRequest, "nama harus 2-255 karakter")
			return
		}
		set["name"], u.Name = n, n
	}
	if req.Affiliation != nil {
		a := strings.TrimSpace(*req.Affiliation)
		if l := len([]rune(a)); l < 2 || l > 255 {
			helper.WriteError(w, http.StatusBadRequest, "afiliasi atau institusi wajib diisi (2-255 karakter)")
			return
		}
		set["affiliation"], u.Affiliation = a, a
	}
	if err := helper.UpdateOneDoc(model.CollUsers, bson.M{"_id": u.ID}, set); err != nil {
		helper.WriteDBError(w, "UpdateProfile", err)
		return
	}
	redirect, err := nextRedirect(u)
	if err != nil {
		helper.WriteDBError(w, "UpdateProfile.redirect", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "message": "profil diperbarui", "user": u, "redirect": redirect})
}
