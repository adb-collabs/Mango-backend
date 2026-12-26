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
	MaksBaris  = 50
)

// Formulir = seluruh isian Pusat Riset. Capaian disimpan sebagai persen dari pilihan yang dipilih.
// Kunci bukti: kode jawaban naratif (H1), "trl.<t>" dan "irl.<r>" untuk satu tingkat, dan kode dokumen (dok.g<n>.<nama>).
type Formulir struct {
	Profil  map[string]string       `bson:"profil" json:"profil"`
	Jawaban map[string]string       `bson:"jawaban" json:"jawaban"`
	Capaian map[string]int          `bson:"capaian" json:"capaian"`
	Dokumen map[string]string       `bson:"dokumen" json:"dokumen"`
	Bukti   map[string]string       `bson:"bukti" json:"bukti"`
	Daftar  map[string]DaftarProfil `bson:"daftar" json:"daftar"`
}

// DaftarProfil = isian butir profil berbentuk baris berulang (mis. program yang sedang berjalan): baris berisi
// nilai per kode kolom, atau BelumAda bila Pusat Riset memang belum memilikinya.
type DaftarProfil struct {
	BelumAda bool                `bson:"belum_ada" json:"belum_ada"`
	Baris    []map[string]string `bson:"baris" json:"baris"`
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
	// Baris kosong dibuang; centang "Belum ada" mengosongkan barisnya.
	daftar := map[string]DaftarProfil{}
	for k, d := range f.Daftar {
		baris := []map[string]string{}
		if !d.BelumAda {
			for _, b := range d.Baris {
				if b = trim(b); len(b) > 0 {
					baris = append(baris, b)
				}
			}
		}
		if d.BelumAda || len(baris) > 0 {
			daftar[k] = DaftarProfil{BelumAda: d.BelumAda, Baris: baris}
		}
	}
	f.Daftar = daftar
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

// KunciBukti = kunci bukti untuk satu kode capaian: indikator satu tingkat TRL atau IRL berbagi satu bukti;
// dimensi profil (pin.<n>) berbukti sendiri.
func KunciBukti(kodeCapaian string) string {
	if strings.HasPrefix(kodeCapaian, "trl.") || strings.HasPrefix(kodeCapaian, "irl.") {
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
	pilihanProfil := map[string]map[string]bool{}
	for _, p := range in.Profil {
		if len(p.Pilihan) > 0 {
			pilihanProfil[p.Kode] = map[string]bool{}
			for _, x := range p.Pilihan {
				pilihanProfil[p.Kode][x.Nilai] = true
			}
		}
	}
	for k, v := range f.Profil {
		if !pro[k] {
			return fmt.Errorf("butir profil tidak dikenal: %s", k)
		}
		if len([]rune(v)) > MaksTeks {
			return fmt.Errorf("profil %s melebihi %d karakter", k, MaksTeks)
		}
		if sah, ok := pilihanProfil[k]; ok && !sah[v] {
			return fmt.Errorf("profil %s bukan salah satu pilihan butir itu", k)
		}
	}
	pd := in.profilDaftar()
	for k, d := range f.Daftar {
		p, ok := pd[k]
		if !ok {
			return fmt.Errorf("butir daftar profil tidak dikenal: %s", k)
		}
		if len(d.Baris) > MaksBaris {
			return fmt.Errorf("profil %s melebihi %d baris", k, MaksBaris)
		}
		kolom := map[string]KolomProfil{}
		for _, c := range p.Kolom {
			kolom[c.Kode] = c
		}
		for i, b := range d.Baris {
			for ck, v := range b {
				c, ok := kolom[ck]
				if !ok {
					return fmt.Errorf("kolom tidak dikenal pada profil %s: %s", k, ck)
				}
				if err := c.periksaNilai(v); err != nil {
					return fmt.Errorf("profil %s baris %d, %s: %v", k, i+1, c.Label, err)
				}
			}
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

// BuktiBelumAda mendaftar kunci bukti yang tautannya kosong padahal isiannya menyatakan ada: tingkat TRL atau IRL
// dengan capaian di atas 0, dimensi profil inovasi yang dipilih, dokumen berstatus Ada, dan jawaban kegiatan,
// talenta, dan dasar (H1–R3) selain "belum ada". Bukti bersifat opsional; daftar ini menjadi penanda di rapor.
func (in *Instrumen) BuktiBelumAda(f *Formulir) []string {
	perlu := map[string]bool{}
	for k, v := range f.Capaian {
		if v > 0 {
			perlu[KunciBukti(k)] = true
		}
	}
	for k, v := range f.Dokumen {
		if v == DokAda {
			perlu[k] = true
		}
	}
	for _, z := range in.Zona {
		for _, q := range z.Tanya {
			if j := f.Jawaban[q.Kode]; j != "" && !jawabanBelumAda(j) {
				perlu[q.Kode] = true
			}
		}
	}
	out := []string{}
	for k := range perlu {
		if f.Bukti[k] == "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// jawabanBelumAda: jawaban yang diawali "belum ada" tidak memerlukan bukti.
func jawabanBelumAda(j string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(j)), "belum ada")
}

// periksaNilai menolak nilai kolom yang melampaui batas, di luar pilihan, atau tahun yang bukan empat angka.
func (c KolomProfil) periksaNilai(v string) error {
	if len([]rune(v)) > MaksTeks {
		return fmt.Errorf("melebihi %d karakter", MaksTeks)
	}
	if len(c.Pilihan) > 0 {
		for _, x := range c.Pilihan {
			if x.Nilai == v {
				return nil
			}
		}
		return fmt.Errorf("bukan salah satu pilihan")
	}
	if c.Jenis == "tahun" {
		if len(v) != 4 || strings.Trim(v, "0123456789") != "" {
			return fmt.Errorf("tahun harus empat angka")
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
		if len(p.Kolom) > 0 {
			d := f.Daftar[p.Kode]
			if !d.BelumAda && len(d.Baris) == 0 {
				out = append(out, fmt.Sprintf("Profil: %s belum diisi (tambahkan minimal satu baris atau centang Belum ada)", p.Label))
			}
			for i, b := range d.Baris {
				for _, c := range p.Kolom {
					if b[c.Kode] == "" {
						out = append(out, fmt.Sprintf("Profil: %s baris %d belum lengkap (%s kosong)", p.Label, i+1, c.Label))
						break
					}
				}
			}
			continue
		}
		if f.Profil[p.Kode] == "" {
			out = append(out, fmt.Sprintf("Profil: %s belum diisi", p.Label))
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
