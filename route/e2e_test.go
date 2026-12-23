package route_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/controller"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"crlpoksi.local/gocroot/testutil"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func want(t *testing.T, r testutil.Resp, code int, what string) {
	t.Helper()
	if r.Code != code {
		t.Fatalf("%s: status %d, seharusnya %d; badan: %s", what, r.Code, code, r.Body)
	}
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asList(v any) []any         { l, _ := v.([]any); return l }

// createCode membuat kode undangan; poksi baru dibuat bila badan tidak menyebut poksi_id.
func createCode(e *testutil.Env, admin string, body map[string]any) string {
	e.T.Helper()
	if _, ada := body["poksi_id"]; !ada {
		body["poksi_id"] = e.MakePoksi(admin)
	}
	r := e.Do("POST", "/admin/invite-codes", body, admin)
	want(e.T, r, 201, "buat kode undangan")
	return asMap(r.Map()["kode"])["code"].(string)
}

// ── Dasar ────────────────────────────────────────────────────

func TestHealthDanCORS(t *testing.T) {
	e := testutil.Setup(t)
	r := e.Do("GET", "/", nil, "")
	want(t, r, 200, "health")
	if m := r.Map(); m["db"] != "ok" || m["instrumen"] != "ok" || m["versi_aturan"] == nil {
		t.Errorf("health: %s", r.Body)
	}
	if r.Header.Get("Cache-Control") != "no-store" || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("header keamanan respons: %v", r.Header)
	}

	pre := e.Do("OPTIONS", "/login", nil, "", "Origin", testutil.TestOrigin, "Access-Control-Request-Method", "POST")
	want(t, pre, 204, "preflight")
	if pre.Header.Get("Access-Control-Allow-Origin") != testutil.TestOrigin {
		t.Errorf("origin sah harus diizinkan: %v", pre.Header)
	}
	// Formulir CRL disimpan dengan PUT: tanpa PUT di sini peramban menolak penyimpanan draf.
	for _, m := range []string{"PUT", "PATCH", "DELETE"} {
		if !strings.Contains(pre.Header.Get("Access-Control-Allow-Methods"), m) {
			t.Errorf("metode %s harus diizinkan CORS: %v", m, pre.Header)
		}
	}
	if h := pre.Header.Get("Access-Control-Allow-Headers"); !strings.Contains(h, "Authorization") || strings.Contains(h, "Token") {
		t.Errorf("hanya Authorization yang diizinkan: %q", h)
	}
	if pre.Header.Get("Access-Control-Allow-Credentials") != "" {
		t.Error("tanpa cookie, Allow-Credentials tidak boleh dikirim")
	}
	bad := e.Do("OPTIONS", "/login", nil, "", "Origin", "https://jahat.example")
	if bad.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("origin asing tidak boleh diizinkan: %v", bad.Header)
	}
	want(t, e.Do("GET", "/tidak-ada", nil, ""), 404, "rute asing")
}

func TestIndeksTerbentukDariKoneksiLazy(t *testing.T) {
	e := testutil.Setup(t) // Setup memakai helper.DB sungguhan
	wantIdx := map[string][]string{
		model.CollUsers:        {"uniq_email", "uniq_google_sub"},
		model.CollEnrollments:  {"uniq_user"},
		model.CollInviteCodes:  {"uniq_code"},
		model.CollPoksi:        {"uniq_nama"},
		model.CollAsesmen:      {"uniq_poksi_periode"},
		model.CollResetTokens:  {"uniq_user", "uniq_token_hash", "ttl_expires"},
		model.CollAuthThrottle: {"ttl_expires"},
	}
	for coll, names := range wantIdx {
		cur, err := e.DB.Collection(coll).Indexes().List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var docs []bson.M
		if err := cur.All(context.Background(), &docs); err != nil {
			t.Fatal(err)
		}
		have := map[string]bson.M{}
		for _, d := range docs {
			have[d["name"].(string)] = d
		}
		for _, n := range names {
			if have[n] == nil {
				t.Errorf("%s: indeks %s tidak ada", coll, n)
			}
		}
	}
	// Idempoten: memanggil lagi tidak boleh galat.
	if err := helper.EnsureIndexes(context.Background(), e.DB); err != nil {
		t.Errorf("EnsureIndexes kedua: %v", err)
	}
}

