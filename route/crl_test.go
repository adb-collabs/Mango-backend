package route_test

import (
	"fmt"
	"strings"
	"testing"

	"crlpoksi.local/gocroot/testutil"
)

// formulirTRL4 menyusun isian yang menghasilkan TRL 4 dan IRL 3 dari instrumen yang dilayani API.
func formulirTRL4(t *testing.T, e *testutil.Env, denganBukti bool) map[string]any {
	t.Helper()
	r := e.Do("GET", "/instrumen", nil, "")
	want(t, r, 200, "instrumen publik")
	ins := asMap(r.Map()["instrumen"])
	profil, capaian, bukti := map[string]any{}, map[string]any{}, map[string]any{}
	daftar := map[string]any{}
	for _, p := range asList(ins["profil"]) {
		m := asMap(p)
		if len(asList(m["kolom"])) > 0 {
			daftar[m["kode"].(string)] = map[string]any{"belum_ada": true} // butir baris berulang
			continue
		}
		if pil := asList(m["pilihan"]); len(pil) > 0 {
			profil[m["kode"].(string)] = asMap(pil[0])["nilai"] // butir berpilihan (jalur) memakai nilai pilihan pertama
			continue
		}
		profil[m["kode"].(string)] = "isi " + m["label"].(string)
	}
	for _, x := range asList(ins["trl"]) {
		tk := asMap(x)
		n := int(tk["tingkat"].(float64))
		if n > 4 {
			continue
		}
		for _, b := range asList(tk["umum"]) {
			capaian[asMap(b)["kode"].(string)] = 100
		}
		bukti[fmt.Sprintf("trl.%d", n)] = fmt.Sprintf("https://contoh.id/trl-%d", n)
	}
	for _, x := range asList(ins["irl"]) {
		ir := asMap(x)
		n := int(ir["tingkat"].(float64))
		if n > 3 {
			continue
		}
		for _, b := range asList(ir["umum"]) {
			capaian[asMap(b)["kode"].(string)] = 100
		}
		bukti[fmt.Sprintf("irl.%d", n)] = fmt.Sprintf("https://contoh.id/irl-%d", n)
	}
	if !denganBukti {
		bukti = map[string]any{}
	}
	return map[string]any{"profil": profil, "daftar": daftar, "capaian": capaian, "bukti": bukti}
}

