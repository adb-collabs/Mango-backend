package crl

import (
	"strings"
	"testing"
)

func instrumen(t *testing.T) *Instrumen {
	t.Helper()
	in, err := Get()
	if err != nil {
		t.Fatalf("instrumen: %v", err)
	}
	return in
}

// isiTRL mengisi semua indikator satu daftar pada tingkat tertentu dengan nilai v.
func isiTRL(in *Instrumen, cap map[string]int, daftar string, v int, tingkat ...int) {
	for _, n := range tingkat {
		t := in.TRL[n-1]
		b := t.Umum
		if daftar == "padanan" {
			b = t.Padanan
		}
		for _, x := range b {
			cap[x.Kode] = v
		}
	}
}

// isiIRL mengisi semua indikator satu daftar IRL pada tingkat tertentu dengan nilai v.
func isiIRL(in *Instrumen, cap map[string]int, daftar string, v int, tingkat ...int) {
	for _, n := range tingkat {
		r := in.IRL[n-1]
		b := r.Umum
		if daftar == "padanan" {
			b = r.Padanan
		}
		for _, x := range b {
			cap[x.Kode] = v
		}
	}
}

func TestInstrumen(t *testing.T) {
	in := instrumen(t)
	if len(in.TRL) != 9 || len(in.IRL) != 9 || len(in.Gate) != 5 || len(in.Zona) != 3 {
		t.Fatalf("struktur instrumen: trl=%d irl=%d gate=%d zona=%d", len(in.TRL), len(in.IRL), len(in.Gate), len(in.Zona))
	}
	cekPilihan := func(nama string, bs []Butir) {
		for _, b := range bs {
			if len(b.Pilihan) < 4 || b.Pilihan[0].Capaian != 0 {
				t.Fatalf("%s %s: pilihan %v", nama, b.Kode, b.Pilihan)
			}
			ada80 := false
			for i, p := range b.Pilihan {
				ada80 = ada80 || p.Capaian == in.Ambang
				if i > 0 && p.Capaian <= b.Pilihan[i-1].Capaian {
					t.Fatalf("%s %s: capaian pilihan tidak naik", nama, b.Kode)
				}
			}
			if !ada80 {
				t.Fatalf("%s %s: tidak ada pilihan %d persen", nama, b.Kode, in.Ambang)
			}
		}
	}
	for i, x := range in.TRL {
		if x.Tingkat != i+1 || len(x.Umum) == 0 || len(x.Padanan) == 0 {
			t.Fatalf("TRL %d tidak lengkap", i+1)
		}
		cekPilihan("TRL", x.Umum)
		cekPilihan("TRL", x.Padanan)
	}
	for i, x := range in.IRL {
		if x.Tingkat != i+1 || len(x.Umum) == 0 || len(x.Padanan) == 0 {
			t.Fatalf("IRL %d tidak lengkap", i+1)
		}
		cekPilihan("IRL", x.Umum)
		cekPilihan("IRL", x.Padanan)
	}
	syarat := [][2]int{{3, 2}, {4, 3}, {6, 5}, {7, 6}, {9, 8}}
	for i, g := range in.Gate {
		if g.No != i+1 || g.TRL != syarat[i][0] || g.IRL != syarat[i][1] {
			t.Fatalf("gate %d: %+v", i+1, g)
		}
	}
}

