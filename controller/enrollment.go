package controller

import (
	"errors"
	"net/http"
	"strings"

	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
)

type enrollmentView struct {
	model.Enrollment
	Akses     string `json:"akses"` // penuh | menunggu
	PoksiNama string `json:"poksi_nama,omitempty"`
}

func enrollmentViews(list []model.Enrollment) []enrollmentView {
	nama := poksiNames()
	out := make([]enrollmentView, 0, len(list))
	for _, e := range list {
		v := enrollmentView{Enrollment: e, Akses: "menunggu", PoksiNama: nama[e.PoksiID]}
		if e.HasAccess() {
			v.Akses = "penuh"
		}
		out = append(out, v)
	}
	return out
}

// Enroll — POST /api/enroll. Body: {invite_code?}. Mendaftarkan akun yang sudah ada tetapi belum
// terdaftar ke poksi, mis. akun yang dibuat lewat tools/seed-admin.
func Enroll(w http.ResponseWriter, r *http.Request) {
	var req model.EnrollRequest
	if err := helper.ReadJSON(w, r, &req); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	req.InviteCode = strings.ToUpper(strings.TrimSpace(req.InviteCode))
	u := helper.CurrentUser(r)
	if _, err := helper.GetUserEnrollment(u.ID); err == nil {
		helper.WriteError(w, http.StatusConflict, "sudah terdaftar")
		return
	} else if !errors.Is(err, helper.ErrNoDocument) {
		helper.WriteDBError(w, "Enroll.cek", err)
		return
	}

	var code *model.InviteCode
	if req.InviteCode != "" {
		ic, err := helper.RedeemInviteCode(req.InviteCode)
		if err != nil {
			if st, msg := inviteErrorMessage(err); st != 0 {
				helper.WriteError(w, st, msg)
				return
			}
			helper.WriteDBError(w, "Enroll.kode", err)
			return
		}
		code = &ic
	}
	e, err := helper.CreateEnrollment(helper.EnrollmentInput{UserID: u.ID, Code: code})
	if err != nil {
		if code != nil {
			helper.ReleaseInviteCode(code.ID)
		}
		if errors.Is(err, helper.ErrAlreadyEnrolled) {
			helper.WriteError(w, http.StatusConflict, "sudah terdaftar")
			return
		}
		helper.WriteDBError(w, "Enroll.buat", err)
		return
	}
	helper.WriteJSON(w, http.StatusCreated, map[string]any{
		"status": "success", "message": registerMessage(e.Status), "redirect": registerRedirect(e.Status),
		"enrollment": enrollmentViews([]model.Enrollment{e})[0],
	})
}

// ListMyEnrollments — GET /api/enrollments. Daftar berisi nol atau satu pendaftaran.
func ListMyEnrollments(w http.ResponseWriter, r *http.Request) {
	list, err := helper.ListUserEnrollments(helper.GetUserID(r))
	if err != nil {
		helper.WriteDBError(w, "ListMyEnrollments", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "enrollments": enrollmentViews(list)})
}