// Mengubah kunci sebuah indeks tanpa mengganti namanya pernah membuat seluruh
// koneksi database gagal di produksi, karena createIndexes menolak nama yang
// sudah dipakai dengan definisi lain dan Connect membatalkan koneksi saat
// EnsureIndexes galat. Indeks lama harus dibuang sendiri lalu dibuat ulang.
func TestIndeksBerubahDefinisiDiperbaruiSendiri(t *testing.T) {
	e := testutil.Setup(t)
	ctx := context.Background()
	idx := e.DB.Collection(model.CollAsesmen).Indexes()
	if _, err := idx.DropOne(ctx, "uniq_poksi_periode"); err != nil {
		t.Fatal(err)
	}
	// Definisi lama: nama sama, kunci berbeda.
	lama := mongo.IndexModel{
		Keys:    bson.D{{Key: "poksi_id", Value: 1}, {Key: "skema", Value: 1}, {Key: "periode", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_poksi_periode"),
	}
	if _, err := idx.CreateOne(ctx, lama); err != nil {
		t.Fatal(err)
	}
	if err := helper.EnsureIndexes(ctx, e.DB); err != nil {
		t.Fatalf("EnsureIndexes harus memperbaiki indeks yang berubah definisi, bukan galat: %v", err)
	}
	cur, err := idx.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if d["name"] == "uniq_poksi_periode" {
			if got := fmt.Sprint(d["key"]); !strings.Contains(got, "poksi_id") || strings.Contains(got, "skema") {
				t.Errorf("kunci indeks tidak diperbarui: %v", got)
			}
			return
		}
	}
	t.Error("indeks uniq_poksi_periode hilang setelah pembaruan")
}

func TestDBMatiLaluHidupTanpaRestart(t *testing.T) {
	e := testutil.Setup(t)
	tok, _, r := e.Register(testutil.Email("u"), "")
	want(t, r, 201, "daftar")
	want(t, e.Do("GET", "/me", nil, tok), 200, "me sebelum DB mati")

	good := config.MongoString
	helper.ResetDB()
	config.MongoString = "mongodb://127.0.0.1:1" // tak ada yang mendengarkan
	r = e.Do("GET", "/me", nil, tok)
	want(t, r, 503, "me saat DB mati (bukan lolos diam-diam)")
	start := time.Now()
	want(t, e.Do("GET", "/me", nil, tok), 503, "me saat masih dalam jeda coba-ulang")
	if d := time.Since(start); d > 800*time.Millisecond {
		t.Errorf("permintaan dalam jeda coba-ulang harus langsung gagal, butuh %v", d)
	}

	config.MongoString = good
	time.Sleep(2200 * time.Millisecond) // lewati jeda coba-ulang
	want(t, e.Do("GET", "/me", nil, tok), 200, "me setelah DB hidup kembali, tanpa restart proses")
}

// ── Pendaftaran, akses, persetujuan ──────────────────────────

func TestPendaftaranValidasiDanDuplikat(t *testing.T) {
	e := testutil.Setup(t)
	base := func() map[string]any {
		return map[string]any{"name": "Nama Uji", "email": testutil.Email("v"), "password": testutil.Password, "affiliation": "Univ Uji"}
	}
	post := func(mut func(map[string]any)) testutil.Resp {
		b := base()
		mut(b)
		return e.Do("POST", "/register", b, "", "X-Forwarded-For", "10.9.0."+string(rune('1'+len(e.T.Name())%8)))
	}
	cases := map[string]func(map[string]any){
		"nama pendek":       func(b map[string]any) { b["name"] = "A" },
		"email buruk":       func(b map[string]any) { b["email"] = "bukan-email" },
		"email bentuk nama": func(b map[string]any) { b["email"] = "Nama <a@b.co>" },
		"sandi pendek":      func(b map[string]any) { b["password"] = "1234567" },
		"sandi >72 byte":    func(b map[string]any) { b["password"] = strings.Repeat("a", 73) },
		"afiliasi kosong":   func(b map[string]any) { b["affiliation"] = " " },
	}
	for name, mut := range cases {
		if r := post(mut); r.Code != 400 {
			t.Errorf("%s: status %d, seharusnya 400: %s", name, r.Code, r.Body)
		}
	}
	// 72 byte tepat masih diterima (batas bcrypt).
	r := post(func(b map[string]any) { b["password"] = strings.Repeat("a", 72) })
	want(t, r, 201, "sandi 72 byte")
	// Email ganda (tanpa membedakan huruf besar-kecil) menjadi 409.
	email := testutil.Email("dup")
	_, _, r1 := e.Register(email, "")
	want(t, r1, 201, "pendaftaran pertama")
	_, _, r2 := e.Register(strings.ToUpper(email), "")
	want(t, r2, 409, "pendaftaran ganda")
	want(t, e.Do("POST", "/register", "{bukan json", ""), 400, "badan rusak")
}

func TestPendaftaranDibatasiPerIP(t *testing.T) {
	e := testutil.Setup(t)
	var last testutil.Resp
	for i := 0; i < 101; i++ {
		last = e.Do("POST", "/register", map[string]any{"name": "x"}, "", "X-Forwarded-For", "203.0.113.50")
	}
	want(t, last, 429, "percobaan ke-101 dari IP sama")
	if last.Header.Get("Retry-After") == "" {
		t.Error("429 harus membawa Retry-After")
	}
}

func TestKodeUndanganLangsungDisetujuiDanKuotaAtomik(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	code := createCode(e, admin, map[string]any{"max_uses": 3})

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, rejected := 0, 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, r := e.Register(testutil.Email("c"), code)
			mu.Lock()
			defer mu.Unlock()
			switch r.Code {
			case 201:
				ok++
			case 400:
				rejected++
			default:
				t.Errorf("status tak terduga %d: %s", r.Code, r.Body)
			}
		}()
	}
	wg.Wait()
	if ok != 3 || rejected != 7 {
		t.Fatalf("kuota 3 harus lolos tepat 3 dari 10 pendaftar serentak: lolos=%d ditolak=%d", ok, rejected)
	}
	var ic model.InviteCode
	if err := e.DB.Collection(model.CollInviteCodes).FindOne(context.Background(), bson.M{"code": code}).Decode(&ic); err != nil {
		t.Fatal(err)
	}
	if ic.UsedCount != 3 {
		t.Errorf("used_count=%d, seharusnya 3", ic.UsedCount)
	}
	// Yang ditolak tidak meninggalkan user setengah jadi: admin + 3 peserta.
	if n, _ := e.DB.Collection(model.CollUsers).CountDocuments(context.Background(), bson.M{}); n != 4 {
		t.Errorf("jumlah user=%d, seharusnya 4", n)
	}
	// Yang lolos langsung disetujui dan tertaut ke poksi pemilik kode, dengan jejak kode yang dipakai.
	cur, err := e.DB.Collection(model.CollEnrollments).Find(context.Background(), bson.M{"used_invite_code": code})
	if err != nil {
		t.Fatal(err)
	}
	var all []model.Enrollment
	if err := cur.All(context.Background(), &all); err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("pendaftaran berkode=%d, seharusnya 3", len(all))
	}
	for _, en := range all {
		if en.Status != model.EnrollmentApproved || en.PoksiID == "" || en.ApprovedAt == nil || en.InviteCodeID == "" {
			t.Errorf("pendaftar berkode harus langsung disetujui dan tertaut ke poksi: %+v", en)
		}
	}
}

