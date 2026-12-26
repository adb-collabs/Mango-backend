package controller

import (
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// searchFilter membangun filter pencarian (tanpa membedakan huruf besar-kecil)
// atas bidang-bidang; masukan di-escape agar tidak ditafsirkan sebagai regex.
func searchFilter(q string, fields ...string) bson.M {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	re := primitive.Regex{Pattern: regexp.QuoteMeta(q), Options: "i"}
	or := bson.A{}
	for _, f := range fields {
		or = append(or, bson.M{f: re})
	}
	return bson.M{"$or": or}
}

func userIDsMatching(q string) ([]string, error) {
	f := searchFilter(q, "name", "email")
	if f == nil {
		return nil, nil
	}
	users, err := helper.GetAllDocs[model.User](model.CollUsers, f, options.Find().SetLimit(1000))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	return ids, nil
}

// AdminDashboard — GET /admin/dashboard. Dir ACC hanya menerima angka formulir dan Pusat Riset;
// angka akun, penautan, dan kode undangan hanya untuk Superadmin.
func AdminDashboard(w http.ResponseWriter, r *http.Request) {
	t := now()
	count := func(coll string, f bson.M) int64 {
		n, _ := helper.CountDocs(coll, f)
		return n
	}
	asesmen := map[string]int64{
		"draf":     count(model.CollAsesmen, bson.M{"status": model.AsesmenDraf}),
		"terkirim": count(model.CollAsesmen, bson.M{"status": model.AsesmenTerkirim}),
	}
	if helper.CurrentUser(r).Role != model.RoleSuperadmin {
		helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "poksi": count(model.CollPoksi, bson.M{}), "asesmen": asesmen})
		return
	}
	codes, err := helper.GetAllDocs[model.InviteCode](model.CollInviteCodes, bson.M{})
	if err != nil {
		helper.WriteDBError(w, "Dashboard.kode", err)
		return
	}
	usable := 0
	for i := range codes {
		if codes[i].IsUsable(t) {
			usable++
		}
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"users": map[string]int64{
			"total":      count(model.CollUsers, bson.M{}),
			"aktif":      count(model.CollUsers, bson.M{"is_active": true}),
			"nonaktif":   count(model.CollUsers, bson.M{"is_active": false}),
			"diracc":     count(model.CollUsers, bson.M{"role": model.RoleDirACC}),
			"superadmin": count(model.CollUsers, bson.M{"role": model.RoleSuperadmin}),
		},
		"enrollments": map[string]int64{
			"pending":   count(model.CollEnrollments, bson.M{"status": model.EnrollmentPending}),
			"disetujui": count(model.CollEnrollments, bson.M{"status": model.EnrollmentApproved}),
		},
		"poksi":            count(model.CollPoksi, bson.M{}),
		"asesmen":          asesmen,
		"kode_undangan":    map[string]int{"total": len(codes), "dapat_dipakai": usable},
		"pendaftar_7_hari": count(model.CollUsers, bson.M{"created_at": bson.M{"$gte": t.Add(-7 * 24 * time.Hour)}}),
	})
}

type adminUserView struct {
	model.User
	AuthMethods     []string         `json:"auth_methods"`
	Enrollments     []enrollmentView `json:"enrollments"`
	SessionsEvicted int              `json:"sessions_evicted"`
	LastEvictedAt   *time.Time       `json:"last_evicted_at,omitempty"`
}

func newAdminUserView(u model.User, es []model.Enrollment) adminUserView {
	return adminUserView{
		User: u, AuthMethods: u.AuthMethods(), Enrollments: enrollmentViews(es),
		SessionsEvicted: u.SessionsEvicted, LastEvictedAt: u.LastEvictedAt,
	}
}

// AdminUsers — GET /admin/users?q=&role=&aktif=&tergeser=&page=&limit=
// tergeser=true: hanya akun yang sesinya pernah tergeser login di perangkat
// lain (petunjuk akun dipakai melebihi batas perangkat).
func AdminUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := bson.M{}
	if s := searchFilter(q.Get("q"), "name", "email"); s != nil {
		filter = s
	}
	if role := q.Get("role"); model.RoleSah(role) {
		filter["role"] = role
	}
	if a := q.Get("aktif"); a == "true" || a == "false" {
		filter["is_active"] = a == "true"
	}
	if q.Get("tergeser") == "true" {
		filter["sessions_evicted"] = bson.M{"$gt": 0}
	}
	pg := helper.ReadPageParams(q)
	total, err := helper.CountDocs(model.CollUsers, filter)
	if err != nil {
		helper.WriteDBError(w, "AdminUsers.hitung", err)
		return
	}
	users, err := helper.GetAllDocs[model.User](model.CollUsers, filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: 1}}).SetSkip(pg.Skip()).SetLimit(int64(pg.Limit)))
	if err != nil {
		helper.WriteDBError(w, "AdminUsers.daftar", err)
		return
	}
	ids := make([]string, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	byUser := map[string][]model.Enrollment{}
	if len(ids) > 0 { // satu query untuk seluruh halaman, bukan satu per baris
		es, err := helper.GetAllDocs[model.Enrollment](model.CollEnrollments, bson.M{"user_id": bson.M{"$in": ids}})
		if err != nil {
			helper.WriteDBError(w, "AdminUsers.enrollments", err)
			return
		}
		for _, e := range es {
			byUser[e.UserID] = append(byUser[e.UserID], e)
		}
	}
	views := make([]adminUserView, 0, len(users))
	for _, u := range users {
		views = append(views, newAdminUserView(u, byUser[u.ID]))
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "users": views, "meta": pg.Meta(total)})
}

