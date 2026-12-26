package route_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/controller"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"crlpoksi.local/gocroot/testutil"
	"go.mongodb.org/mongo-driver/bson"
)

func sessionCount(e *testutil.Env, uid string) int64 {
	e.T.Helper()
	n, err := e.DB.Collection(model.CollSessions).CountDocuments(context.Background(), bson.M{"user_id": uid})
	if err != nil {
		e.T.Fatal(err)
	}
	return n
}

// Satu akun paling banyak aktif di helper.MaxSessions perangkat; login
// berikutnya mengeluarkan sesi yang paling lama tidak dipakai.
func TestSesiDibatasiPerAkun(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	email := testutil.Email("s")
	tok1, uid, _ := e.Register(email, "")
	l2 := e.Login(email, testutil.Password)
	want(t, l2, 200, "login perangkat kedua")
	tok2 := l2.Str("token")
	want(t, e.Do("GET", "/me", nil, tok1), 200, "perangkat pertama masih masuk")
	want(t, e.Do("GET", "/me", nil, tok2), 200, "perangkat kedua masuk")

	l3 := e.Login(email, testutil.Password)
	want(t, l3, 200, "login perangkat ketiga")
	tok3 := l3.Str("token")
	want(t, e.Do("GET", "/me", nil, tok1), 401, "sesi terlama tergeser")
	want(t, e.Do("GET", "/asesmen/saya", nil, tok1), 401, "sesi terlama tergeser di rute formulir")
	want(t, e.Do("GET", "/me", nil, tok2), 200, "perangkat kedua tetap masuk")
	me := e.Do("GET", "/me", nil, tok3)
	want(t, me, 200, "perangkat ketiga masuk")
	if _, ada := asMap(me.Map()["user"])["sessions_evicted"]; ada {
		t.Error("hitungan sesi tergeser tidak boleh tampil ke peserta")
	}
	if n := sessionCount(e, uid); n != helper.MaxSessions {
		t.Errorf("sesi tersimpan %d, seharusnya %d", n, helper.MaxSessions)
	}

	d := e.Do("GET", "/admin/users/"+uid, nil, admin)
	want(t, d, 200, "detail pengguna")
	// Daftar pengguna dapat disaring ke akun yang sesinya pernah tergeser.
	ls := e.Do("GET", "/admin/users?tergeser=true", nil, admin)
	want(t, ls, 200, "daftar pengguna tersaring")
	if us := asList(ls.Map()["users"]); len(us) != 1 || asMap(us[0])["id"] != uid || asMap(us[0])["sessions_evicted"] != float64(1) {
		t.Errorf("saringan tergeser harus berisi tepat akun itu: %s", ls.Body)
	}
	if n := len(asList(d.Map()["sessions"])); n != helper.MaxSessions {
		t.Errorf("admin melihat %d sesi, seharusnya %d", n, helper.MaxSessions)
	}
	if got := d.Map()["max_sessions"]; got != float64(helper.MaxSessions) {
		t.Errorf("max_sessions = %v", got)
	}
	u := asMap(d.Map()["user"])
	if u["sessions_evicted"] != float64(1) || u["last_evicted_at"] == nil {
		t.Errorf("sesi tergeser harus tercatat sekali: %v / %v", u["sessions_evicted"], u["last_evicted_at"])
	}
}

// Yang tergeser adalah sesi yang paling lama tidak dipakai, bukan yang paling
// lama dibuat: perangkat lama yang masih aktif bertahan, sesi yang ditinggalkan
// tanpa logout tergeser.
func TestSesiYangMasihDipakaiBertahan(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("lru")
	ponsel, _, _ := e.Register(email, "")
	ditinggal := e.Login(email, testutil.Password).Str("token")

	helper.Now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	want(t, e.Do("GET", "/me", nil, ponsel), 200, "perangkat lama dipakai lagi")
	baru := e.Login(email, testutil.Password).Str("token")
	want(t, e.Do("GET", "/me", nil, ponsel), 200, "perangkat lama yang aktif bertahan")
	want(t, e.Do("GET", "/me", nil, ditinggal), 401, "sesi yang tidak dipakai tergeser")
	want(t, e.Do("GET", "/me", nil, baru), 200, "login baru masuk")
}