func TestHitung(t *testing.T) {
	in := instrumen(t)
	kasus := []struct {
		nama          string
		isi           func(cap map[string]int, dok map[string]bool)
		trl, irl, crl int
	}{
		{"kosong", func(map[string]int, map[string]bool) {}, 0, 0, 0},
		{"teknologi TRL 1-4, IRL 1-3, dokumen gate 1-2", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "umum", 100, 1, 2, 3, 4)
			isiIRL(in, c, "umum", 100, 1, 2, 3)
			d["dok.g1.konsep"], d["dok.g2.mbd"], d["dok.g2.paten"] = true, true, true
		}, 4, 3, 2},
		{"padanan TRL 1-3, IRL 1-2, dokumen gate 1 jalur padanan", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "padanan", 100, 1, 2, 3)
			isiIRL(in, c, "padanan", 100, 1, 2)
			d["dok.g1.konsep_layanan"] = true
		}, 3, 2, 1},
		{"padanan TRL 1-4, IRL 1-3, dokumen gate 1-2 jalur padanan", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "padanan", 100, 1, 2, 3, 4)
			isiIRL(in, c, "padanan", 100, 1, 2, 3)
			d["dok.g1.konsep_layanan"], d["dok.g2.rancangan_layanan"], d["dok.g2.hak_cipta"] = true, true, true
		}, 4, 3, 2},
		{"dokumen gate 2 campuran dua jalur tidak lengkap", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "umum", 100, 1, 2, 3, 4)
			isiIRL(in, c, "umum", 100, 1, 2, 3)
			d["dok.g1.konsep"], d["dok.g2.mbd"], d["dok.g2.hak_cipta"] = true, true, true
		}, 4, 3, 1},
		{"TRL 3 di bawah ambang", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "umum", 80, 1, 2)
			isiTRL(in, c, "umum", 60, 3)
			isiIRL(in, c, "umum", 100, 1, 2, 3)
			d["dok.g1.konsep"] = true
		}, 2, 3, 0},
		{"syarat TRL dan IRL terpenuhi tetapi dokumen gate 1 belum ada", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "umum", 100, 1, 2, 3)
			isiIRL(in, c, "umum", 100, 1, 2)
		}, 3, 2, 0},
		{"gate 3 lolos tanpa gate 2 tidak dihitung", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "umum", 100, 1, 2, 3, 4, 5, 6)
			isiIRL(in, c, "umum", 100, 1, 2, 3, 4, 5)
			d["dok.g1.konsep"], d["dok.g3.uji_umkm"], d["dok.g3.sertifikasi"] = true, true, true
		}, 6, 5, 1},
		{"semua penuh, gate 5 cukup satu dokumen", func(c map[string]int, d map[string]bool) {
			isiTRL(in, c, "umum", 100, 1, 2, 3, 4, 5, 6, 7, 8, 9)
			isiIRL(in, c, "umum", 100, 1, 2, 3, 4, 5, 6, 7, 8, 9)
			for _, k := range []string{"dok.g1.konsep", "dok.g2.mbd", "dok.g2.paten", "dok.g3.uji_umkm", "dok.g3.sertifikasi", "dok.g4.valuasi", "dok.g4.bmc", "dok.g5.lisensi"} {
				d[k] = true
			}
		}, 9, 9, 5},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			cap, dok := map[string]int{}, map[string]bool{}
			k.isi(cap, dok)
			h := Hitung(in, Isian{Capaian: cap, Dokumen: dok})
			if h.TRL != k.trl || h.IRL != k.irl || h.CRL != k.crl {
				t.Fatalf("TRL %d IRL %d CRL %d, mau TRL %d IRL %d CRL %d", h.TRL, h.IRL, h.CRL, k.trl, k.irl, k.crl)
			}
			if (h.CRL < 5) != (h.Kekurangan != nil) {
				t.Fatalf("kekurangan tidak sesuai CRL %d", h.CRL)
			}
		})
	}
}

// Aturan TKT-Meter: tingkat 4 ke atas memerlukan dua tingkat di bawahnya, bukan seluruh tingkat di bawahnya.
func TestAturanTKTMeter(t *testing.T) {
	in := instrumen(t)
	cap := map[string]int{}
	isiTRL(in, cap, "umum", 100, 2, 3, 4) // tingkat 1 kosong
	h := Hitung(in, Isian{Capaian: cap, Dokumen: map[string]bool{}})
	if h.TRL != 4 || h.TRLTercapai[1] || h.TRLTercapai[2] || !h.TRLTercapai[3] || !h.TRLTercapai[4] {
		t.Fatalf("tercapai %v, TRL %d", h.TRLTercapai, h.TRL)
	}
}

