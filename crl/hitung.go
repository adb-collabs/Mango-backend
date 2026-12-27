package crl

// Isian = bagian formulir yang dipakai mesin hitung.
type Isian struct {
	Capaian map[string]int // kode indikator -> 0, 20, 40, 60, 80, 100
}

// Hasil = TRL dan IRL self-declare dari pilihan Pusat Riset; disimpan bersama versi aturan saat formulir dikirim.
// CRL tidak dihitung: ACC menetapkannya setelah memeriksa ulang TRL dan IRL (model.Penetapan).
type Hasil struct {
	VersiAturan string      `json:"versi_aturan"`
	RataTRL     [10]float64 `json:"rata_trl"` // indeks 1..9
	DaftarTRL   [10]string  `json:"daftar_trl"`
	TRLTercapai [10]bool    `json:"trl_tercapai"`
	RataIRL     [10]float64 `json:"rata_irl"`
	DaftarIRL   [10]string  `json:"daftar_irl"`
	IRLTercapai [10]bool    `json:"irl_tercapai"`
	TRL         int         `json:"trl"`
	IRL         int         `json:"irl"`
	// Kunci bukti yang belum diisi saat formulir dikirim (bukti opsional); penanda di rapor dan panel ACC.
	BuktiBelumAda []string `json:"bukti_belum_ada,omitempty"`
}

func rataDaftar(b []Butir, cap map[string]int) (rata float64, terisi bool) {
	if len(b) == 0 {
		return 0, false
	}
	jumlah := 0
	for _, x := range b {
		if v, ok := cap[x.Kode]; ok {
			terisi = true
			jumlah += v
		}
	}
	if !terisi {
		return 0, false
	}
	return float64(jumlah) / float64(len(b)), true
}

// tercapai menerapkan aturan TKT-Meter: tingkat 1 dan 3 cukup rata-ratanya sendiri, tingkat 2 juga
// tingkat 1, tingkat 4 sampai 9 juga dua tingkat di bawahnya.
func tercapai(rata [10]float64, ambang float64) (out [10]bool, tertinggi int) {
	ok := func(n int) bool { return rata[n] >= ambang }
	for n := 1; n <= 9; n++ {
		switch {
		case n == 1 || n == 3:
			out[n] = ok(n)
		case n == 2:
			out[n] = ok(2) && ok(1)
		default:
			out[n] = ok(n) && ok(n-1) && ok(n-2)
		}
		if out[n] {
			tertinggi = n
		}
	}
	return
}

// rataTingkat memakai rata-rata yang lebih tinggi di antara daftar teknologi dan produk serta daftar padanan.
func rataTingkat(umum, padanan []Butir, cap map[string]int) (float64, string) {
	u, _ := rataDaftar(umum, cap)
	p, _ := rataDaftar(padanan, cap)
	if p > u {
		return p, "padanan"
	}
	return u, "umum"
}

// Hitung menghitung TRL dan IRL self-declare.
func Hitung(in *Instrumen, x Isian) Hasil {
	h := Hasil{VersiAturan: in.VersiAturan}
	ambang := float64(in.Ambang)
	for _, t := range in.TRL {
		h.RataTRL[t.Tingkat], h.DaftarTRL[t.Tingkat] = rataTingkat(t.Umum, t.Padanan, x.Capaian)
	}
	for _, r := range in.IRL {
		h.RataIRL[r.Tingkat], h.DaftarIRL[r.Tingkat] = rataTingkat(r.Umum, r.Padanan, x.Capaian)
	}
	h.TRLTercapai, h.TRL = tercapai(h.RataTRL, ambang)
	h.IRLTercapai, h.IRL = tercapai(h.RataIRL, ambang)
	return h
}