// AdminUserDetail — GET /admin/users/:id
func AdminUserDetail(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/users/:id", "id")
	u, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"_id": id})
	if err != nil {
		if err == helper.ErrNoDocument {
			helper.WriteError(w, http.StatusNotFound, "user tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "AdminUserDetail.user", err)
		return
	}
	es, err := helper.ListUserEnrollments(id)
	if err != nil {
		helper.WriteDBError(w, "AdminUserDetail.enrollments", err)
		return
	}
	sessions, err := helper.ListSessions(id)
	if err != nil {
		helper.WriteDBError(w, "AdminUserDetail.sesi", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "user": newAdminUserView(u, es),
		"sessions": sessions, "max_sessions": helper.MaxSessions,
	})
}

// AdminToggleActive — POST /admin/users/:id/toggle-active. Menonaktifkan user
// langsung mengakhiri sesinya (RequireAuth menolak akun nonaktif). Token lama
// tidak hidup lagi saat akun diaktifkan: tokens_valid_after dinaikkan dalam
// penulisan yang sama, dan semua sesinya dihapus.
func AdminToggleActive(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/users/:id/toggle-active", "id")
	if id == helper.GetUserID(r) {
		helper.WriteError(w, http.StatusBadRequest, "tidak dapat menonaktifkan akun sendiri")
		return
	}
	u, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"_id": id})
	if err != nil {
		if err == helper.ErrNoDocument {
			helper.WriteError(w, http.StatusNotFound, "user tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "Toggle.user", err)
		return
	}
	next := !u.IsActive
	t := now()
	set := bson.M{"is_active": next, "updated_at": t}
	if !next {
		set["tokens_valid_after"] = t
	}
	if err := helper.UpdateOneDoc(model.CollUsers, bson.M{"_id": id}, set); err != nil {
		helper.WriteDBError(w, "Toggle.simpan", err)
		return
	}
	if !next {
		// Gagal di sini tidak menggagalkan jawaban: akun sudah nonaktif dan
		// tokens_valid_after sudah menolak token lama. Menjawab galat justru
		// mengundang admin mengulang, padahal endpoint ini bolak-balik.
		if _, err := helper.DeleteUserSessions(id); err != nil {
			log.Printf("[admin] hapus sesi user nonaktif (user=%s): %v", id, err)
		}
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": id, "is_active": next})
}

// AdminRevokeSessions — POST /admin/users/:id/revoke-sessions. Mengeluarkan
// akun dari semua perangkat; pemiliknya dapat langsung masuk lagi.
func AdminRevokeSessions(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/users/:id/revoke-sessions", "id")
	if _, err := helper.GetOneDoc[model.User](model.CollUsers, bson.M{"_id": id}); err != nil {
		if err == helper.ErrNoDocument {
			helper.WriteError(w, http.StatusNotFound, "user tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "RevokeSessions.user", err)
		return
	}
	// tokens_valid_after ikut dinaikkan supaya token lama tetap tertolak
	// sekalipun penghapusan sesi gagal di tengah.
	t := now()
	if err := helper.UpdateOneDoc(model.CollUsers, bson.M{"_id": id}, bson.M{"tokens_valid_after": t, "updated_at": t}); err != nil {
		helper.WriteDBError(w, "RevokeSessions.simpan", err)
		return
	}
	n, err := helper.DeleteUserSessions(id)
	if err != nil {
		helper.WriteDBError(w, "RevokeSessions.hapus", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": id, "revoked": n})
}

// AdminChangeRole — POST /admin/users/:id/change-role. Body: {role}
func AdminChangeRole(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/users/:id/change-role", "id")
	var req struct {
		Role string `json:"role"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil || !model.RoleSah(req.Role) {
		helper.WriteError(w, http.StatusBadRequest, "role harus user, diracc, atau superadmin")
		return
	}
	if id == helper.GetUserID(r) {
		helper.WriteError(w, http.StatusBadRequest, "tidak dapat mengubah role akun sendiri")
		return
	}
	if err := helper.UpdateOneDoc(model.CollUsers, bson.M{"_id": id}, bson.M{"role": req.Role, "updated_at": now()}); err != nil {
		if err == helper.ErrNoDocument {
			helper.WriteError(w, http.StatusNotFound, "user tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "Role.simpan", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": id, "role": req.Role})
}