// Rata-rata memakai daftar yang lebih tinggi; indikator kosong di daftar yang dipakai bernilai 0.
func TestRataDaftar(t *testing.T) {
	in := instrumen(t)
	cap := map[string]int{}
	t1 := in.TRL[0]
	cap[t1.Umum[0].Kode] = 100 // 1 dari 3 indikator umum
	for _, b := range t1.Padanan {
		cap[b.Kode] = 80
	}
	h := Hitung(in, Isian{Capaian: cap, Dokumen: map[string]bool{}})
	if h.RataTRL[1] != 80 || h.DaftarTRL[1] != "padanan" || !h.TRLTercapai[1] {
		t.Fatalf("rata %v daftar %s", h.RataTRL[1], h.DaftarTRL[1])
	}
}

func TestKekurangan(t *testing.T) {
	in := instrumen(t)
	cap := map[string]int{}
	isiTRL(in, cap, "umum", 100, 1, 2)
	isiTRL(in, cap, "umum", 40, 3)
	isiIRL(in, cap, "umum", 100, 1)
	h := Hitung(in, Isian{Capaian: cap, Dokumen: map[string]bool{}})
	k := h.Kekurangan
	if h.CRL != 0 || k == nil || k.Gate != 1 {
		t.Fatalf("CRL %d kekurangan %+v", h.CRL, k)
	}
	if len(k.TRLBelum) != 1 || k.TRLBelum[0] != 3 || len(k.IRLBelum) != 1 || k.IRLBelum[0] != 2 {
		t.Fatalf("belum TRL %v IRL %v", k.TRLBelum, k.IRLBelum)
	}
	if len(k.IndikatorRendah) != len(in.TRL[2].Umum)+len(in.IRL[1].Umum) || k.JalurDokumen != "umum" ||
		len(k.DokumenBelum) != 1 || k.DokumenBelum[0] != "dok.g1.konsep" {
		t.Fatalf("indikator %v jalur %s dokumen %v", k.IndikatorRendah, k.JalurDokumen, k.DokumenBelum)
	}
}

// Pusat Riset yang mengisi daftar padanan mendapat kekurangan dokumen dari jalur padanan.
func TestKekuranganJalurPadanan(t *testing.T) {
	in := instrumen(t)
	cap, dok := map[string]int{}, map[string]bool{"dok.g1.konsep_layanan": true, "dok.g2.hak_cipta": true}
	isiTRL(in, cap, "padanan", 100, 1, 2, 3, 4)
	isiIRL(in, cap, "padanan", 100, 1, 2, 3)
	h := Hitung(in, Isian{Capaian: cap, Dokumen: dok})
	k := h.Kekurangan
	if h.CRL != 1 || k == nil || k.Gate != 2 || k.JalurDokumen != "padanan" ||
		len(k.DokumenBelum) != 1 || k.DokumenBelum[0] != "dok.g2.rancangan_layanan" {
		t.Fatalf("CRL %d kekurangan %+v", h.CRL, k)
	}
	if h.DaftarIRL[3] != "padanan" {
		t.Fatalf("daftar IRL 3 %s", h.DaftarIRL[3])
	}
}

func TestValidasiDanPeriksa(t *testing.T) {
	in := instrumen(t)
	f := &Formulir{Capaian: map[string]int{"trl.1.u1": 50}}
	if err := in.Validasi(f); err == nil {
		t.Fatal("capaian 50 seharusnya ditolak")
	}
	f = &Formulir{Capaian: map[string]int{"trl.99.u1": 20}}
	if err := in.Validasi(f); err == nil {
		t.Fatal("kode tak dikenal seharusnya ditolak")
	}
	// 7.S2 (padanan) hanya punya pilihan 0, 40, 60, 80, dan 100
	f = &Formulir{Capaian: map[string]int{"trl.7.s2": 20}}
	if err := in.Validasi(f); err == nil {
		t.Fatal("capaian di luar pilihan indikator seharusnya ditolak")
	}
	f = &Formulir{Bukti: map[string]string{"irl.1.u1": "https://contoh.id/a"}}
	if err := in.Validasi(f); err == nil {
		t.Fatal("bukti per indikator IRL seharusnya ditolak (bukti per tingkat)")
	}
	f = &Formulir{Capaian: map[string]int{"trl.1.u1": 20, "irl.1.u1": 100}, Dokumen: map[string]string{"dok.g1.konsep": DokAda},
		Bukti: map[string]string{"trl.1": "https://contoh.id/a", "irl.1": "bukan url"}}
	f.Bersihkan()
	if err := in.Validasi(f); err != nil {
		t.Fatalf("validasi: %v", err)
	}
	masalah := in.Periksa(f)
	ingin := map[string]bool{"Tautan bukti irl.1 bukan URL yang sah (harus diawali http:// atau https://)": false}
	for _, m := range masalah {
		if _, ok := ingin[m]; ok {
			ingin[m] = true
		}
	}
	for m, ada := range ingin {
		if !ada {
			t.Fatalf("pesan tidak muncul: %q dalam %v", m, masalah)
		}
	}
	// Bukti opsional: bukti yang kosong tidak menahan pengiriman.
	if len(masalah) != len(in.Profil)+1 {
		t.Fatalf("jumlah masalah %d, mau %d: %v", len(masalah), len(in.Profil)+1, masalah)
	}
}

