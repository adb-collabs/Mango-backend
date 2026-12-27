package crl

import (
	"fmt"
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
	if len(in.TRL) != 9 || len(in.IRL) != 9 || len(in.Dimensi) != 4 || len(in.CRL) != 6 {
		t.Fatalf("struktur instrumen: trl=%d irl=%d dimensi=%d crl=%d", len(in.TRL), len(in.IRL), len(in.Dimensi), len(in.CRL))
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
	acuan := []string{"Di bawah syarat Gate 1", "TRL ≥ 3, IRL ≥ 2", "TRL ≥ 4, IRL ≥ 3", "TRL ≥ 6, IRL ≥ 5", "TRL ≥ 7, IRL ≥ 6", "TRL ≥ 9, IRL ≥ 8"}
	for i, c := range in.CRL {
		if c.Tingkat != i || c.Kode != fmt.Sprintf("CRL %d", i) || c.Acuan != acuan[i] {
			t.Fatalf("tingkat CRL %d: %+v", i, c)
		}
	}
	for _, d := range in.Dimensi {
		if d.Kode == "" || d.Nama == "" || d.Arti == "" || d.Sumber == "" {
			t.Fatalf("dimensi tidak lengkap: %+v", d)
		}
	}
}

func TestHitung(t *testing.T) {
	in := instrumen(t)
	kasus := []struct {
		nama     string
		isi      func(cap map[string]int)
		trl, irl int
	}{
		{"kosong", func(map[string]int) {}, 0, 0},
		{"teknologi TRL 1-4, IRL 1-3", func(c map[string]int) {
			isiTRL(in, c, "umum", 100, 1, 2, 3, 4)
			isiIRL(in, c, "umum", 100, 1, 2, 3)
		}, 4, 3},
		{"padanan TRL 1-3, IRL 1-2", func(c map[string]int) {
			isiTRL(in, c, "padanan", 100, 1, 2, 3)
			isiIRL(in, c, "padanan", 100, 1, 2)
		}, 3, 2},
		{"TRL 3 di bawah ambang", func(c map[string]int) {
			isiTRL(in, c, "umum", 80, 1, 2)
			isiTRL(in, c, "umum", 60, 3)
			isiIRL(in, c, "umum", 100, 1, 2, 3)
		}, 2, 3},
		{"semua penuh", func(c map[string]int) {
			isiTRL(in, c, "umum", 100, 1, 2, 3, 4, 5, 6, 7, 8, 9)
			isiIRL(in, c, "umum", 100, 1, 2, 3, 4, 5, 6, 7, 8, 9)
		}, 9, 9},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			cap := map[string]int{}
			k.isi(cap)
			h := Hitung(in, Isian{Capaian: cap})
			if h.TRL != k.trl || h.IRL != k.irl || h.VersiAturan != in.VersiAturan {
				t.Fatalf("TRL %d IRL %d versi %q, mau TRL %d IRL %d", h.TRL, h.IRL, h.VersiAturan, k.trl, k.irl)
			}
		})
	}
}

// Aturan TKT-Meter: tingkat 4 ke atas memerlukan dua tingkat di bawahnya, bukan seluruh tingkat di bawahnya.
func TestAturanTKTMeter(t *testing.T) {
	in := instrumen(t)
	cap := map[string]int{}
	isiTRL(in, cap, "umum", 100, 2, 3, 4) // tingkat 1 kosong
	h := Hitung(in, Isian{Capaian: cap})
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
	h := Hitung(in, Isian{Capaian: cap})
	if h.RataTRL[1] != 80 || h.DaftarTRL[1] != "padanan" || !h.TRLTercapai[1] {
		t.Fatalf("rata %v daftar %s", h.RataTRL[1], h.DaftarTRL[1])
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
	f = &Formulir{Bukti: map[string]string{"H1": "https://contoh.id/a"}}
	if err := in.Validasi(f); err == nil {
		t.Fatal("kunci bukti pertanyaan Versi 2 seharusnya ditolak")
	}
	f = &Formulir{Capaian: map[string]int{"pin.1": 3}}
	if err := in.Validasi(f); err == nil {
		t.Fatal("dimensi profil inovasi Versi 2 seharusnya ditolak")
	}
	f = &Formulir{Capaian: map[string]int{"trl.1.u1": 20, "irl.1.u1": 100},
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

func TestInstrumenVersi3(t *testing.T) {
	in := instrumen(t)
	for _, x := range in.TRL {
		if len(x.Umum) != 4 || x.Umum[0].Bukti == "" {
			t.Fatalf("TRL %d: %d indikator umum, contoh bukti %q", x.Tingkat, len(x.Umum), x.Umum[0].Bukti)
		}
	}
	kelompok := map[string][]string{}
	for _, p := range in.Profil {
		kelompok[p.Kelompok] = append(kelompok[p.Kelompok], p.Kode)
	}
	id, mo := strings.Join(kelompok["identitas"], ","), strings.Join(kelompok["modalitas"], ",")
	if id != "nama_poksi,ketua,kontak,pengisi,s2,s3,kepakaran,jalur,unggulan" ||
		mo != "program,produk,mitra_luar,poksi_mitra,prototipe,komersialisasi" || len(kelompok) != 2 {
		t.Fatalf("kelompok profil: identitas %q, modalitas %q, %d kelompok", id, mo, len(kelompok))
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
	fasilitas := map[string]string{"nama": "Bengkel CNC", "pengelola": "Laboratorium Manufaktur", "akses": "Bersama di institusi", "dukungan": "Rangka mesin"}
	potensi := map[string]string{"nama": "Aplikasi kasir UMKM", "pasar": "UMKM kuliner", "bentuk": "Lisensi", "kemampuan": "Tim pengembang"}
	sah := &Formulir{Daftar: map[string]DaftarProfil{"program": {Baris: []map[string]string{program}}, "mitra_luar": {BelumAda: true},
		"prototipe": {Baris: []map[string]string{fasilitas}}, "komersialisasi": {Baris: []map[string]string{potensi}}}}
	if err := in.Validasi(sah); err != nil {
		t.Fatalf("daftar sah ditolak: %v", err)
	}
	salah := map[string]*Formulir{
		"kolom tidak dikenal": {Daftar: map[string]DaftarProfil{"program": {Baris: []map[string]string{{"anggaran": "1"}}}}},
		"pilihan di luar":     {Daftar: map[string]DaftarProfil{"produk": {Baris: []map[string]string{{"jenis": "Jasa"}}}}},
		"tahun bukan angka":   {Daftar: map[string]DaftarProfil{"program": {Baris: []map[string]string{{"mulai": "20a5"}}}}},
		"butir bukan daftar":  {Daftar: map[string]DaftarProfil{"kepakaran": {BelumAda: true}}},
		"cara akses di luar":  {Daftar: map[string]DaftarProfil{"prototipe": {Baris: []map[string]string{{"akses": "Pinjam"}}}}},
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
		Capaian: map[string]int{"trl.1.u1": 80, "trl.1.u2": 20, "trl.2.u1": 0, "irl.1.u1": 100, "irl.3.s1": 40},
		Bukti:   map[string]string{"irl.1": "https://contoh.id/irl-1"},
	}
	if got, want := strings.Join(in.BuktiBelumAda(f), ","), "irl.3,trl.1"; got != want {
		t.Fatalf("bukti belum ada = %q, mau %q", got, want)
	}
}
