package crl

import (
	"fmt"
	"sort"
)

// Isian = bagian formulir yang dipakai mesin hitung.
type Isian struct {
	Capaian map[string]int  // kode indikator -> 0, 20, 40, 60, 80, 100
	Dokumen map[string]bool // kode dokumen -> true bila berstatus Ada
}

// Kekurangan = apa yang belum dipenuhi untuk gate berikutnya.
type Kekurangan struct {
	Gate            int      `json:"gate"`
	NamaGate        string   `json:"nama_gate"`
	SyaratTRL       int      `json:"syarat_trl"`
	SyaratIRL       int      `json:"syarat_irl"`
	TRLBelum        []int    `json:"trl_belum"`        // tingkat TRL sampai syarat yang belum tercapai
	IRLBelum        []int    `json:"irl_belum"`        // tingkat IRL sampai syarat yang belum tercapai
	IndikatorRendah []string `json:"indikator_rendah"` // kode indikator di bawah ambang pada tingkat yang belum tercapai
	JalurDokumen    string   `json:"jalur_dokumen"`    // jalur dokumen yang dilaporkan: umum, padanan, atau keduanya
	DokumenBelum    []string `json:"dokumen_belum"`
	Skema           []string `json:"skema"`
}

// Hasil = keluaran mesin hitung; disimpan bersama versi aturan.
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
	GateLolos   [6]bool     `json:"gate_lolos"` // indeks 1..5
	CRL         int         `json:"crl"`
	KodeCRL     string      `json:"kode_crl"`
	Kekurangan  *Kekurangan `json:"kekurangan,omitempty"`
	// Pelengkap masukan ACC; tidak mengubah CRL.
	Katsinov *HasilKatsinov `json:"katsinov,omitempty"`
	Profil   *HasilProfil   `json:"profil_inovasi,omitempty"`
}

// HasilKatsinov: tingkat Katsinov dari kelompok indikator, dihitung bila TRL memenuhi syarat.
type HasilKatsinov struct {
	Diukur        bool        `json:"diukur"`
	SyaratTRL     int         `json:"syarat_trl"`
	Tingkat       int         `json:"tingkat"`       // 1 sampai 5; 0 bila tidak diukur
	RataKelompok  []float64   `json:"rata_kelompok"` // sejajar dengan Instrumen.Katsinov.Kelompok
	RataAspek     []RataAspek `json:"rata_aspek"`
	AspekTerlemah string      `json:"aspek_terlemah"` // kode aspek dengan rata-rata terendah
}

type RataAspek struct {
	Kode string  `json:"kode"`
	Rata float64 `json:"rata"`
}

// HasilProfil: tingkat tiap dimensi profil kesiapan inovasi (0 = belum dipilih), titik lemah, dan rata-rata.
type HasilProfil struct {
	Tingkat    map[string]int `json:"tingkat"`
	TitikLemah string         `json:"titik_lemah"` // kode dimensi terendah di antara yang terisi
	Rata       float64        `json:"rata"`
	Terisi     int            `json:"terisi"`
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

// Hitung menghitung TRL, IRL, gate, CRL, dan kekurangan menuju gate berikutnya.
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

	for _, g := range in.Gate {
		h.GateLolos[g.No] = h.TRL >= g.TRL && h.IRL >= g.IRL && dokumenLengkap(g, x.Dokumen)
	}
	for n := 1; n <= 5 && h.GateLolos[n]; n++ {
		h.CRL = n
	}
	h.KodeCRL = fmt.Sprintf("CRL %d", h.CRL)
	if h.CRL < 5 {
		h.Kekurangan = kekurangan(in, x, h, in.Gate[h.CRL])
	}
	if in.Katsinov != nil {
		h.Katsinov = hitungKatsinov(in.Katsinov, x.Capaian, h.TRL)
	}
	if in.ProfilInovasi != nil {
		h.Profil = hitungProfil(in.ProfilInovasi, x.Capaian)
	}
	return h
}

// hitungKatsinov: Katsinov n+1 tercapai bila rata-rata kelompok 1 sampai n masing-masing minimal ambang (berurutan);
// bila kelompok pertama belum, Katsinov 1. Rata-rata per aspek menunjukkan aspek terlemah.
func hitungKatsinov(k *Katsinov, cap map[string]int, trl int) *HasilKatsinov {
	h := &HasilKatsinov{SyaratTRL: k.SyaratTRL, Diukur: trl >= k.SyaratTRL, RataKelompok: make([]float64, len(k.Kelompok)),
		RataAspek: []RataAspek{}}
	jumlah, banyak := make([]int, len(k.Kelompok)), make([]int, len(k.Kelompok))
	indeks := map[string]int{}
	for i, g := range k.Kelompok {
		indeks[g] = i
	}
	terendah := -1.0
	for _, a := range k.Aspek {
		total := 0
		for _, b := range a.Butir {
			total += cap[b.Kode]
			if i, ok := indeks[b.Kelompok]; ok {
				jumlah[i] += cap[b.Kode]
				banyak[i]++
			}
		}
		rata := 0.0
		if len(a.Butir) > 0 {
			rata = float64(total) / float64(len(a.Butir))
		}
		h.RataAspek = append(h.RataAspek, RataAspek{Kode: a.Kode, Rata: rata})
		if terendah < 0 || rata < terendah {
			terendah, h.AspekTerlemah = rata, a.Kode
		}
	}
	for i := range k.Kelompok {
		if banyak[i] > 0 {
			h.RataKelompok[i] = float64(jumlah[i]) / float64(banyak[i])
		}
	}
	if !h.Diukur {
		return h
	}
	h.Tingkat = 1
	for i := range k.Kelompok {
		if h.RataKelompok[i] < float64(k.Ambang) {
			break
		}
		h.Tingkat = i + 2
	}
	return h
}

