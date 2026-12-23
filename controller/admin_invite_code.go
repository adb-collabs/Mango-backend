package controller

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var customCodeRe = regexp.MustCompile(`^[A-Z0-9]{4,32}$`)

type inviteView struct {
	model.InviteCode
	State string `json:"state"`
}

// AdminListInviteCodes — GET /admin/invite-codes?state=&page=&limit=
// Jumlah kode kecil, jadi penyaringan state dilakukan di memori sebelum paginasi.
func AdminListInviteCodes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := bson.M{}
	codes, err := helper.GetAllDocs[model.InviteCode](model.CollInviteCodes, filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: 1}}))
	if err != nil {
		helper.WriteDBError(w, "InviteList", err)
		return
	}
	t, want := now(), q.Get("state")
	views := []inviteView{}
	for _, c := range codes {
		st := c.State(t)
		if want == "" || want == st {
			views = append(views, inviteView{InviteCode: c, State: st})
		}
	}
	pg := helper.ReadPageParams(q)
	total := int64(len(views))
	from, to := int(pg.Skip()), int(pg.Skip())+pg.Limit
	if from > len(views) {
		from = len(views)
	}
	if to > len(views) {
		to = len(views)
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "kode": views[from:to], "meta": pg.Meta(total)})
}

// AdminCreateInviteCode — POST /admin/invite-codes
// Body: {poksi_id, max_uses?, expires_at?, notes?, code?}. Pendaftar yang memakai kode langsung tertaut ke poksi
// pemilik kode, jadi kuota (max_uses; 0 = tak terbatas) dan kedaluwarsa adalah pembatasnya selain menonaktifkan kode.
func AdminCreateInviteCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PoksiID   string     `json:"poksi_id"`
		MaxUses   int        `json:"max_uses"`
		ExpiresAt *time.Time `json:"expires_at"`
		Notes     string     `json:"notes"`
		Code      string     `json:"code"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	t := now()
	switch {
	case req.PoksiID == "":
		helper.WriteError(w, http.StatusBadRequest, "poksi_id wajib diisi")
		return
	case req.MaxUses < 0 || req.MaxUses > 100000:
		helper.WriteError(w, http.StatusBadRequest, "max_uses harus 0-100000 (0 = tak terbatas)")
		return
	case req.ExpiresAt != nil && !req.ExpiresAt.After(t):
		helper.WriteError(w, http.StatusBadRequest, "expires_at harus di masa depan")
		return
	case len([]rune(req.Notes)) > 255:
		helper.WriteError(w, http.StatusBadRequest, "catatan maksimal 255 karakter")
		return
	}
	if _, err := helper.GetOneDoc[model.Poksi](model.CollPoksi, bson.M{"_id": req.PoksiID}); err != nil {
		if err == helper.ErrNoDocument {
			helper.WriteError(w, http.StatusBadRequest, "Pusat Riset tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "InviteCreate.poksi", err)
		return
	}
	custom := strings.ToUpper(strings.TrimSpace(req.Code))
	if custom != "" && !customCodeRe.MatchString(custom) {
		helper.WriteError(w, http.StatusBadRequest, "kode kustom harus 4-32 huruf besar atau angka")
		return
	}
	adminID := helper.GetUserID(r)
	for attempt := 0; attempt < 5; attempt++ {
		code := custom
		if code == "" {
			var err error
			if code, err = helper.GenerateInviteCodeString(); err != nil {
				helper.WriteError(w, http.StatusInternalServerError, "gagal membuat kode")
				return
			}
		}
		ic := model.InviteCode{
			ID: uuid.NewString(), Code: code, PoksiID: req.PoksiID, Notes: strings.TrimSpace(req.Notes), CreatedBy: adminID,
			CreatedAt: t, ExpiresAt: req.ExpiresAt, IsActive: true, MaxUses: req.MaxUses,
		}
		err := helper.InsertOneDoc(model.CollInviteCodes, ic)
		if err == nil {
			helper.WriteJSON(w, http.StatusCreated, map[string]any{"status": "success", "kode": inviteView{InviteCode: ic, State: ic.State(t)}})
			return
		}
		if helper.IsDuplicateKey(err) {
			if custom != "" {
				helper.WriteError(w, http.StatusConflict, "kode sudah ada")
				return
			}
			continue // tabrakan acak: coba kode lain
		}
		helper.WriteDBError(w, "InviteCreate", err)
		return
	}
	helper.WriteError(w, http.StatusInternalServerError, "gagal membuat kode unik")
}

// AdminToggleInviteCode — POST /admin/invite-codes/:id/toggle. Menonaktifkan, bukan menghapus (riwayat tetap ada).
func AdminToggleInviteCode(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/invite-codes/:id/toggle", "id")
	c, err := helper.GetOneDoc[model.InviteCode](model.CollInviteCodes, bson.M{"_id": id})
	if err != nil {
		if err == helper.ErrNoDocument {
			helper.WriteError(w, http.StatusNotFound, "kode tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "InviteToggle.cari", err)
		return
	}
	t := now()
	if err := helper.UpdateOneDoc(model.CollInviteCodes, bson.M{"_id": id}, bson.M{"is_active": !c.IsActive, "updated_at": t, "updated_by": helper.GetUserID(r)}); err != nil {
		helper.WriteDBError(w, "InviteToggle.simpan", err)
		return
	}
	c.IsActive = !c.IsActive
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": id, "is_active": c.IsActive, "state": c.State(t)})
}

// AdminUpdateInviteCode — PATCH /admin/invite-codes/:id
// Hanya notes, max_uses, expires_at (null menghapus batas). is_active lewat /toggle.
func AdminUpdateInviteCode(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/invite-codes/:id", "id")
	var raw map[string]json.RawMessage
	if err := helper.ReadJSON(w, r, &raw); err != nil || len(raw) == 0 {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	t := now()
	set := bson.M{}
	unset := bson.M{}
	bad := func(msg string) { helper.WriteError(w, http.StatusBadRequest, msg) }
	for k, v := range raw {
		switch k {
		case "notes":
			var s string
			if json.Unmarshal(v, &s) != nil || len([]rune(s)) > 255 {
				bad("notes harus teks maksimal 255 karakter")
				return
			}
			set["notes"] = strings.TrimSpace(s)
		case "max_uses":
			var n int
			if json.Unmarshal(v, &n) != nil || n < 0 || n > 100000 {
				bad("max_uses harus 0-100000")
				return
			}
			set["max_uses"] = n
		case "expires_at":
			if string(v) == "null" {
				unset["expires_at"] = ""
				break
			}
			var e time.Time
			if json.Unmarshal(v, &e) != nil || !e.After(t) {
				bad("expires_at harus waktu RFC3339 di masa depan, atau null")
				return
			}
			set["expires_at"] = e.UTC()
		default:
			bad("bidang tidak dapat diubah: " + k)
			return
		}
	}
	set["updated_at"], set["updated_by"] = t, helper.GetUserID(r)
	update := bson.M{"$set": set}
	if len(unset) > 0 {
		update["$unset"] = unset
	}
	matched, err := helper.UpdateOneRaw(model.CollInviteCodes, bson.M{"_id": id}, update)
	if err != nil {
		helper.WriteDBError(w, "InvitePatch", err)
		return
	}
	if matched == 0 {
		helper.WriteError(w, http.StatusNotFound, "kode tidak ditemukan")
		return
	}
	c, err := helper.GetOneDoc[model.InviteCode](model.CollInviteCodes, bson.M{"_id": id})
	if err != nil {
		helper.WriteDBError(w, "InvitePatch.baca", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "kode": inviteView{InviteCode: c, State: c.State(t)}})
}
