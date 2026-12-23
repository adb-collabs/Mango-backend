package crl

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Status dokumen gate.
const (
	DokAda   = "Ada"
	DokBelum = "Belum"
)

// Batas panjang isian teks.
const (
	MaksTeks   = 5000
	MaksTautan = 2000
)

// Formulir = seluruh isian Pusat Riset. Capaian disimpan sebagai persen dari pilihan yang dipilih.
// Kunci bukti: kode jawaban naratif (H1), "trl.<t>" dan "irl.<r>" untuk satu tingkat, dan kode dokumen (dok.g<n>.<nama>).
type Formulir struct {
	Profil  map[string]string `bson:"profil" json:"profil"`
	Jawaban map[string]string `bson:"jawaban" json:"jawaban"`
	Capaian map[string]int    `bson:"capaian" json:"capaian"`
	Dokumen map[string]string `bson:"dokumen" json:"dokumen"`
	Bukti   map[string]string `bson:"bukti" json:"bukti"`
}

// Bersihkan memangkas spasi dan membuang isian kosong.
func (f *Formulir) Bersihkan() {
	trim := func(m map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range m {
			if v = strings.TrimSpace(v); v != "" {
				out[k] = v
			}
		}
		return out
	}
	f.Profil, f.Jawaban, f.Dokumen, f.Bukti = trim(f.Profil), trim(f.Jawaban), trim(f.Dokumen), trim(f.Bukti)
	if f.Capaian == nil {
		f.Capaian = map[string]int{}
	}
}

// Isian mengubah formulir menjadi masukan mesin hitung.
func (f *Formulir) Isian() Isian {
	ada := map[string]bool{}
	for k, v := range f.Dokumen {
		ada[k] = v == DokAda
	}
	return Isian{Capaian: f.Capaian, Dokumen: ada}
}

// KunciTingkat = kunci bukti satu tingkat, misalnya trl.3 atau irl.5.
func KunciTingkat(jenis string, tingkat int) string { return fmt.Sprintf("%s.%d", jenis, tingkat) }

// KunciBukti = kunci bukti untuk satu kode capaian: indikator satu tingkat TRL atau IRL, atau satu aspek
// Katsinov (kat.<aspek>.<n>), berbagi satu bukti; dimensi profil (pin.<n>) berbukti sendiri.
func KunciBukti(kodeCapaian string) string {
	if strings.HasPrefix(kodeCapaian, "trl.") || strings.HasPrefix(kodeCapaian, "irl.") || strings.HasPrefix(kodeCapaian, "kat.") {
		p := strings.SplitN(kodeCapaian, ".", 3)
		return p[0] + "." + p[1]
	}
	return kodeCapaian
}

// Validasi menolak kode yang tidak dikenal dan nilai yang tidak sah (dipakai saat simpan draf).
func (in *Instrumen) Validasi(f *Formulir) error {
	cap, dok, nar, pro, tingkat := in.kodeDikenal()
	for k, v := range f.Capaian {
		sah, ok := cap[k]
		if !ok {
			return fmt.Errorf("kode indikator tidak dikenal: %s", k)
		}
		if !sah[v] {
			return fmt.Errorf("capaian %s bukan salah satu pilihan indikator itu", k)
		}
	}
	for k, v := range f.Dokumen {
		if !dok[k] {
			return fmt.Errorf("kode dokumen tidak dikenal: %s", k)
		}
		if v != DokAda && v != DokBelum {
			return fmt.Errorf("status dokumen %s harus Ada atau Belum", k)
		}
	}
	for k, v := range f.Jawaban {
		if !nar[k] {
			return fmt.Errorf("kode pertanyaan tidak dikenal: %s", k)
		}
		if len([]rune(v)) > MaksTeks {
			return fmt.Errorf("jawaban %s melebihi %d karakter", k, MaksTeks)
		}
	}
	for k, v := range f.Profil {
		if !pro[k] {
			return fmt.Errorf("butir profil tidak dikenal: %s", k)
		}
		if len([]rune(v)) > MaksTeks {
			return fmt.Errorf("profil %s melebihi %d karakter", k, MaksTeks)
		}
	}
	for k, v := range f.Bukti {
		if !nar[k] && !dok[k] && !tingkat[k] {
			return fmt.Errorf("kunci bukti tidak dikenal: %s", k)
		}
		if len(v) > MaksTautan {
			return fmt.Errorf("tautan bukti %s terlalu panjang", k)
		}
	}
	return nil
}

func tautanSah(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Periksa mengembalikan daftar butir yang harus dilengkapi sebelum formulir dikirim.
func (in *Instrumen) Periksa(f *Formulir) []string {
	var out []string
	for _, p := range in.Profil {
		if f.Profil[p.Kode] == "" {
			out = append(out, fmt.Sprintf("Profil: %s belum diisi", p.Label))
		}
	}
	perluBukti := map[string]bool{}
	for k, v := range f.Capaian {
		if v > 0 {
			perluBukti[KunciBukti(k)] = true
		}
	}
	for k, v := range f.Dokumen {
		if v == DokAda {
			perluBukti[k] = true
		}
	}
	kunci := make([]string, 0, len(perluBukti))
	for k := range perluBukti {
		kunci = append(kunci, k)
	}
	sort.Strings(kunci)
	for _, k := range kunci {
		if f.Bukti[k] == "" {
			out = append(out, fmt.Sprintf("Bukti untuk %s belum diisi", k))
		}
	}
	semua := make([]string, 0, len(f.Bukti))
	for k := range f.Bukti {
		semua = append(semua, k)
	}
	sort.Strings(semua)
	for _, k := range semua {
		if !tautanSah(f.Bukti[k]) {
			out = append(out, fmt.Sprintf("Tautan bukti %s bukan URL yang sah (harus diawali http:// atau https://)", k))
		}
	}
	return out
}