func TestInstrumenVersi2(t *testing.T) {
	in := instrumen(t)
	if in.ProfilInovasi == nil {
		t.Fatal("instrumen tanpa profil kesiapan inovasi")
	}
	if len(in.ProfilInovasi.Dimensi) != 5 {
		t.Fatalf("dimensi profil %d", len(in.ProfilInovasi.Dimensi))
	}
	for _, d := range in.ProfilInovasi.Dimensi {
		if len(d.Pilihan) != 9 || d.Pilihan[0].Capaian != 1 || d.Pilihan[8].Capaian != 9 {
			t.Fatalf("dimensi %s: pilihan %v", d.Kode, d.Pilihan)
		}
	}
	for _, x := range in.TRL {
		if len(x.Umum) != 4 || x.Umum[0].Bukti == "" {
			t.Fatalf("TRL %d: %d indikator umum, contoh bukti %q", x.Tingkat, len(x.Umum), x.Umum[0].Bukti)
		}
	}
}

func TestProfilInovasi(t *testing.T) {
	in := instrumen(t)
	d := in.ProfilInovasi.Dimensi
	h := Hitung(in, Isian{Capaian: map[string]int{d[0].Kode: 6, d[2].Kode: 3}, Dokumen: map[string]bool{}})
	p := h.Profil
	if p == nil || p.Terisi != 2 || p.TitikLemah != d[2].Kode || p.Rata != 4.5 || p.Tingkat[d[1].Kode] != 0 {
		t.Fatalf("profil %+v", p)
	}
	if h.CRL != 0 {
		t.Fatalf("profil tidak boleh mengubah CRL: %d", h.CRL)
	}
	if err := in.Validasi(&Formulir{Capaian: map[string]int{d[0].Kode: 10}}); err == nil {
		t.Fatal("tingkat profil 10 seharusnya ditolak")
	}
	if err := in.Validasi(&Formulir{Bukti: map[string]string{d[0].Kode: "https://contoh.id/a"}}); err != nil {
		t.Fatalf("bukti profil seharusnya sah: %v", err)
	}
	if err := in.Validasi(&Formulir{Capaian: map[string]int{"kat.teknologi.1": 100}}); err == nil {
		t.Fatal("kode Katsinov tidak lagi dikenal dan seharusnya ditolak")
	}
}

func TestProfilJalur(t *testing.T) {
	in := instrumen(t)
	var jalur *Profil
	for i := range in.Profil {
		if in.Profil[i].Kode == "jalur" {
			jalur = &in.Profil[i]
		}
	}
	if jalur == nil || len(jalur.Pilihan) != 3 {
		t.Fatalf("butir profil jalur dengan tiga pilihan tidak ada: %+v", jalur)
	}
	for _, v := range []string{"umum", "padanan", "keduanya"} {
		if err := in.Validasi(&Formulir{Profil: map[string]string{"jalur": v}}); err != nil {
			t.Fatalf("jalur %q seharusnya sah: %v", v, err)
		}
	}
	if err := in.Validasi(&Formulir{Profil: map[string]string{"jalur": "soshum"}}); err == nil {
		t.Fatal("jalur di luar pilihan seharusnya ditolak")
	}
	if err := in.Validasi(&Formulir{Profil: map[string]string{"kepakaran": "bebas"}}); err != nil {
		t.Fatalf("butir profil teks bebas seharusnya sah: %v", err)
	}
}