func TestKodeUndanganTidakTerpakaiBilaPendaftaranGagal(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	code := createCode(e, admin, map[string]any{"max_uses": 5})
	email := testutil.Email("sudah")
	_, _, r := e.Register(email, "")
	want(t, r, 201, "akun awal")
	_, _, r = e.Register(email, code) // email ganda: harus 409 dan kode tidak terpotong
	want(t, r, 409, "email ganda dengan kode")
	var ic model.InviteCode
	_ = e.DB.Collection(model.CollInviteCodes).FindOne(context.Background(), bson.M{"code": code}).Decode(&ic)
	if ic.UsedCount != 0 {
		t.Errorf("kode tidak boleh terpotong oleh pendaftaran yang gagal; used_count=%d", ic.UsedCount)
	}
	_, _, r = e.Register(testutil.Email("y"), "SALAH123")
	want(t, r, 400, "kode tak ada")
	// kode nonaktif ditolak
	id := ""
	l := e.Do("GET", "/admin/invite-codes", nil, admin)
	for _, k := range asList(l.Map()["kode"]) {
		if asMap(k)["code"] == code {
			id = asMap(k)["id"].(string)
		}
	}
	want(t, e.Do("POST", "/admin/invite-codes/"+id+"/toggle", nil, admin), 200, "nonaktifkan kode")
	_, _, r = e.Register(testutil.Email("z"), code)
	want(t, r, 400, "kode nonaktif")
}

// Pendaftar yang memakai kode undangan langsung tertaut ke poksi pemilik kode dan bisa membuka formulirnya.
// Tanpa kode menunggu Lembaga Kolaborasi menautkannya ke poksi.
func TestDaftarDenganKodeLangsungDisetujui(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	poksi := e.MakePoksi(admin)
	code := createCode(e, admin, map[string]any{"poksi_id": poksi})

	tokP, uidP, rp := e.Register(testutil.Email("p"), "")
	want(t, rp, 201, "daftar tanpa kode")
	if rp.Str("redirect") != "/pending-approval/" {
		t.Errorf("tanpa kode harus menunggu persetujuan: %s", rp.Body)
	}
	if r := e.Do("GET", "/asesmen/saya", nil, tokP); r.Code != 403 || r.Str("redirect") != "/pending-approval/" {
		t.Errorf("tanpa kode: formulir terkunci dan diarahkan ke halaman menunggu: %d %s", r.Code, r.Body)
	}

	tok, uid, r := e.Register(testutil.Email("k"), code)
	want(t, r, 201, "daftar dengan kode")
	if r.Str("redirect") != "/formulir/" || !strings.Contains(r.Str("message"), "langsung tertaut") {
		t.Errorf("dengan kode harus ke formulir dengan pesan tertaut: %s", r.Body)
	}
	a := e.Do("GET", "/asesmen/saya", nil, tok)
	want(t, a, 200, "formulir langsung terbuka")
	if asMap(a.Map()["asesmen"])["poksi_id"] != poksi {
		t.Errorf("asesmen harus milik poksi pemilik kode: %s", a.Body)
	}
	var en model.Enrollment
	if err := e.DB.Collection(model.CollEnrollments).FindOne(context.Background(), bson.M{"user_id": uid}).Decode(&en); err != nil {
		t.Fatal(err)
	}
	if en.Status != model.EnrollmentApproved || en.PoksiID != poksi || en.ApprovedAt == nil || en.ApprovedBy != "" || en.UsedInviteCode != code || en.InviteCodeID == "" {
		t.Errorf("enrollment berkode: %+v", en)
	}

	// Admin menautkan akun tanpa kode ke poksi; poksi_id wajib dan harus ada.
	var enP model.Enrollment
	if err := e.DB.Collection(model.CollEnrollments).FindOne(context.Background(), bson.M{"user_id": uidP}).Decode(&enP); err != nil {
		t.Fatal(err)
	}
	want(t, e.Do("POST", "/admin/enrollments/"+enP.ID+"/approve", map[string]any{}, admin), 400, "approve tanpa poksi")
	want(t, e.Do("POST", "/admin/enrollments/"+enP.ID+"/approve", map[string]any{"poksi_id": "hantu"}, admin), 400, "approve poksi asing")
	want(t, e.Do("POST", "/admin/enrollments/"+enP.ID+"/approve", map[string]any{"poksi_id": poksi}, admin), 200, "approve")
	want(t, e.Do("GET", "/asesmen/saya", nil, tokP), 200, "setelah ditautkan formulir terbuka")

	// Admin tetap dapat mencabut; kode tidak bisa dipakai lagi untuk menyetujui ulang.
	want(t, e.Do("POST", "/admin/enrollments/"+en.ID+"/revoke", nil, admin), 200, "cabut")
	want(t, e.Do("GET", "/asesmen/saya", nil, tok), 403, "setelah dicabut formulir terkunci")
	want(t, e.Do("POST", "/api/enroll", map[string]string{"invite_code": code}, tok), 409, "kode tidak menyetujui ulang")
}