// Token bertanda tangan sah milik satu akun tidak dapat menumpang sesi akun lain.
func TestSesiTidakDapatDipinjamAkunLain(t *testing.T) {
	e := testutil.Setup(t)
	tokA, _, _ := e.Register(testutil.Email("a"), "")
	_, idB, _ := e.Register(testutil.Email("b"), "")
	ca, err := helper.DecodeToken(tokA)
	if err != nil {
		t.Fatal(err)
	}
	silang, err := helper.EncodeToken(idB, ca.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	want(t, e.Do("GET", "/me", nil, silang), 401, "akun B dengan sesi akun A")
	want(t, e.Do("POST", "/logout", nil, silang), 200, "logout dengan token silang")
	want(t, e.Do("GET", "/me", nil, tokA), 200, "sesi akun A tidak ikut terhapus")
}

// Sesi kedaluwarsa yang dirapikan saat login bukan tanda akun dibagi, jadi
// tidak dihitung sebagai tergeser.
func TestSesiKedaluwarsaTidakDihitungTergeser(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("exp")
	_, uid, _ := e.Register(email, "")
	e.Login(email, testutil.Password)
	lampau := time.Now().UTC().Add(-time.Hour)
	if _, err := e.DB.Collection(model.CollSessions).UpdateMany(context.Background(), bson.M{"user_id": uid},
		bson.M{"$set": bson.M{"expires_at": lampau, "last_seen_at": lampau}}); err != nil {
		t.Fatal(err)
	}
	want(t, e.Login(email, testutil.Password), 200, "login pertama setelah sesi lama kedaluwarsa")
	want(t, e.Login(email, testutil.Password), 200, "login kedua")
	var u bson.M
	if err := e.DB.Collection(model.CollUsers).FindOne(context.Background(), bson.M{"_id": uid}).Decode(&u); err != nil {
		t.Fatal(err)
	}
	if v, ada := u["sessions_evicted"]; ada {
		t.Errorf("sesi kedaluwarsa tidak boleh dihitung tergeser: %v", v)
	}
	if n := sessionCount(e, uid); n > helper.MaxSessions {
		t.Errorf("sesi tersimpan %d, melebihi batas", n)
	}
}

// Batasnya per akun, bukan per IP: banyak akun dari satu alamat (wifi yang
// sama) semuanya dapat masuk dan tidak saling mengeluarkan.
func TestSesiTidakBergantungIP(t *testing.T) {
	e := testutil.Setup(t)
	const ip = "203.0.113.7"
	var toks []string
	for i := 0; i < 5; i++ {
		email := testutil.Email("wifi")
		_, _, r := e.Register(email, "")
		want(t, r, 201, "daftar")
		l := e.Do("POST", "/login", map[string]string{"email": email, "password": testutil.Password}, "", "X-Forwarded-For", ip)
		want(t, l, 200, "login dari IP bersama")
		toks = append(toks, l.Str("token"))
	}
	for i, tok := range toks {
		want(t, e.Do("GET", "/me", nil, tok, "X-Forwarded-For", ip), 200, "akun "+string(rune('1'+i))+" tetap masuk")
	}
}

func TestLogoutMengakhiriSesi(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("lo")
	tok1, uid, _ := e.Register(email, "")
	tok2 := e.Login(email, testutil.Password).Str("token")

	want(t, e.Do("POST", "/logout", nil, tok1), 200, "logout")
	want(t, e.Do("GET", "/me", nil, tok1), 401, "token tidak berlaku setelah logout")
	want(t, e.Do("GET", "/me", nil, tok2), 200, "perangkat lain tidak ikut keluar")
	want(t, e.Do("POST", "/logout", nil, tok1), 200, "logout ulang tetap ok")
	want(t, e.Do("POST", "/logout", nil, ""), 200, "logout tanpa token tetap ok")
	want(t, e.Do("POST", "/logout", nil, "bukan-token"), 200, "logout dengan token rusak tetap ok")
	if n := sessionCount(e, uid); n != 1 {
		t.Errorf("sesi tersisa %d, seharusnya 1", n)
	}
	// Slot yang dilepas logout bisa dipakai lagi tanpa menggeser perangkat lain.
	tok3 := e.Login(email, testutil.Password).Str("token")
	want(t, e.Do("GET", "/me", nil, tok2), 200, "perangkat lain tetap masuk setelah login baru")
	want(t, e.Do("GET", "/me", nil, tok3), 200, "login baru masuk")
}

func TestAdminKeluarkanSemuaPerangkat(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	email := testutil.Email("k")
	tok1, uid, _ := e.Register(email, "")
	tok2 := e.Login(email, testutil.Password).Str("token")
	lain, lainID, _ := e.Register(testutil.Email("lain"), "")

	want(t, e.Do("POST", "/admin/users/"+uid+"/revoke-sessions", nil, tok1), 403, "bukan admin")
	want(t, e.Do("POST", "/admin/users/tidak-ada/revoke-sessions", nil, admin), 404, "user tak dikenal")
	r := e.Do("POST", "/admin/users/"+uid+"/revoke-sessions", nil, admin)
	want(t, r, 200, "keluarkan semua perangkat")
	if r.Map()["revoked"] != float64(2) {
		t.Errorf("revoked = %v, seharusnya 2", r.Map()["revoked"])
	}
	want(t, e.Do("GET", "/me", nil, tok1), 401, "perangkat pertama keluar")
	want(t, e.Do("GET", "/me", nil, tok2), 401, "perangkat kedua keluar")
	want(t, e.Do("GET", "/me", nil, lain), 200, "akun lain tidak terpengaruh")
	if n := sessionCount(e, lainID); n != 1 {
		t.Errorf("sesi akun lain %d, seharusnya 1", n)
	}
	want(t, e.Do("GET", "/me", nil, admin), 200, "admin tidak ikut keluar")
	want(t, e.Login(email, testutil.Password), 200, "pemilik dapat masuk lagi")
}

// Sesi mencatat keterangan perangkat untuk admin, dan "terakhir aktif"
// diperbarui saat sesi dipakai lagi setelah selang tertentu.
func TestSesiKeteranganDanTerakhirAktif(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	email := testutil.Email("ua")
	_, uid, _ := e.Register(email, "")
	want(t, e.Do("POST", "/admin/users/"+uid+"/revoke-sessions", nil, admin), 200, "bersihkan sesi pendaftaran")
	l := e.Do("POST", "/login", map[string]string{"email": email, "password": testutil.Password}, "",
		"X-Forwarded-For", "198.51.100.9", "User-Agent", "PerambanUji/1.0")
	want(t, l, 200, "login")
	tok := l.Str("token")

	sesi := func() map[string]any {
		d := e.Do("GET", "/admin/users/"+uid, nil, admin)
		want(t, d, 200, "detail")
		ss := asList(d.Map()["sessions"])
		if len(ss) != 1 {
			t.Fatalf("seharusnya 1 sesi, ada %d", len(ss))
		}
		return asMap(ss[0])
	}
	s := sesi()
	if s["ip"] != "198.51.100.9" || s["user_agent"] != "PerambanUji/1.0" {
		t.Errorf("keterangan sesi: ip=%v ua=%v", s["ip"], s["user_agent"])
	}
	awal := s["last_seen_at"]
	if awal != s["created_at"] {
		t.Errorf("sesi baru: last_seen_at %v harus sama dengan created_at %v", awal, s["created_at"])
	}
	want(t, e.Do("GET", "/me", nil, tok), 200, "dipakai segera")
	if got := sesi()["last_seen_at"]; got != awal {
		t.Errorf("pemakaian segera tidak perlu menulis: %v", got)
	}
	helper.Now = func() time.Time { return time.Now().Add(6 * time.Minute) }
	want(t, e.Do("GET", "/me", nil, tok), 200, "dipakai 6 menit kemudian")
	if got := sesi()["last_seen_at"]; got == awal {
		t.Error("last_seen_at harus diperbarui setelah selang")
	}
}

// Login serentak ke satu akun tidak boleh meninggalkan sesi melebihi batas.
func TestSesiLoginSerentak(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("b")
	_, uid, _ := e.Register(email, "")
	const n = 8
	toks := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			toks[i] = e.Login(email, testutil.Password).Str("token")
		}(i)
	}
	wg.Wait()
	if c := sessionCount(e, uid); c != helper.MaxSessions {
		t.Errorf("sesi tersimpan %d, seharusnya %d", c, helper.MaxSessions)
	}
	hidup := 0
	for _, tok := range toks {
		if tok == "" {
			t.Fatal("login serentak gagal menerbitkan token")
		}
		if e.Do("GET", "/me", nil, tok).Code == 200 {
			hidup++
		}
	}
	if hidup != helper.MaxSessions {
		t.Errorf("token yang masih berlaku %d, seharusnya %d", hidup, helper.MaxSessions)
	}
}

