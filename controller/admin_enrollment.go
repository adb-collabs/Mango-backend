package controller

import (
	"net/http"

	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// AdminListEnrollments — GET /admin/enrollments?status=&q=&page=&limit=
func AdminListEnrollments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := bson.M{}
	if s := q.Get("status"); s != "" {
		if !model.IsValidEnrollmentStatus(s) {
			helper.WriteError(w, http.StatusBadRequest, "status tidak dikenal")
			return
		}
		filter["status"] = s
	}
	if q.Get("q") != "" {
		ids, err := userIDsMatching(q.Get("q"))
		if err != nil {
			helper.WriteDBError(w, "EnrollList.cari", err)
			return
		}
		filter["user_id"] = bson.M{"$in": ids}
	}
	pg := helper.ReadPageParams(q)
	total, err := helper.CountDocs(model.CollEnrollments, filter)
	if err != nil {
		helper.WriteDBError(w, "EnrollList.hitung", err)
		return
	}
	es, err := helper.GetAllDocs[model.Enrollment](model.CollEnrollments, filter,
		options.Find().SetSort(bson.D{{Key: "enrolled_at", Value: -1}, {Key: "_id", Value: 1}}).SetSkip(pg.Skip()).SetLimit(int64(pg.Limit)))
	if err != nil {
		helper.WriteDBError(w, "EnrollList.daftar", err)
		return
	}
	ids := make([]string, 0, len(es))
	for _, e := range es {
		ids = append(ids, e.UserID)
	}
	users := map[string]model.User{}
	if len(ids) > 0 {
		us, err := helper.GetAllDocs[model.User](model.CollUsers, bson.M{"_id": bson.M{"$in": ids}})
		if err != nil {
			helper.WriteDBError(w, "EnrollList.user", err)
			return
		}
		for _, u := range us {
			users[u.ID] = u
		}
	}
	views := enrollmentViews(es)
	items := make([]map[string]any, 0, len(es))
	for i, e := range es {
		u := users[e.UserID]
		items = append(items, map[string]any{
			"enrollment": views[i],
			"user":       map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "affiliation": u.Affiliation, "is_active": u.IsActive},
		})
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "enrollments": items, "meta": pg.Meta(total)})
}

func enrollmentReply(w http.ResponseWriter, id, msg string) {
	e, err := helper.GetOneDoc[model.Enrollment](model.CollEnrollments, bson.M{"_id": id})
	if err != nil {
		helper.WriteDBError(w, "Enroll.baca", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "message": msg, "enrollment": enrollmentViews([]model.Enrollment{e})[0]})
}

func updateEnrollment(w http.ResponseWriter, id string, update bson.M) bool {
	matched, err := helper.UpdateOneRaw(model.CollEnrollments, bson.M{"_id": id}, update)
	if err != nil {
		helper.WriteDBError(w, "Enroll.ubah", err)
		return false
	}
	if matched == 0 {
		helper.WriteError(w, http.StatusNotFound, "enrollment tidak ditemukan")
		return false
	}
	return true
}

// AdminApproveEnrollment — POST /admin/enrollments/:id/approve. Body: {poksi_id}. Menautkan akun ke poksi.
func AdminApproveEnrollment(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/enrollments/:id/approve", "id")
	var req struct {
		PoksiID string `json:"poksi_id"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil || req.PoksiID == "" {
		helper.WriteError(w, http.StatusBadRequest, "poksi_id wajib diisi")
		return
	}
	if _, err := helper.GetOneDoc[model.Poksi](model.CollPoksi, bson.M{"_id": req.PoksiID}); err != nil {
		if err == helper.ErrNoDocument {
			helper.WriteError(w, http.StatusBadRequest, "Pusat Riset tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "Approve.poksi", err)
		return
	}
	t := now()
	if updateEnrollment(w, id, bson.M{
		"$set": bson.M{"status": model.EnrollmentApproved, "poksi_id": req.PoksiID, "approved_at": t, "approved_by": helper.GetUserID(r), "updated_at": t},
	}) {
		enrollmentReply(w, id, "akun ditautkan ke Pusat Riset")
	}
}

// AdminRevokeEnrollment — POST /admin/enrollments/:id/revoke (kembali ke pending, tautan poksi dilepas).
func AdminRevokeEnrollment(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/enrollments/:id/revoke", "id")
	if updateEnrollment(w, id, bson.M{
		"$set":   bson.M{"status": model.EnrollmentPending, "updated_at": now()},
		"$unset": bson.M{"poksi_id": "", "approved_at": "", "approved_by": ""},
	}) {
		enrollmentReply(w, id, "tautan Pusat Riset dilepas; pendaftaran kembali pending")
	}
}