// ── Sesi: akun nonaktif, kata sandi, token lama ──────────────

func TestAkunNonaktifTokenLamaDitolak(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	email := testutil.Email("n")
	tok, uid, _ := e.Register(email, "")
	want(t, e.Do("GET", "/me", nil, tok), 200, "me aktif")

	want(t, e.Do("POST", "/admin/users/"+uid+"/toggle-active", nil, admin), 200, "nonaktifkan")
	r := e.Do("GET", "/me", nil, tok)
	want(t, r, 401, "token lama user nonaktif (SLR: tetap lolos sampai kedaluwarsa)")
	want(t, e.Do("GET", "/asesmen/saya", nil, tok), 401, "formulir user nonaktif")
	// Login: kata sandi salah tetap 401 generik; benar baru dilaporkan nonaktif (403).
	want(t, e.Login(email, "salah-salah"), 401, "login salah")
	want(t, e.Login(email, testutil.Password), 403, "login benar tetapi nonaktif")

	want(t, e.Do("POST", "/admin/users/"+uid+"/toggle-active", nil, admin), 200, "aktifkan kembali")
	want(t, e.Do("GET", "/me", nil, tok), 401, "token lama tidak hidup lagi setelah diaktifkan")
	nl := e.Login(email, testutil.Password)
	want(t, nl, 200, "login setelah diaktifkan")
	want(t, e.Do("GET", "/me", nil, nl.Str("token")), 200, "sesi baru sah")
}

func TestUserBukanAdminDitolakAdminAPI(t *testing.T) {
	e := testutil.Setup(t)
	tok, _, _ := e.Register(testutil.Email("u"), "")
	for _, p := range []string{"/admin/dashboard", "/admin/users", "/admin/enrollments", "/admin/invite-codes", "/admin/poksi", "/admin/crl", "/admin/crl.csv"} {
		want(t, e.Do("GET", p, nil, tok), 403, "admin API oleh non-admin: "+p)
		want(t, e.Do("GET", p, nil, ""), 401, "admin API tanpa token: "+p)
	}
	want(t, e.Do("GET", "/me", nil, "v4.public.bukan-token"), 401, "token sampah")
	// Header lama milik SLR tidak diterima.
	want(t, e.Do("GET", "/me", nil, "", "Token", tok), 401, "header Token tidak dipakai")
}

func TestLoginSeragamDanDibatasi(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("l")
	_, _, _ = e.Register(email, "")

	salah := e.Do("POST", "/login", map[string]string{"email": email, "password": "salah-salah"}, "", "X-Forwarded-For", "198.51.100.1")
	asing := e.Do("POST", "/login", map[string]string{"email": testutil.Email("tak-ada"), "password": "salah-salah"}, "", "X-Forwarded-For", "198.51.100.2")
	want(t, salah, 401, "sandi salah")
	want(t, asing, 401, "email tak dikenal")
	if salah.Str("message") != asing.Str("message") || salah.Str("message") == "" {
		t.Errorf("pesan harus identik: %q vs %q", salah.Str("message"), asing.Str("message"))
	}

	ip := "198.51.100.77"
	for i := 0; i < 5; i++ {
		want(t, e.Do("POST", "/login", map[string]string{"email": email, "password": "salah-" + string(rune('a'+i))}, "", "X-Forwarded-For", ip), 401, "gagal ke-"+string(rune('1'+i)))
	}
	r := e.Do("POST", "/login", map[string]string{"email": email, "password": testutil.Password}, "", "X-Forwarded-For", ip)
	want(t, r, 429, "setelah 5 gagal, bahkan kata sandi benar ditahan")
	if r.Header.Get("Retry-After") == "" {
		t.Error("429 harus membawa Retry-After")
	}
	// IP lain (batas per-email lebih longgar) tetap bisa masuk dengan kata sandi benar.
	want(t, e.Do("POST", "/login", map[string]string{"email": email, "password": testutil.Password}, "", "X-Forwarded-For", "198.51.100.88"), 200, "IP lain")

	// Batas per-email menahan serangan terdistribusi (IP berganti-ganti).
	victim := testutil.Email("korban")
	_, _, _ = e.Register(victim, "")
	var last testutil.Resp
	for i := 0; i < 21; i++ {
		last = e.Do("POST", "/login", map[string]string{"email": victim, "password": "salah-salah"}, "", "X-Forwarded-For", "192.0.2."+string(rune('0'+i%10))+string(rune('0'+i/10)))
	}
	want(t, last, 429, "gagal ke-21 dari IP berbeda-beda")
}