// Login Google membuka sesi yang sama dengan login kata sandi dan ikut
// terkena batas perangkat.
func TestSesiLoginGoogleIkutDibatasi(t *testing.T) {
	e := testutil.Setup(t)
	orig, origID := controller.VerifyGoogle, config.GoogleClientID
	t.Cleanup(func() { controller.VerifyGoogle, config.GoogleClientID = orig, origID })
	config.GoogleClientID = "client-uji.apps.googleusercontent.com"
	id := controller.GoogleIdentity{Sub: "sub-sesi-1", Email: testutil.Email("gs"), Name: "Peserta Google", EmailVerified: true}
	controller.VerifyGoogle = func(_ context.Context, _, _ string) (controller.GoogleIdentity, error) { return id, nil }
	masuk := func(what string, code int) string {
		t.Helper()
		r := e.Do("POST", "/auth/google", map[string]string{"id_token": "valid"}, "")
		want(t, r, code, what)
		return r.Str("token")
	}
	tok1 := masuk("daftar lewat Google", 201)
	tok2 := masuk("login Google perangkat kedua", 200)
	want(t, e.Do("GET", "/me", nil, tok1), 200, "perangkat pertama masuk")
	tok3 := masuk("login Google perangkat ketiga", 200)
	want(t, e.Do("GET", "/me", nil, tok1), 401, "sesi terlama tergeser")
	want(t, e.Do("GET", "/me", nil, tok2), 200, "perangkat kedua tetap masuk")
	want(t, e.Do("GET", "/me", nil, tok3), 200, "perangkat ketiga masuk")
	want(t, e.Do("POST", "/logout", nil, tok3), 200, "logout")
	want(t, e.Do("GET", "/me", nil, tok3), 401, "token Google tidak berlaku setelah logout")
}

// Sesi yang dibuat pada waktu yang sama persis (MongoDB menyimpan waktu sampai milidetik) tetap tergeser
// menurut urutan pembuatan: yang terlama keluar lebih dulu, bukan sesi acak.
func TestSesiTergeserBerurutanWalauWaktuSeri(t *testing.T) {
	testutil.Setup(t)
	orig := helper.Now
	t.Cleanup(func() { helper.Now = orig })
	beku := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)
	helper.Now = func() time.Time { return beku }
	for i := 0; i < 20; i++ {
		uid := fmt.Sprintf("seri-%d", i)
		var s [3]model.Session
		for j := range s {
			var err error
			if s[j], err = helper.CreateSession(uid, nil); err != nil {
				t.Fatalf("putaran %d: buat sesi: %v", i, err)
			}
		}
		if _, err := helper.GetSession(s[0].ID, uid); err == nil {
			t.Fatalf("putaran %d: sesi terlama tidak tergeser", i)
		}
		for _, x := range s[1:] {
			if _, err := helper.GetSession(x.ID, uid); err != nil {
				t.Fatalf("putaran %d: sesi yang lebih baru ikut tergeser: %v", i, err)
			}
		}
	}
}
