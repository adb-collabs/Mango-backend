package controller

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"google.golang.org/api/idtoken"
)

// GoogleIdentity = klaim Google yang dipakai aplikasi.
type GoogleIdentity struct {
	Sub           string
	Email         string
	Name          string
	EmailVerified bool
}

// VerifyGoogle memverifikasi ID token Google; diganti di uji.
var VerifyGoogle = func(ctx context.Context, idToken, audience string) (GoogleIdentity, error) {
	p, err := idtoken.Validate(ctx, idToken, audience)
	if err != nil {
		return GoogleIdentity{}, err
	}
	id := GoogleIdentity{Sub: p.Subject}
	id.Email, _ = p.Claims["email"].(string)
	id.Name, _ = p.Claims["name"].(string)
	id.EmailVerified, _ = p.Claims["email_verified"].(bool)
	return id, nil
}

// GoogleSSO — POST /auth/google. Body: {id_token, skema?, invite_code?}
//
//   - akun yang sudah ada (google_sub atau email yang sama dan terverifikasi) login;
//     email yang sama ditautkan ke google_sub
//   - akun baru dibuat tanpa afiliasi; bila skema dikirim, enrollment dibuat
//     (langsung disetujui bila kode undangan sah, selain itu pending)
//
// 401 di sini berarti token Google ditolak, bukan sesi berakhir; frontend tidak
// boleh memperlakukannya sebagai logout.
func GoogleSSO(w http.ResponseWriter, r *http.Request) {
	if config.GoogleClientID == "" {
		authError(w, http.StatusServiceUnavailable, "login Google belum dikonfigurasi")
		return
	}
	var req struct {
		IDToken    string `json:"id_token"`
		InviteCode string `json:"invite_code"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil || req.IDToken == "" {
		authError(w, http.StatusBadRequest, "id_token wajib diisi")
		return
	}
	failRule := helper.ThrottleRule{Key: helper.ThrottleKey("google", "ip", helper.ClientIP(r)), Limit: googleFailLimit, Window: googleFailWindow}
	if blocked, err := helper.Throttled(failRule); err != nil {
		helper.WriteDBError(w, "Google.throttle", err)
		return
	} else if blocked {
		tooMany(w)
		return
	}
	id, err := VerifyGoogle(r.Context(), req.IDToken, config.GoogleClientID)
	if err != nil || id.Sub == "" || id.Email == "" {
		_ = helper.ThrottleHit(failRule)
		authError(w, http.StatusUnauthorized, "token Google tidak valid")
		return
	}
	if !id.EmailVerified {
		_ = helper.ThrottleHit(failRule)
		authError(w, http.StatusUnauthorized, "email Google belum terverifikasi")
		return
	}
	email := normalizeEmail(id.Email)

	user, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"google_sub": id.Sub})
	if errors.Is(err, helper.ErrNoDocument) {
		user, err = helper.GetOneDoc[model.User](model.CollUsers, bson.M{"email": email})
		if err == nil && user.GoogleSub == "" {
			if uerr := helper.UpdateOneDoc(model.CollUsers, bson.M{"_id": user.ID}, bson.M{"google_sub": id.Sub, "updated_at": now()}); uerr != nil {
				helper.WriteDBError(w, "Google.tautkan", uerr)
				return
			}
			user.GoogleSub = id.Sub
		}
	}
	if err != nil {
		if !errors.Is(err, helper.ErrNoDocument) {
			helper.WriteDBError(w, "Google.cariUser", err)
			return
		}
		googleRegister(w, r, strings.ToUpper(strings.TrimSpace(req.InviteCode)), id, email)
		return
	}
	if !user.IsActive {
		authError(w, http.StatusForbidden, "akun tidak aktif; hubungi admin")
		return
	}
	redirect, err := nextRedirect(&user)
	if err != nil {
		helper.WriteDBError(w, "Google.redirect", err)
		return
	}
	issueToken(w, r, http.StatusOK, &user, "login berhasil", redirect)
}

func googleRegister(w http.ResponseWriter, r *http.Request, inviteCode string, id GoogleIdentity, email string) {
	var code *model.InviteCode
	if inviteCode != "" {
		ic, err := helper.RedeemInviteCode(inviteCode)
		if err != nil {
			if st, msg := inviteErrorMessage(err); st != 0 {
				authError(w, st, msg)
				return
			}
			helper.WriteDBError(w, "Google.kode", err)
			return
		}
		code = &ic
	}
	release := func() {
		if code != nil {
			helper.ReleaseInviteCode(code.ID)
		}
	}
	name := strings.TrimSpace(id.Name)
	if len([]rune(name)) < 2 {
		name = strings.SplitN(email, "@", 2)[0]
	}
	t := now()
	user := model.User{
		ID: uuid.NewString(), Name: name, Email: email, GoogleSub: id.Sub,
		Role: model.RoleUser, IsActive: true, CreatedAt: t, UpdatedAt: t,
	}
	if err := helper.InsertOneDoc(model.CollUsers, user); err != nil {
		release()
		if helper.IsDuplicateKey(err) {
			authError(w, http.StatusConflict, "akun sudah ada; coba login ulang")
			return
		}
		helper.WriteDBError(w, "Google.sisipUser", err)
		return
	}
	if _, err := helper.CreateEnrollment(helper.EnrollmentInput{UserID: user.ID, Code: code}); err != nil {
		_, _ = helper.DeleteOneDoc(model.CollUsers, bson.M{"_id": user.ID})
		release()
		helper.WriteDBError(w, "Google.enrollment", err)
		return
	}
	redirect, err := nextRedirect(&user)
	if err != nil {
		log.Printf("[google] redirect: %v", err)
		redirect = helper.RedirectProfile
	}
	issueToken(w, r, http.StatusCreated, &user, "pendaftaran dengan Google berhasil", redirect)
}