func TestLoginBerhasilMembersihkanHitungan(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("b")
	_, _, _ = e.Register(email, "")
	ip := "198.51.100.5"
	for round := 0; round < 3; round++ { // 4 gagal + 1 sukses, diulang: tidak boleh pernah 429
		for i := 0; i < 4; i++ {
			want(t, e.Do("POST", "/login", map[string]string{"email": email, "password": "salah-salah"}, "", "X-Forwarded-For", ip), 401, "gagal")
		}
		want(t, e.Do("POST", "/login", map[string]string{"email": email, "password": testutil.Password}, "", "X-Forwarded-For", ip), 200, "sukses")
	}
}

func TestResetKataSandi(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("r")
	old, uid, _ := e.Register(email, "")
	time.Sleep(1100 * time.Millisecond) // token lama harus terbit sedikitnya satu detik sebelum reset

	// Email tak dikenal: respons generik, tidak ada email.
	g := e.Do("POST", "/auth/forgot-password", map[string]string{"email": testutil.Email("asing")}, "")
	want(t, g, 200, "forgot email asing")
	if e.Mailer.Count() != 0 {
		t.Error("email tak dikenal tidak boleh dikirimi email")
	}
	want(t, e.Do("POST", "/auth/forgot-password", map[string]string{"email": email}, ""), 200, "forgot")
	if e.Mailer.Count() != 1 {
		t.Fatalf("seharusnya 1 email terkirim, ada %d", e.Mailer.Count())
	}
	if !strings.Contains(e.Mailer.Sent[0].Body, testutil.TestOrigin+"/reset-password/?token=") {
		t.Errorf("tautan harus ke FRONTEND_BASE_URL: %s", e.Mailer.Sent[0].Body)
	}
	token := e.Mailer.LastResetToken()
	if len(token) != 64 {
		t.Fatalf("token reset: %q", token)
	}
	// Yang disimpan hanya hash.
	if n, _ := e.DB.Collection(model.CollResetTokens).CountDocuments(context.Background(), bson.M{"token_hash": token}); n != 0 {
		t.Error("token mentah tidak boleh tersimpan")
	}
	// Jeda 2 menit: permintaan kedua tidak mengirim email lagi, tetap 200 generik.
	g2 := e.Do("POST", "/auth/forgot-password", map[string]string{"email": email}, "")
	want(t, g2, 200, "forgot kedua")
	if e.Mailer.Count() != 1 || g2.Str("message") != g.Str("message") {
		t.Errorf("jeda: email=%d pesan=%q vs %q", e.Mailer.Count(), g2.Str("message"), g.Str("message"))
	}

	want(t, e.Do("POST", "/auth/reset-password", map[string]string{"token": "salah", "password": "sandi-baru-123"}, ""), 400, "token salah")
	want(t, e.Do("POST", "/auth/reset-password", map[string]string{"token": token, "password": "pendek"}, ""), 400, "sandi baru pendek")
	ok := e.Do("POST", "/auth/reset-password", map[string]string{"token": token, "password": "sandi-baru-123"}, "")
	want(t, ok, 200, "reset berhasil")
	want(t, e.Do("POST", "/auth/reset-password", map[string]string{"token": token, "password": "sandi-baru-456"}, ""), 400, "token sekali pakai")

	want(t, e.Do("GET", "/me", nil, old), 401, "sesi lama berakhir setelah reset (SLR: tetap berlaku)")
	if n, _ := e.DB.Collection(model.CollSessions).CountDocuments(context.Background(), bson.M{"user_id": uid}); n != 0 {
		t.Errorf("reset harus menghapus semua sesi, tersisa %d", n)
	}
	want(t, e.Login(email, testutil.Password), 401, "sandi lama tak berlaku")
	nl := e.Login(email, "sandi-baru-123")
	want(t, nl, 200, "login sandi baru")
	want(t, e.Do("GET", "/me", nil, nl.Str("token")), 200, "token baru sah walau terbit tepat setelah reset")
	_ = uid
}

func TestResetUserNonaktifDanKegagalanEmail(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	email := testutil.Email("nr")
	_, uid, _ := e.Register(email, "")
	want(t, e.Do("POST", "/admin/users/"+uid+"/toggle-active", nil, admin), 200, "nonaktifkan")
	want(t, e.Do("POST", "/auth/forgot-password", map[string]string{"email": email}, ""), 200, "forgot nonaktif")
	if e.Mailer.Count() != 0 {
		t.Error("user nonaktif tidak boleh dikirimi email reset")
	}
	// Kegagalan pengiriman tidak dibocorkan ke klien.
	want(t, e.Do("POST", "/admin/users/"+uid+"/toggle-active", nil, admin), 200, "aktifkan")
	e.Mailer.Fail = http.ErrServerClosed
	r := e.Do("POST", "/auth/forgot-password", map[string]string{"email": email}, "")
	want(t, r, 200, "forgot saat email gagal dikirim")
	if strings.Contains(string(r.Body), "gagal") || strings.Contains(string(r.Body), "Brevo") {
		t.Errorf("galat pengiriman bocor ke klien: %s", r.Body)
	}
}

