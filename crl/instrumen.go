// Package crl memuat Instrumen Penilaian CRL Pusat Riset (instrumen.json, dibangkitkan dari
// scripts/build_instrumen_json_v3.py) dan mesin hitung TRL dan IRL self-declare. CRL ditetapkan ACC.
package crl

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed instrumen.json
var instrumenJSON []byte

// Butir = indikator TRL/IRL beserta pilihan jawabannya.
type Butir struct {
	Kode    string    `json:"kode"`
	Teks    string    `json:"teks"`
	Aspek   string    `json:"aspek,omitempty"`
	Bukti   string    `json:"bukti,omitempty"` // contoh bentuk bukti
	Pilihan []Pilihan `json:"pilihan,omitempty"`
}

// Pilihan = satu jawaban indikator; capaian (persen) yang disimpan dan dihitung.
type Pilihan struct {
	Huruf   string `json:"huruf"`
	Capaian int    `json:"capaian"`
	Teks    string `json:"teks"`
}

type ArtiCapaian struct {
	Capaian int    `json:"capaian"`
	Arti    string `json:"arti"`
}

// Profil adalah satu butir identitas atau modalitas (Kelompok). Butir berpilihan (mis. jalur kegiatan) hanya
// menerima nilai dari Pilihan.
type Profil struct {
	Kode       string          `json:"kode"`
	Kelompok   string          `json:"kelompok"`
	Label      string          `json:"label"`
	Keterangan string          `json:"keterangan,omitempty"`
	Pilihan    []PilihanProfil `json:"pilihan,omitempty"`
	Kolom      []KolomProfil   `json:"kolom,omitempty"`
}

type PilihanProfil struct {
	Nilai string `json:"nilai"`
	Teks  string `json:"teks"`
}

// KolomProfil = satu kolom butir profil berbentuk baris berulang. Jenis "tahun" menerima empat angka;
// kolom berpilihan hanya menerima nilai dari Pilihan.
type KolomProfil struct {
	Kode    string          `json:"kode"`
	Label   string          `json:"label"`
	Jenis   string          `json:"jenis,omitempty"`
	Pilihan []PilihanProfil `json:"pilihan,omitempty"`
}

type TingkatTRL struct {
	Tingkat     int     `json:"tingkat"`
	Nama        string  `json:"nama"`
	NamaPadanan string  `json:"nama_padanan"`
	Lingkup     string  `json:"lingkup"`
	Umum        []Butir `json:"umum"`
	Padanan     []Butir `json:"padanan"`
}

type TingkatIRL struct {
	Tingkat int     `json:"tingkat"`
	Nama    string  `json:"nama"`
	NamaEn  string  `json:"nama_en"`
	Umum    []Butir `json:"umum"`
	Padanan []Butir `json:"padanan"`
}

// Dimensi = satu dimensi kesiapan kolaborasi yang menjadi pertimbangan ACC saat menetapkan CRL.
type Dimensi struct {
	Kode   string `json:"kode"`
	Nama   string `json:"nama"`
	Arti   string `json:"arti"`
	Sumber string `json:"sumber"`
}

// TingkatCRL = satu tingkat CRL yang dapat ditetapkan ACC, dengan acuan TRL dan IRL gate-nya.
type TingkatCRL struct {
	Tingkat    int    `json:"tingkat"`
	Kode       string `json:"kode"`
	Arti       string `json:"arti"`
	Keterangan string `json:"keterangan"`
	Acuan      string `json:"acuan"`
}

type Instrumen struct {
	VersiAturan string        `json:"versi_aturan"`
	Capaian     []int         `json:"capaian"`
	Ambang      int           `json:"ambang"`
	Petunjuk    []string      `json:"petunjuk"`
	ArtiCapaian []ArtiCapaian `json:"arti_capaian"`
	Profil      []Profil      `json:"profil"`
	TRL         []TingkatTRL  `json:"trl"`
	IRL         []TingkatIRL  `json:"irl"`
	Dimensi     []Dimensi     `json:"dimensi"`
	CRL         []TingkatCRL  `json:"crl"`
	Sumber      string        `json:"sumber"`
}

var (
	once   sync.Once
	ins    *Instrumen
	insErr error
	raw    json.RawMessage
)

// Get mengembalikan instrumen yang sudah diurai (sekali per proses).
func Get() (*Instrumen, error) {
	once.Do(func() {
		var x Instrumen
		if insErr = json.Unmarshal(instrumenJSON, &x); insErr == nil {
			ins = &x
			raw = json.RawMessage(instrumenJSON)
		}
	})
	return ins, insErr
}

// RawJSON = instrumen.json apa adanya, untuk endpoint GET /instrumen.
func RawJSON() json.RawMessage {
	_, _ = Get()
	return raw
}

// kodeDikenal mengembalikan capaian yang sah per kode indikator (TRL dan IRL), butir profil berisian tunggal, dan
// kunci bukti per tingkat (trl.<t>, irl.<r>).
func (in *Instrumen) kodeDikenal() (capaian map[string]map[int]bool, profil, tingkat map[string]bool) {
	capaian = map[string]map[int]bool{}
	profil, tingkat = map[string]bool{}, map[string]bool{}
	daftar := func(bs []Butir) {
		for _, b := range bs {
			sah := map[int]bool{}
			for _, p := range b.Pilihan {
				sah[p.Capaian] = true
			}
			capaian[b.Kode] = sah
		}
	}
	for _, t := range in.TRL {
		daftar(t.Umum)
		daftar(t.Padanan)
		tingkat[KunciTingkat("trl", t.Tingkat)] = true
	}
	for _, r := range in.IRL {
		daftar(r.Umum)
		daftar(r.Padanan)
		tingkat[KunciTingkat("irl", r.Tingkat)] = true
	}
	for _, p := range in.Profil {
		if len(p.Kolom) == 0 {
			profil[p.Kode] = true
		}
	}
	return
}

// profilDaftar mengembalikan butir profil berbentuk baris berulang menurut kodenya.
func (in *Instrumen) profilDaftar() map[string]Profil {
	out := map[string]Profil{}
	for _, p := range in.Profil {
		if len(p.Kolom) > 0 {
			out[p.Kode] = p
		}
	}
	return out
}
