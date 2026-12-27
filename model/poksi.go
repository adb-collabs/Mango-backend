package model

import (
	"time"

	"crlpoksi.local/gocroot/crl"
)

const (
	CollPoksi   = "poksi"
	CollAsesmen = "asesmen"
)

// Poksi = kelompok keahlian. _id berupa UUID string.
type Poksi struct {
	ID        string    `bson:"_id" json:"id"`
	Nama      string    `bson:"nama" json:"nama"`
	CreatedAt time.Time `bson:"created_at" json:"created_at"`
}

// Status asesmen.
const (
	AsesmenDraf     = "draf"
	AsesmenTerkirim = "terkirim"
)

// PeriodeBawaan dipakai selama asesmen belum dibagi per periode.
const PeriodeBawaan = "2026"

// Masukan = masukan ACC kepada Pusat Riset.
type Masukan struct {
	Kekuatan      string    `bson:"kekuatan" json:"kekuatan"`
	Langkah       string    `bson:"langkah" json:"langkah"`
	Skema         string    `bson:"skema" json:"skema"`
	Mitra         string    `bson:"mitra" json:"mitra"`
	Direktorat    string    `bson:"direktorat" json:"direktorat"`
	Kematangan    string    `bson:"kematangan" json:"kematangan"` // Mapan, Berkembang, Rintisan, atau kosong
	Catatan       string    `bson:"catatan" json:"catatan"`
	DiberikanOleh string    `bson:"diberikan_oleh" json:"diberikan_oleh"`
	NamaPemberi   string    `bson:"nama_pemberi" json:"nama_pemberi"`
	DiberikanAt   time.Time `bson:"diberikan_at" json:"diberikan_at"`
}

// Penetapan = hasil pemeriksaan ulang ACC atas TRL dan IRL self-declare, pertimbangan empat dimensi kesiapan
// kolaborasi (kode dimensi -> catatan), dan tingkat CRL yang ditetapkan. DasarDikirimAt = waktu kirim formulir
// yang diperiksa; bila Pusat Riset mengirim ulang sesudahnya, penetapan perlu ditinjau kembali.
type Penetapan struct {
	TRL            int               `bson:"trl" json:"trl"`
	IRL            int               `bson:"irl" json:"irl"`
	Catatan        string            `bson:"catatan" json:"catatan"`
	Dimensi        map[string]string `bson:"dimensi,omitempty" json:"dimensi,omitempty"`
	CRL            int               `bson:"crl" json:"crl"`
	KodeCRL        string            `bson:"kode_crl" json:"kode_crl"`
	DasarDikirimAt *time.Time        `bson:"dasar_dikirim_at,omitempty" json:"dasar_dikirim_at,omitempty"`
	DitetapkanOleh string            `bson:"ditetapkan_oleh" json:"ditetapkan_oleh"`
	NamaPenetap    string            `bson:"nama_penetap" json:"nama_penetap"`
	DitetapkanAt   time.Time         `bson:"ditetapkan_at" json:"ditetapkan_at"`
}

// Asesmen = satu formulir CRL per poksi per periode. Hasil (TRL dan IRL self-declare) dihitung saat formulir
// dikirim; CRL ditetapkan ACC dalam Penetapan.
type Asesmen struct {
	ID           string `bson:"_id" json:"id"`
	PoksiID      string `bson:"poksi_id" json:"poksi_id"`
	Periode      string `bson:"periode" json:"periode"`
	Status       string `bson:"status" json:"status"`
	crl.Formulir `bson:",inline"`
	Hasil        *crl.Hasil `bson:"hasil,omitempty" json:"hasil,omitempty"`
	Penetapan    *Penetapan `bson:"penetapan,omitempty" json:"penetapan,omitempty"`
	Masukan      *Masukan   `bson:"masukan,omitempty" json:"masukan,omitempty"`
	DiubahOleh   string     `bson:"diubah_oleh,omitempty" json:"diubah_oleh,omitempty"`
	DikirimOleh  string     `bson:"dikirim_oleh,omitempty" json:"dikirim_oleh,omitempty"`
	CreatedAt    time.Time  `bson:"created_at" json:"created_at"`
	UpdatedAt    time.Time  `bson:"updated_at" json:"updated_at"`
	DikirimAt    *time.Time `bson:"dikirim_at,omitempty" json:"dikirim_at,omitempty"`
}