func TestResetDibatasiPerIP(t *testing.T) {
	e := testutil.Setup(t)
	var last testutil.Resp
	for i := 0; i < 11; i++ {
		last = e.Do("POST", "/auth/reset-password", map[string]string{"token": "tebakan", "password": "sandi-baru-123"}, "", "X-Forwarded-For", "203.0.113.99")
	}
	want(t, last, 429, "tebakan token ke-11")
}

func TestTokensValidAfterPresisiDetik(t *testing.T) {
	e := testutil.Setup(t)
	tok, uid, _ := e.Register(testutil.Email("tv"), "")
	claims, err := helper.DecodeToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	set := func(ts time.Time) {
		if _, err := e.DB.Collection(model.CollUsers).UpdateOne(context.Background(), bson.M{"_id": uid}, bson.M{"$set": bson.M{"tokens_valid_after": ts}}); err != nil {
			t.Fatal(err)
		}
	}
	sec := claims.IssuedAt.Truncate(time.Second)
	set(sec.Add(999 * time.Millisecond)) // detik yang sama dengan iat: tetap sah
	want(t, e.Do("GET", "/me", nil, tok), 200, "tokens_valid_after di detik yang sama")
	set(sec.Add(time.Second)) // detik berikutnya: token lebih lama, ditolak
	want(t, e.Do("GET", "/me", nil, tok), 401, "tokens_valid_after di detik berikutnya")
}

// ── Kode undangan ────────────────────────────────────────────

func TestAdminKodeUndangan(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	poksi := e.MakePoksi(admin)
	want(t, e.Do("POST", "/admin/invite-codes", map[string]any{}, admin), 400, "tanpa poksi_id")
	want(t, e.Do("POST", "/admin/invite-codes", map[string]any{"poksi_id": "hantu"}, admin), 400, "poksi asing")
	want(t, e.Do("POST", "/admin/invite-codes", map[string]any{"max_uses": -1, "poksi_id": poksi}, admin), 400, "max_uses negatif")
	want(t, e.Do("POST", "/admin/invite-codes", map[string]any{"expires_at": "2020-01-01T00:00:00Z", "poksi_id": poksi}, admin), 400, "kedaluwarsa di masa lalu")
	want(t, e.Do("POST", "/admin/invite-codes", map[string]any{"code": "ab!", "poksi_id": poksi}, admin), 400, "kode kustom tak valid")

	r := e.Do("POST", "/admin/invite-codes", map[string]any{"code": "kelas-a1", "notes": "angkatan 1", "poksi_id": poksi}, admin)
	want(t, r, 400, "tanda hubung bukan alfanumerik")
	r = e.Do("POST", "/admin/invite-codes", map[string]any{"code": "kelasa1", "notes": "angkatan 1", "poksi_id": poksi}, admin)
	want(t, r, 201, "kode kustom")
	k := asMap(r.Map()["kode"])
	if k["code"] != "KELASA1" || k["state"] != "active" || k["poksi_id"] != poksi {
		t.Errorf("kode: %v", k)
	}
	id := k["id"].(string)
	want(t, e.Do("POST", "/admin/invite-codes", map[string]any{"code": "KELASA1", "poksi_id": poksi}, admin), 409, "kode kustom ganda")

	gen := createCode(e, admin, map[string]any{"max_uses": 1})
	if len(gen) != 8 || strings.ContainsAny(gen, "01OIL") {
		t.Errorf("kode acak: %q", gen)
	}

	p := e.Do("PATCH", "/admin/invite-codes/"+id, map[string]any{"max_uses": 2, "notes": "diubah"}, admin)
	want(t, p, 200, "patch")
	if k := asMap(p.Map()["kode"]); k["max_uses"].(float64) != 2 || k["notes"] != "diubah" {
		t.Errorf("patch: %v", k)
	}
	want(t, e.Do("PATCH", "/admin/invite-codes/"+id, map[string]any{"trial_days": 10}, admin), 400, "trial_days tidak dapat diubah lagi")
	want(t, e.Do("PATCH", "/admin/invite-codes/"+id, map[string]any{"is_active": false}, admin), 400, "is_active lewat patch ditolak")
	want(t, e.Do("PATCH", "/admin/invite-codes/"+id, map[string]any{"code": "BARU"}, admin), 400, "code tidak dapat diubah")
	want(t, e.Do("PATCH", "/admin/invite-codes/"+id, map[string]any{"expires_at": "2099-01-01T00:00:00Z"}, admin), 200, "set expires_at")
	cl := e.Do("PATCH", "/admin/invite-codes/"+id, map[string]any{"expires_at": nil}, admin)
	want(t, cl, 200, "hapus expires_at")
	if asMap(cl.Map()["kode"])["expires_at"] != nil {
		t.Errorf("expires_at harus terhapus: %s", cl.Body)
	}
	want(t, e.Do("PATCH", "/admin/invite-codes/hantu", map[string]any{"notes": "x"}, admin), 404, "patch id asing")

	want(t, e.Do("POST", "/admin/invite-codes/"+id+"/toggle", nil, admin), 200, "toggle")
	if l := e.Do("GET", "/admin/invite-codes?state=disabled", nil, admin); len(asList(l.Map()["kode"])) != 1 {
		t.Errorf("filter state: %s", l.Body)
	}
	l := e.Do("GET", "/admin/invite-codes?limit=1&page=2", nil, admin)
	if m := asMap(l.Map()["meta"]); m["total"].(float64) != 2 || m["total_pages"].(float64) != 2 || len(asList(l.Map()["kode"])) != 1 {
		t.Errorf("paginasi: %s", l.Body)
	}
}