func TestProfilDaftar(t *testing.T) {
	in := instrumen(t)
	program := map[string]string{"nama": "Pendampingan UMKM", "sumber": "Hibah internal", "mulai": "2025", "selesai": "2026"}
	sah := &Formulir{Daftar: map[string]DaftarProfil{"program": {Baris: []map[string]string{program}}, "mitra_luar": {BelumAda: true}}}
	if err := in.Validasi(sah); err != nil {
		t.Fatalf("daftar sah ditolak: %v", err)
	}
	salah := map[string]*Formulir{
		"kolom tidak dikenal": {Daftar: map[string]DaftarProfil{"program": {Baris: []map[string]string{{"anggaran": "1"}}}}},
		"pilihan di luar":     {Daftar: map[string]DaftarProfil{"produk": {Baris: []map[string]string{{"jenis": "Jasa"}}}}},
		"tahun bukan angka":   {Daftar: map[string]DaftarProfil{"program": {Baris: []map[string]string{{"mulai": "20a5"}}}}},
		"butir bukan daftar":  {Daftar: map[string]DaftarProfil{"kepakaran": {BelumAda: true}}},
		"daftar sebagai teks": {Profil: map[string]string{"program": "Pendampingan UMKM"}},
	}
	for nama, f := range salah {
		if err := in.Validasi(f); err == nil {
			t.Errorf("%s seharusnya ditolak", nama)
		}
	}

	f := &Formulir{Daftar: map[string]DaftarProfil{
		"program":     {Baris: []map[string]string{program, {"nama": "Program kedua"}, {"nama": "  "}}},
		"mitra_luar":  {BelumAda: true, Baris: []map[string]string{{"nama": "dibuang"}}},
		"poksi_mitra": {Baris: []map[string]string{}},
	}}
	f.Bersihkan()
	if n := len(f.Daftar["program"].Baris); n != 2 {
		t.Fatalf("baris kosong harus dibuang: %d baris", n)
	}
	if len(f.Daftar["mitra_luar"].Baris) != 0 {
		t.Fatal("centang Belum ada harus mengosongkan baris")
	}
	if _, ada := f.Daftar["poksi_mitra"]; ada {
		t.Fatal("daftar tanpa baris dan tanpa centang harus dibuang")
	}
	masalah := strings.Join(in.Periksa(f), "\n")
	for _, m := range []string{
		"Profil: Program yang sedang berjalan baris 2 belum lengkap (Sumber dana kosong)",
		"Profil: Produk atau layanan yang sudah ada belum diisi (tambahkan minimal satu baris atau centang Belum ada)",
	} {
		if !strings.Contains(masalah, m) {
			t.Errorf("pesan tidak muncul: %q dalam\n%s", m, masalah)
		}
	}
	if strings.Contains(masalah, "Mitra luar") || strings.Contains(masalah, "baris 1 belum lengkap") {
		t.Errorf("mitra Belum ada dan baris lengkap tidak boleh dilaporkan:\n%s", masalah)
	}
}

func TestBuktiBelumAda(t *testing.T) {
	in := instrumen(t)
	f := &Formulir{
		Capaian: map[string]int{"trl.1.u1": 80, "trl.2.u1": 0, "irl.1.u1": 100, in.ProfilInovasi.Dimensi[0].Kode: 3},
		Dokumen: map[string]string{"dok.g1.konsep": DokAda, "dok.g2.mbd": DokBelum},
		Jawaban: map[string]string{"H1": "Riset pemetaan kebutuhan UMKM", "H2": "Belum ada.", "T1": "belum ada kegiatan", "H4": "Butuh mitra uji"},
		Bukti:   map[string]string{"irl.1": "https://contoh.id/irl-1"},
	}
	got := strings.Join(in.BuktiBelumAda(f), ",")
	want := "H1,dok.g1.konsep," + in.ProfilInovasi.Dimensi[0].Kode + ",trl.1"
	if got != want {
		t.Fatalf("bukti belum ada = %q, mau %q", got, want)
	}
}