// hitungProfil: titik lemah = dimensi terisi dengan tingkat terendah; rata-rata dari dimensi yang terisi.
func hitungProfil(p *ProfilInovasi, cap map[string]int) *HasilProfil {
	h := &HasilProfil{Tingkat: map[string]int{}}
	jumlah, terendah := 0, 10
	for _, d := range p.Dimensi {
		v := cap[d.Kode]
		h.Tingkat[d.Kode] = v
		if v == 0 {
			continue
		}
		h.Terisi++
		jumlah += v
		if v < terendah {
			terendah, h.TitikLemah = v, d.Kode
		}
	}
	if h.Terisi > 0 {
		h.Rata = float64(jumlah) / float64(h.Terisi)
	}
	return h
}

func jumlahAda(daftar []string, ada map[string]bool) int {
	n := 0
	for _, d := range daftar {
		if ada[d] {
			n++
		}
	}
	return n
}

// dokumenLengkap: "semua" berarti semua dokumen pada salah satu jalur; "salah satu" berarti satu dokumen dari jalur mana pun.
func dokumenLengkap(g Gate, ada map[string]bool) bool {
	if g.DokumenCara == "salah satu" {
		return jumlahAda(g.Dokumen, ada)+jumlahAda(g.DokumenPadanan, ada) > 0
	}
	lengkap := func(daftar []string) bool { return len(daftar) > 0 && jumlahAda(daftar, ada) == len(daftar) }
	return lengkap(g.Dokumen) || lengkap(g.DokumenPadanan)
}

// indikatorRendah mencatat indikator pada daftar yang dipakai (umum atau padanan) yang capaiannya di bawah ambang.
func indikatorRendah(umum, padanan []Butir, daftar string, cap map[string]int, ambang int) []string {
	bs := umum
	if daftar == "padanan" {
		bs = padanan
	}
	var out []string
	for _, b := range bs {
		if cap[b.Kode] < ambang {
			out = append(out, b.Kode)
		}
	}
	return out
}

func kekurangan(in *Instrumen, x Isian, h Hasil, g Gate) *Kekurangan {
	k := &Kekurangan{Gate: g.No, NamaGate: g.Nama, SyaratTRL: g.TRL, SyaratIRL: g.IRL, Skema: g.Skema,
		TRLBelum: []int{}, IRLBelum: []int{}, IndikatorRendah: []string{}, DokumenBelum: []string{}}
	ambang := in.Ambang
	for _, t := range in.TRL {
		if t.Tingkat > g.TRL || h.TRLTercapai[t.Tingkat] {
			continue
		}
		k.TRLBelum = append(k.TRLBelum, t.Tingkat)
		k.IndikatorRendah = append(k.IndikatorRendah, indikatorRendah(t.Umum, t.Padanan, h.DaftarTRL[t.Tingkat], x.Capaian, ambang)...)
	}
	for _, r := range in.IRL {
		if r.Tingkat > g.IRL || h.IRLTercapai[r.Tingkat] {
			continue
		}
		k.IRLBelum = append(k.IRLBelum, r.Tingkat)
		k.IndikatorRendah = append(k.IndikatorRendah, indikatorRendah(r.Umum, r.Padanan, h.DaftarIRL[r.Tingkat], x.Capaian, ambang)...)
	}
	// Dokumen dilaporkan dari jalur yang paling banyak terisi; bila sama, jalur daftar TRL pada syarat gate itu.
	// Gate "salah satu" yang belum ada dokumennya melaporkan semua pilihan dari kedua jalur.
	var daftar []string
	switch {
	case g.DokumenCara == "salah satu":
		k.JalurDokumen, daftar = "keduanya", append(append([]string{}, g.Dokumen...), g.DokumenPadanan...)
	default:
		u, p := jumlahAda(g.Dokumen, x.Dokumen), jumlahAda(g.DokumenPadanan, x.Dokumen)
		if p > u || (p == u && h.DaftarTRL[g.TRL] == "padanan") {
			k.JalurDokumen, daftar = "padanan", g.DokumenPadanan
		} else {
			k.JalurDokumen, daftar = "umum", g.Dokumen
		}
	}
	for _, d := range daftar {
		if !x.Dokumen[d] {
			k.DokumenBelum = append(k.DokumenBelum, d)
		}
	}
	sort.Ints(k.TRLBelum)
	sort.Ints(k.IRLBelum)
	return k
}