func TestGoogleDenganKodeLangsungDisetujui(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	orig, origID := controller.VerifyGoogle, config.GoogleClientID
	t.Cleanup(func() { controller.VerifyGoogle, config.GoogleClientID = orig, origID })
	config.GoogleClientID = "client-uji.apps.googleusercontent.com"
	id := controller.GoogleIdentity{Sub: "sub-kode-1", Email: testutil.Email("gk"), Name: "Peserta Google", EmailVerified: true}
	controller.VerifyGoogle = func(_ context.Context, _, _ string) (controller.GoogleIdentity, error) { return id, nil }
	code := createCode(e, admin, map[string]any{"max_uses": 1})

	r := e.Do("POST", "/auth/google", map[string]string{"id_token": "valid", "invite_code": code}, "")
	want(t, r, 201, "daftar lewat Google dengan kode")
	tok := r.Str("token")
	// Akun Google melengkapi afiliasi dulu (aturan lama); sesudahnya akses penuh langsung terbuka tanpa menunggu admin.
	want(t, e.Do("POST", "/me/profile", map[string]string{"affiliation": "Universitas Google"}, tok), 200, "lengkapi profil")
	want(t, e.Do("GET", "/asesmen/saya", nil, tok), 200, "formulir langsung terbuka (Google dan kode)")

	// Kuota 1 sudah terpakai: pendaftar Google lain dengan kode yang sama ditolak dan tidak meninggalkan akun.
	id = controller.GoogleIdentity{Sub: "sub-kode-2", Email: testutil.Email("gk2"), Name: "Peserta Lain", EmailVerified: true}
	want(t, e.Do("POST", "/auth/google", map[string]string{"id_token": "valid", "invite_code": code}, ""), 400, "kuota habis")
	if n, _ := e.DB.Collection(model.CollUsers).CountDocuments(context.Background(), bson.M{"google_sub": "sub-kode-2"}); n != 0 {
		t.Errorf("pendaftar yang ditolak tidak boleh meninggalkan akun: %d", n)
	}
}

func TestGoogleSSO(t *testing.T) {
	e := testutil.Setup(t)
	orig := controller.VerifyGoogle
	t.Cleanup(func() { controller.VerifyGoogle = orig })

	want(t, e.Do("POST", "/auth/google", map[string]string{"id_token": "x"}, ""), 503, "SSO nonaktif tanpa client id")

	config.GoogleClientID = "client-uji.apps.googleusercontent.com"
	id := controller.GoogleIdentity{Sub: "sub-1", Email: testutil.Email("g"), Name: "Pengguna Google", EmailVerified: true}
	gEmail := id.Email
	controller.VerifyGoogle = func(_ context.Context, token, aud string) (controller.GoogleIdentity, error) {
		if aud != config.GoogleClientID {
			t.Errorf("audience harus GOOGLE_CLIENT_ID: %q", aud)
		}
		if token != "valid" {
			return controller.GoogleIdentity{}, http.ErrNoCookie
		}
		return id, nil
	}
	if r := e.Do("POST", "/auth/google", map[string]string{"id_token": "palsu"}, ""); r.Code != 401 {
		t.Errorf("token ditolak harus 401, dapat %d", r.Code)
	}
	id.EmailVerified = false
	want(t, e.Do("POST", "/auth/google", map[string]string{"id_token": "valid"}, ""), 401, "email belum terverifikasi")
	id.EmailVerified = true

	r := e.Do("POST", "/auth/google", map[string]string{"id_token": "valid"}, "")
	want(t, r, 201, "akun baru lewat Google")
	if r.Str("redirect") != "/profile-complete/" {
		t.Errorf("tanpa afiliasi harus ke profil: %s", r.Body)
	}
	tok := r.Str("token")
	want(t, e.Do("GET", "/me", nil, tok), 200, "token Google sah")
	want(t, e.Do("POST", "/me/profile", map[string]string{"affiliation": "Universitas Google"}, tok), 200, "lengkapi profil")
	again := e.Do("POST", "/auth/google", map[string]string{"id_token": "valid"}, "")
	want(t, again, 200, "login berikutnya")
	if again.Str("redirect") != "/pending-approval/" {
		t.Errorf("redirect: %s", again.Body)
	}
	// Akun email+sandi yang sama ditautkan ke google_sub.
	mail2 := testutil.Email("tautan")
	_, uid2, _ := e.Register(mail2, "")
	id = controller.GoogleIdentity{Sub: "sub-2", Email: strings.ToUpper(mail2), Name: "X", EmailVerified: true}
	want(t, e.Do("POST", "/auth/google", map[string]string{"id_token": "valid"}, ""), 200, "tautkan akun")
	var u model.User
	_ = e.DB.Collection(model.CollUsers).FindOne(context.Background(), bson.M{"_id": uid2}).Decode(&u)
	if u.GoogleSub != "sub-2" {
		t.Errorf("google_sub harus tertaut: %q", u.GoogleSub)
	}
	want(t, e.Login(mail2, testutil.Password), 200, "login sandi tetap bisa setelah tertaut")
	// Akun nonaktif ditolak.
	_, _ = e.DB.Collection(model.CollUsers).UpdateOne(context.Background(), bson.M{"_id": uid2}, bson.M{"$set": bson.M{"is_active": false}})
	want(t, e.Do("POST", "/auth/google", map[string]string{"id_token": "valid"}, ""), 403, "akun nonaktif")
	// Akun hanya-Google tidak bisa login dengan kata sandi, dan pesannya sama
	// dengan kegagalan biasa (tidak membocorkan bahwa akunnya hanya-Google).
	g := e.Login(gEmail, "apa-saja-123")
	want(t, g, 401, "akun hanya-Google login dengan kata sandi")
	if g.Str("message") != "email atau kata sandi salah" {
		t.Errorf("pesan harus generik: %q", g.Str("message"))
	}
}

