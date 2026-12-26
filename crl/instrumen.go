// Package crl memuat Instrumen Penilaian CRL Pusat Riset (instrumen.json, dibangkitkan dari
// scripts/build_instrumen_json.py) dan mesin hitung TRL, IRL, gate, dan CRL.
package crl

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed instrumen.json
var instrumenJSON []byte

// Butir = pertanyaan naratif, atau indikator TRL/IRL beserta pilihan jawabannya.
type Butir struct {
	Kode    string    `json:"kode"`
	Teks    string    `json:"teks"`
	Aspek   string    `json:"aspek,omitempty"`
	Bukti   string    `json:"bukti,omitempty"` // contoh bentuk bukti
	Pilihan []Pilihan `json:"pilihan,omitempty"`
}

// DimensiProfil = satu dimensi profil kesiapan inovasi (KTH); pilihan bernilai tingkat 1 sampai 9.
type DimensiProfil struct {
	Kode    string    `json:"kode"`
	Nama    string    `json:"nama"`
	Pilihan []Pilihan `json:"pilihan"`
}

type ProfilInovasi struct {
	Dimensi []DimensiProfil `json:"dimensi"`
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

// Profil adalah satu butir Bagian A. Butir berpilihan (mis. jalur kegiatan) hanya menerima nilai dari Pilihan.
type Profil struct {
	Kode       string          `json:"kode"`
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

// Dokumen gate; jalur "umum" (teknologi dan produk) atau "padanan" (layanan dan sosial humaniora).
type Dokumen struct {
	Kode  string `json:"kode"`
	Gate  int    `json:"gate"`
	Jalur string `json:"jalur"`
	Nama  string `json:"nama"`
}

type Zona struct {
	Kode       string    `json:"kode"`
	Nama       string    `json:"nama"`
	Direktorat string    `json:"direktorat"`
	Fokus      string    `json:"fokus"`
	Gate       []int     `json:"gate"`
	TRL        []int     `json:"trl"`
	IRL        []int     `json:"irl"`
	Tanya      []Butir   `json:"tanya"`
	JudulButuh string    `json:"judul_butuh"`
	Butuh      Butir     `json:"butuh"`
	Dokumen    []Dokumen `json:"dokumen"`
}

type Gate struct {
	No             int      `json:"no"`
	Nama           string   `json:"nama"`
	Fase           string   `json:"fase"`
	Pengelola      string   `json:"pengelola"`
	Peninjau       string   `json:"peninjau"`
	TRL            int      `json:"trl"`
	TRLArti        string   `json:"trl_arti"`
	IRL            int      `json:"irl"`
	IRLArti        string   `json:"irl_arti"`
	Skema          []string `json:"skema"`
	Dokumen        []string `json:"dokumen"`         // jalur teknologi dan produk
	DokumenPadanan []string `json:"dokumen_padanan"` // jalur layanan dan sosial humaniora
	DokumenCara    string   `json:"dokumen_cara"`    // "semua" (semua dokumen satu jalur) atau "salah satu"
}

type Skema struct {
	Kode         string `json:"kode"`
	Zona         string `json:"zona"`
	Nama         string `json:"nama"`
	ProfilTarget string `json:"profil_target"`
	Modalitas    string `json:"modalitas"`
	TargetLuaran string `json:"target_luaran"`
}

type TingkatCRL struct {
	Kode       string `json:"kode"`
	Arti       string `json:"arti"`
	Keterangan string `json:"keterangan"`
}

type Instrumen struct {
	VersiAturan   string         `json:"versi_aturan"`
	Capaian       []int          `json:"capaian"`
	Ambang        int            `json:"ambang"`
	Petunjuk      []string       `json:"petunjuk"`
	ArtiCapaian   []ArtiCapaian  `json:"arti_capaian"`
	Profil        []Profil       `json:"profil"`
	TRL           []TingkatTRL   `json:"trl"`
	IRL           []TingkatIRL   `json:"irl"`
	Zona          []Zona         `json:"zona"`
	Gate          []Gate         `json:"gate"`
	Skema         []Skema        `json:"skema"`
	CRL           []TingkatCRL   `json:"crl"`
	ProfilInovasi *ProfilInovasi `json:"profil_inovasi,omitempty"`
	Sumber        string         `json:"sumber"`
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

// kodeDikenal mengembalikan capaian yang sah per kode indikator (TRL dan IRL), himpunan kode dokumen,
// jawaban naratif, profil, dan kunci bukti per tingkat (trl.<t>, irl.<r>).
func (in *Instrumen) kodeDikenal() (capaian map[string]map[int]bool, dokumen, naratif, profil, tingkat map[string]bool) {
	capaian = map[string]map[int]bool{}
	dokumen, naratif, profil, tingkat = map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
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
	if in.ProfilInovasi != nil {
		for _, d := range in.ProfilInovasi.Dimensi {
			daftar([]Butir{{Kode: d.Kode, Pilihan: d.Pilihan}})
			tingkat[d.Kode] = true
		}
	}
	for _, z := range in.Zona {
		for _, q := range z.Tanya {
			naratif[q.Kode] = true
		}
		naratif[z.Butuh.Kode] = true
		for _, d := range z.Dokumen {
			dokumen[d.Kode] = true
		}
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
