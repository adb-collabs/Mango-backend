package route_test

import (
	"context"
	"testing"

	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"crlpoksi.local/gocroot/testutil"
	"go.mongodb.org/mongo-driver/bson"
)

// Dir ACC membuka panel CRL dan memberi masukan; manajemen akun, kode undangan, penautan, dan Pusat Riset
// hanya untuk Superadmin.
func TestPeranDirACCDanSuperadmin(t *testing.T) {
	e := testutil.Setup(t)
	super, _ := e.MakeAdmin()
	dir, dirID := e.MakeDirACC()

	poksi := e.MakePoksi(super)
	tok, userID, r := e.Register(testutil.Email("pengurus"), createCode(e, super, map[string]any{"poksi_id": poksi}))
	want(t, r, 201, "daftar pengurus")
	want(t, e.Do("PUT", "/asesmen/saya", formulirTRL4(t, e, true), tok), 200, "simpan formulir")
	k := e.Do("POST", "/asesmen/saya/kirim", nil, tok)
	want(t, k, 200, "kirim formulir")
	idAsesmen := asMap(k.Map()["asesmen"])["id"].(string)

	if me := e.Do("GET", "/me", nil, dir); me.Map()["redirect"] != "/admin/crl/" {
		t.Errorf("Dir ACC diarahkan ke panel CRL: %s", me.Body)
	}

	// Yang diizinkan untuk Dir ACC.
	want(t, e.Do("GET", "/admin/crl", nil, dir), 200, "Dir ACC: rekap")
	want(t, e.Do("GET", "/admin/crl.csv", nil, dir), 200, "Dir ACC: CSV")
	want(t, e.Do("GET", "/admin/crl/"+idAsesmen, nil, dir), 200, "Dir ACC: detail")
	want(t, e.Do("PUT", "/admin/crl/"+idAsesmen+"/masukan", map[string]any{"kekuatan": "dasar riset kokoh"}, dir), 200, "Dir ACC: masukan")
	want(t, e.Do("PUT", "/admin/crl/"+idAsesmen+"/penetapan", map[string]any{"trl": 4, "irl": 3, "crl": 2}, dir), 200, "Dir ACC: penetapan")
	d := e.Do("GET", "/admin/crl/"+idAsesmen, nil, dir)
	if m := asMap(asMap(d.Map()["asesmen"])["masukan"]); m["diberikan_oleh"] != dirID {
		t.Errorf("pemberi masukan harus Dir ACC: %v", m)
	}
	if p := asMap(asMap(d.Map()["asesmen"])["penetapan"]); p["ditetapkan_oleh"] != dirID || p["kode_crl"] != "CRL 2" {
		t.Errorf("penetap harus Dir ACC: %v", p)
	}
	dash := e.Do("GET", "/admin/dashboard", nil, dir)
	want(t, dash, 200, "Dir ACC: dasbor")
	if m := dash.Map(); m["users"] != nil || m["kode_undangan"] != nil || m["enrollments"] != nil || m["asesmen"] == nil {
		t.Errorf("dasbor Dir ACC hanya angka formulir dan Pusat Riset: %s", dash.Body)
	}

	// Yang ditolak untuk Dir ACC.
	for _, c := range []struct{ m, p string }{
		{"GET", "/admin/users"}, {"GET", "/admin/users/" + userID}, {"POST", "/admin/users/" + userID + "/change-role"},
		{"POST", "/admin/users/" + userID + "/toggle-active"}, {"POST", "/admin/users/" + userID + "/revoke-sessions"},
		{"GET", "/admin/invite-codes"}, {"POST", "/admin/invite-codes"}, {"GET", "/admin/enrollments"},
		{"GET", "/admin/poksi"}, {"POST", "/admin/poksi"},
	} {
		want(t, e.Do(c.m, c.p, map[string]any{"role": "superadmin", "nama": "x"}, dir), 403, "Dir ACC: "+c.m+" "+c.p)
	}

	// Pengurus Pusat Riset tidak membuka panel ACC sama sekali.
	want(t, e.Do("GET", "/admin/dashboard", nil, tok), 403, "pengurus: dasbor")
	want(t, e.Do("GET", "/admin/crl", nil, tok), 403, "pengurus: rekap")

	// Superadmin memegang dasbor lengkap dan mengatur peran.
	if m := asMap(e.Do("GET", "/admin/dashboard", nil, super).Map()["users"]); m["diracc"] != float64(1) || m["superadmin"] != float64(1) {
		t.Errorf("dasbor Superadmin menghitung peran: %v", m)
	}
	want(t, e.Do("POST", "/admin/users/"+userID+"/change-role", map[string]any{"role": "admin"}, super), 400, "peran lama ditolak")
	want(t, e.Do("POST", "/admin/users/"+userID+"/change-role", map[string]any{"role": "diracc"}, super), 200, "angkat Dir ACC")
	l := e.Do("GET", "/admin/users?role=diracc", nil, super)
	want(t, l, 200, "saring Dir ACC")
	if n := len(asList(l.Map()["users"])); n != 2 {
		t.Errorf("saringan Dir ACC harus 2 akun: %d", n)
	}
}

func TestMigrasiPeranAdminMenjadiSuperadmin(t *testing.T) {
	e := testutil.Setup(t)
	_, id := e.MakeDirACC()
	ctx := context.Background()
	if _, err := e.DB.Collection(model.CollUsers).UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"role": "admin"}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // idempoten
		if err := helper.MigrateRoles(ctx, e.DB); err != nil {
			t.Fatal(err)
		}
	}
	var u model.User
	if err := e.DB.Collection(model.CollUsers).FindOne(ctx, bson.M{"_id": id}).Decode(&u); err != nil {
		t.Fatal(err)
	}
	if u.Role != model.RoleSuperadmin {
		t.Fatalf("peran admin harus menjadi superadmin: %q", u.Role)
	}
}