func TestAlurFormulirCRL(t *testing.T) {
	e := testutil.Setup(t)
	admin, _ := e.MakeAdmin()
	poksiA, poksiB := e.MakePoksi(admin), e.MakePoksi(admin)
	tokA, _, r := e.Register(testutil.Email("a"), createCode(e, admin, map[string]any{"poksi_id": poksiA}))
	want(t, r, 201, "daftar poksi A")
	tokB, _, r := e.Register(testutil.Email("b"), createCode(e, admin, map[string]any{"poksi_id": poksiB}))
	want(t, r, 201, "daftar poksi B")

	a := e.Do("GET", "/asesmen/saya", nil, tokA)
	want(t, a, 200, "asesmen A")
	asA := asMap(a.Map()["asesmen"])
	if asA["status"] != "draf" || asA["poksi_id"] != poksiA {
		t.Fatalf("asesmen baru harus draf milik poksi A: %s", a.Body)
	}
	b := e.Do("GET", "/asesmen/saya", nil, tokB)
	want(t, b, 200, "asesmen B")
	if asMap(b.Map()["asesmen"])["id"] == asA["id"] {
		t.Fatal("poksi B tidak boleh memakai asesmen poksi A")
	}

	want(t, e.Do("PUT", "/asesmen/saya", map[string]any{"capaian": map[string]any{"trl.1.u1": 50}}, tokA), 400, "capaian di luar pilihan")
	want(t, e.Do("PUT", "/asesmen/saya", map[string]any{"capaian": map[string]any{"trl.99.u1": 20}}, tokA), 400, "kode indikator asing")
	want(t, e.Do("PUT", "/asesmen/saya", map[string]any{"bukti": map[string]any{"H1": "https://contoh.id/h1"}}, tokA), 400, "kunci bukti Versi 2")

	// Bukti opsional: kirim tanpa bukti diterima, dan bukti yang kosong ditandai di hasil.
	want(t, e.Do("PUT", "/asesmen/saya", formulirTRL4(t, e, false), tokA), 200, "simpan draf tanpa bukti")
	k := e.Do("POST", "/asesmen/saya/kirim", nil, tokA)
	want(t, k, 200, "kirim tanpa bukti diterima")
	kosong := fmt.Sprint(asList(asMap(asMap(k.Map()["asesmen"])["hasil"])["bukti_belum_ada"]))
	for _, kunci := range []string{"trl.1", "trl.4", "irl.3"} {
		if !strings.Contains(kosong, kunci) {
			t.Errorf("bukti_belum_ada harus memuat %s: %s", kunci, kosong)
		}
	}

	want(t, e.Do("PUT", "/asesmen/saya", formulirTRL4(t, e, true), tokA), 200, "simpan draf lengkap")
	k = e.Do("POST", "/asesmen/saya/kirim", nil, tokA)
	want(t, k, 200, "kirim lengkap")
	asA = asMap(k.Map()["asesmen"])
	h := asMap(asA["hasil"])
	if asA["status"] != "terkirim" || h["trl"] != float64(4) || h["irl"] != float64(3) || h["crl"] != nil || asA["penetapan"] != nil {
		t.Fatalf("hasil hitung: TRL 4 dan IRL 3 self-declare tanpa CRL: %s", k.Body)
	}

	rk := e.Do("GET", "/admin/crl", nil, admin)
	want(t, rk, 200, "rekap")
	status := map[string]string{}
	for _, x := range asList(rk.Map()["rekap"]) {
		row := asMap(x)
		status[asMap(row["poksi"])["id"].(string)] = row["status"].(string)
		if asMap(row["poksi"])["id"] == poksiA && asMap(row["hasil"])["trl"] != float64(4) {
			t.Errorf("rekap poksi A: %v", row)
		}
	}
	if status[poksiA] != "terkirim" || status[poksiB] != "draf" {
		t.Errorf("status rekap: %v", status)
	}

	idA, idB := asA["id"].(string), asMap(b.Map()["asesmen"])["id"].(string)
	// Penetapan ACC: TRL dan IRL terverifikasi, pertimbangan dimensi, dan satu tingkat CRL.
	tetap := func(trl, irl, crl any, dimensi map[string]any) map[string]any {
		return map[string]any{"trl": trl, "irl": irl, "crl": crl, "catatan": "Bukti TRL 4 belum menunjukkan uji laboratorium", "dimensi": dimensi}
	}
	dim := map[string]any{"modalitas": "Rekam jejak hibah tiga tahun", "kesediaan": "Bersedia berbagi alat uji", "afektivitas": "  "}
	want(t, e.Do("PUT", "/admin/crl/"+idB+"/penetapan", tetap(3, 2, 1, nil), admin), 409, "penetapan untuk draf ditolak")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/penetapan", tetap(10, 2, 1, nil), admin), 400, "TRL di luar 0-9")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/penetapan", tetap(3, 2, nil, nil), admin), 400, "tingkat CRL wajib")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/penetapan", tetap(3, 2, 6, nil), admin), 400, "tingkat CRL di luar 0-5")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/penetapan", tetap(3, 2, 1, map[string]any{"katsinov": "x"}), admin), 400, "dimensi asing")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/penetapan", tetap(3, 2, 1, dim), tokA), 403, "Pusat Riset tidak bisa menetapkan")
	pt := e.Do("PUT", "/admin/crl/"+idA+"/penetapan", tetap(3, 2, 1, dim), admin)
	want(t, pt, 200, "penetapan")
	tersimpan := asMap(e.Do("GET", "/admin/crl/"+idA, nil, admin).Map()["asesmen"])["dikirim_at"] // presisi milidetik MongoDB
	if p := asMap(pt.Map()["penetapan"]); p["kode_crl"] != "CRL 1" || p["dasar_dikirim_at"] != tersimpan || len(asMap(p["dimensi"])) != 2 {
		t.Errorf("penetapan: %v", p)
	}
	if p := asMap(asMap(e.Do("GET", "/asesmen/saya", nil, tokA).Map()["asesmen"])["penetapan"]); p["trl"] != float64(3) || p["irl"] != float64(2) ||
		p["kode_crl"] != "CRL 1" || p["catatan"] == "" || p["dimensi"] != nil {
		t.Errorf("Pusat Riset melihat TRL, IRL, catatan, dan CRL tanpa pertimbangan dimensi: %v", p)
	}
	if p := asMap(asMap(e.Do("GET", "/admin/crl/"+idA, nil, admin).Map()["asesmen"])["penetapan"]); asMap(p["dimensi"])["kesediaan"] != "Bersedia berbagi alat uji" {
		t.Errorf("panel ACC melihat pertimbangan dimensi: %v", p)
	}

	want(t, e.Do("PUT", "/admin/crl/"+idB+"/masukan", map[string]any{"kekuatan": "x"}, admin), 409, "masukan untuk draf ditolak")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/masukan", map[string]any{"kematangan": "Hebat"}, admin), 400, "kematangan asing")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/masukan", map[string]any{"kekuatan": "dasar riset kokoh", "kematangan": "Berkembang"}, admin), 200, "masukan")
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/masukan", map[string]any{"kekuatan": "x"}, tokA), 403, "poksi tidak bisa menulis masukan")
	if m := asMap(asMap(e.Do("GET", "/asesmen/saya", nil, tokA).Map()["asesmen"])["masukan"]); m["kekuatan"] != "dasar riset kokoh" || m["kematangan"] != "Berkembang" {
		t.Errorf("poksi harus melihat masukan: %v", m)
	}
	want(t, e.Do("GET", "/admin/crl/"+idA, nil, admin), 200, "detail")
	want(t, e.Do("GET", "/admin/crl/hantu", nil, admin), 404, "detail asing")

	csv := e.Do("GET", "/admin/crl.csv", nil, admin)
	want(t, csv, 200, "rekap CSV")
	if !strings.Contains(string(csv.Body), "TRL terverifikasi") || !strings.Contains(string(csv.Body), "CRL 1") || !strings.Contains(csv.Header.Get("Content-Disposition"), "rekap-crl-pusat-riset.csv") {
		t.Errorf("CSV: %s", csv.Body)
	}

	// Menyunting setelah kirim mengembalikan status draf; hasil dan penetapan lama tetap tersimpan, dan penetapan
	// baru ditolak sampai formulir dikirim ulang.
	want(t, e.Do("PUT", "/asesmen/saya", formulirTRL4(t, e, true), tokA), 200, "sunting setelah kirim")
	if as := asMap(e.Do("GET", "/asesmen/saya", nil, tokA).Map()["asesmen"]); as["status"] != "draf" || asMap(as["hasil"])["trl"] != float64(4) ||
		asMap(as["penetapan"])["kode_crl"] != "CRL 1" {
		t.Errorf("setelah sunting: %v", as)
	}
	want(t, e.Do("PUT", "/admin/crl/"+idA+"/penetapan", tetap(4, 3, 2, nil), admin), 409, "penetapan saat draf ditolak")

	d := e.Do("GET", "/admin/dashboard", nil, admin)
	want(t, d, 200, "dashboard")
	if asMap(d.Map()["asesmen"])["draf"] != float64(2) || d.Map()["poksi"] != float64(2) {
		t.Errorf("dashboard: %s", d.Body)
	}
}