func TestMeDanProfil(t *testing.T) {
	e := testutil.Setup(t)
	tok, _, _ := e.Register(testutil.Email("m"), "")
	me := e.Do("GET", "/me", nil, tok)
	want(t, me, 200, "me")
	m := me.Map()
	if m["redirect"] != "/pending-approval/" || len(asList(m["enrollments"])) != 1 {
		t.Errorf("me: %s", me.Body)
	}
	if strings.Contains(string(me.Body), "password") {
		t.Error("me tidak boleh memuat hash")
	}
	want(t, e.Do("POST", "/me/profile", map[string]string{"name": "X"}, tok), 400, "nama pendek")
	want(t, e.Do("POST", "/me/profile", map[string]string{"affiliation": "A"}, tok), 400, "afiliasi pendek")
	pr := e.Do("POST", "/me/profile", map[string]string{"name": "Nama Baru", "affiliation": "Institut Baru"}, tok)
	want(t, pr, 200, "ubah profil")
	if asMap(pr.Map()["user"])["name"] != "Nama Baru" {
		t.Errorf("profil: %s", pr.Body)
	}
	want(t, e.Do("POST", "/logout", nil, ""), 200, "logout")
	want(t, e.Do("GET", "/logout", nil, ""), 200, "logout GET")
}

// ── Admin pertama ────────────────────────────────────────────

func TestSeedAdmin(t *testing.T) {
	e := testutil.Setup(t)
	email := testutil.Email("seed")

	if _, err := helper.SeedAdmin(email, "Admin Seed", "pendek", false); err == nil {
		t.Error("kata sandi pendek harus ditolak")
	}
	created, err := helper.SeedAdmin(strings.ToUpper(email), "Admin Seed", "kata-sandi-admin-1", false)
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	l := e.Login(email, "kata-sandi-admin-1")
	want(t, l, 200, "login admin hasil seed")
	if l.Str("redirect") == "" {
		t.Errorf("login admin hasil seed tanpa redirect: %s", l.Body)
	}
	tok := l.Str("token")
	want(t, e.Do("GET", "/admin/dashboard", nil, tok), 200, "admin hasil seed membuka dashboard")

	created, err = helper.SeedAdmin(email, "", "kata-sandi-admin-1", false)
	if err != nil || created {
		t.Errorf("sudah admin: seharusnya tanpa perubahan; created=%v err=%v", created, err)
	}

	// Peserta biasa: ditolak tanpa promote, dinaikkan dengan promote.
	pemail := testutil.Email("biasa")
	ptok, pid, _ := e.Register(pemail, "")
	if _, err := helper.SeedAdmin(pemail, "", "kata-sandi-admin-1", false); err != helper.ErrAdminExists {
		t.Errorf("tanpa promote harus ErrAdminExists: %v", err)
	}
	want(t, e.Do("GET", "/admin/dashboard", nil, ptok), 403, "belum admin")
	if _, err := helper.SeedAdmin(pemail, "", "kata-sandi-admin-1", true); err != nil {
		t.Fatal(err)
	}
	want(t, e.Do("GET", "/admin/dashboard", nil, ptok), 200, "setelah promote, token yang sama membuka admin")
	// Promote juga mengaktifkan kembali akun nonaktif.
	_, _ = e.DB.Collection(model.CollUsers).UpdateOne(context.Background(), bson.M{"_id": pid}, bson.M{"$set": bson.M{"is_active": false}})
	want(t, e.Do("GET", "/me", nil, ptok), 401, "nonaktif")
	if _, err := helper.SeedAdmin(pemail, "", "kata-sandi-admin-1", true); err != nil {
		t.Fatal(err)
	}
	want(t, e.Do("GET", "/me", nil, ptok), 200, "aktif lagi setelah promote")
}
