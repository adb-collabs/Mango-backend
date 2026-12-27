package controller

import (
	"encoding/csv"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"crlpoksi.local/gocroot/crl"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// instrumen memuat instrumen; bila gagal (tidak terjadi selama uji lolos) menjawab 503.
func instrumen(w http.ResponseWriter) (*crl.Instrumen, bool) {
	in, err := crl.Get()
	if err != nil {
		helper.WriteError(w, http.StatusServiceUnavailable, "instrumen belum tersedia")
		return nil, false
	}
	return in, true
}

// poksiNames = peta id poksi ke nama; kosong bila gagal dibaca (hanya untuk tampilan).
func poksiNames() map[string]string {
	out := map[string]string{}
	ps, err := helper.GetAllDocs[model.Poksi](model.CollPoksi, bson.M{})
	if err != nil {
		log.Printf("[poksi] baca nama: %v", err)
		return out
	}
	for _, p := range ps {
		out[p.ID] = p.Nama
	}
	return out
}

// Instrumen — GET /instrumen (publik). Pertanyaan, indikator, dokumen, gate, skema, dan tingkat CRL.
func Instrumen(w http.ResponseWriter, r *http.Request) {
	if _, ok := instrumen(w); !ok {
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "instrumen": crl.RawJSON()})
}

// asesmenPoksi mengambil asesmen poksi untuk periode bawaan; dibuat bila belum ada.
func asesmenPoksi(poksiID string) (model.Asesmen, error) {
	f := bson.M{"poksi_id": poksiID, "periode": model.PeriodeBawaan}
	a, err := helper.GetOneDoc[model.Asesmen](model.CollAsesmen, f)
	if err == nil || !errors.Is(err, helper.ErrNoDocument) {
		return a, err
	}
	t := now()
	a = model.Asesmen{ID: uuid.NewString(), PoksiID: poksiID, Periode: model.PeriodeBawaan, Status: model.AsesmenDraf,
		CreatedAt: t, UpdatedAt: t}
	a.Formulir.Bersihkan()
	if err := helper.InsertOneDoc(model.CollAsesmen, a); err != nil {
		if helper.IsDuplicateKey(err) { // dibuat bersamaan oleh akun lain poksi yang sama
			return helper.GetOneDoc[model.Asesmen](model.CollAsesmen, f)
		}
		return model.Asesmen{}, err
	}
	return a, nil
}

func asesmenSaya(w http.ResponseWriter, r *http.Request) (model.Asesmen, bool) {
	e := helper.CurrentEnrollment(r)
	a, err := asesmenPoksi(e.PoksiID)
	if err != nil {
		helper.WriteDBError(w, "Asesmen.baca", err)
		return a, false
	}
	return a, true
}

func asesmenReply(w http.ResponseWriter, status int, a model.Asesmen, extra map[string]any) {
	out := map[string]any{"status": "ok", "asesmen": a, "poksi_nama": poksiNames()[a.PoksiID]}
	for k, v := range extra {
		out[k] = v
	}
	helper.WriteJSON(w, status, out)
}

// untukPusatRiset menyembunyikan pertimbangan dimensi ACC: Pusat Riset melihat TRL dan IRL terverifikasi,
// catatan pemeriksaannya, dan tingkat CRL yang ditetapkan.
func untukPusatRiset(a model.Asesmen) model.Asesmen {
	if a.Penetapan != nil {
		p := *a.Penetapan
		p.Dimensi = nil
		a.Penetapan = &p
	}
	return a
}

// GetAsesmenSaya — GET /asesmen/saya
func GetAsesmenSaya(w http.ResponseWriter, r *http.Request) {
	if a, ok := asesmenSaya(w, r); ok {
		asesmenReply(w, http.StatusOK, untukPusatRiset(a), nil)
	}
}

// SimpanAsesmenSaya — PUT /asesmen/saya. Body: Formulir. Menyimpan draf; formulir yang sudah
// dikirim kembali berstatus draf sampai dikirim ulang, dan hasil lamanya tetap terlihat.
func SimpanAsesmenSaya(w http.ResponseWriter, r *http.Request) {
	in, ok := instrumen(w)
	if !ok {
		return
	}
	var f crl.Formulir
	if err := helper.ReadJSON(w, r, &f); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	f.Bersihkan()
	if err := in.Validasi(&f); err != nil {
		helper.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	a, ok := asesmenSaya(w, r)
	if !ok {
		return
	}
	t := now()
	set := bson.M{"profil": f.Profil, "capaian": f.Capaian, "bukti": f.Bukti, "daftar": f.Daftar,
		"status": model.AsesmenDraf, "diubah_oleh": helper.GetUserID(r), "updated_at": t}
	// jawaban dan dokumen = isian Versi 2 yang tidak lagi dipakai; dibuang saat formulir disimpan.
	unset := bson.M{"jawaban": "", "dokumen": ""}
	if _, err := helper.UpdateOneRaw(model.CollAsesmen, bson.M{"_id": a.ID}, bson.M{"$set": set, "$unset": unset}); err != nil {
		helper.WriteDBError(w, "Asesmen.simpan", err)
		return
	}
	a.Formulir, a.Status, a.UpdatedAt = f, model.AsesmenDraf, t
	asesmenReply(w, http.StatusOK, untukPusatRiset(a), map[string]any{"message": "draf tersimpan"})
}

// KirimAsesmenSaya — POST /asesmen/saya/kirim. Memeriksa kelengkapan, lalu menghitung dan menyimpan TRL dan IRL
// self-declare. CRL ditetapkan ACC sesudah memeriksa ulang (PUT /admin/crl/:id/penetapan).
func KirimAsesmenSaya(w http.ResponseWriter, r *http.Request) {
	in, ok := instrumen(w)
	if !ok {
		return
	}
	a, ok := asesmenSaya(w, r)
	if !ok {
		return
	}
	a.Formulir.Bersihkan()
	if masalah := in.Periksa(&a.Formulir); len(masalah) > 0 {
		helper.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"status": "error", "message": "formulir belum lengkap", "masalah": masalah})
		return
	}
	h := crl.Hitung(in, a.Formulir.Isian())
	h.BuktiBelumAda = in.BuktiBelumAda(&a.Formulir)
	t := now()
	set := bson.M{"status": model.AsesmenTerkirim, "hasil": h, "dikirim_oleh": helper.GetUserID(r), "dikirim_at": t, "updated_at": t}
	if err := helper.UpdateOneDoc(model.CollAsesmen, bson.M{"_id": a.ID}, set); err != nil {
		helper.WriteDBError(w, "Asesmen.kirim", err)
		return
	}
	a.Status, a.Hasil, a.DikirimAt, a.UpdatedAt = model.AsesmenTerkirim, &h, &t, t
	asesmenReply(w, http.StatusOK, untukPusatRiset(a), map[string]any{"message": "formulir terkirim; TRL dan IRL sudah dihitung dan menunggu pemeriksaan ACC"})
}

// ---------------------------------------------------------------- Lembaga Kolaborasi (admin)

// AdminListPoksi — GET /admin/poksi
func AdminListPoksi(w http.ResponseWriter, r *http.Request) {
	ps, err := helper.GetAllDocs[model.Poksi](model.CollPoksi, bson.M{}, options.Find().SetSort(bson.D{{Key: "nama", Value: 1}}))
	if err != nil {
		helper.WriteDBError(w, "Poksi.daftar", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "poksi": ps})
}

// AdminCreatePoksi — POST /admin/poksi. Body: {nama}
func AdminCreatePoksi(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nama string `json:"nama"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	req.Nama = strings.TrimSpace(req.Nama)
	if n := len([]rune(req.Nama)); n < 2 || n > 120 {
		helper.WriteError(w, http.StatusBadRequest, "nama Pusat Riset harus 2-120 karakter")
		return
	}
	p := model.Poksi{ID: uuid.NewString(), Nama: req.Nama, CreatedAt: now()}
	if err := helper.InsertOneDoc(model.CollPoksi, p); err != nil {
		if helper.IsDuplicateKey(err) {
			helper.WriteError(w, http.StatusConflict, "Pusat Riset dengan nama itu sudah ada")
			return
		}
		helper.WriteDBError(w, "Poksi.buat", err)
		return
	}
	helper.WriteJSON(w, http.StatusCreated, map[string]any{"status": "success", "poksi": p})
}

type rekapBaris struct {
	Poksi      model.Poksi      `json:"poksi"`
	AsesmenID  string           `json:"asesmen_id,omitempty"`
	Status     string           `json:"status"` // belum, draf, terkirim
	Unggulan   string           `json:"unggulan,omitempty"`
	Hasil      *crl.Hasil       `json:"hasil,omitempty"`
	Penetapan  *model.Penetapan `json:"penetapan,omitempty"`
	AdaMasukan bool             `json:"ada_masukan"`
	DikirimAt  any              `json:"dikirim_at,omitempty"`
}

func rekap() ([]rekapBaris, error) {
	ps, err := helper.GetAllDocs[model.Poksi](model.CollPoksi, bson.M{}, options.Find().SetSort(bson.D{{Key: "nama", Value: 1}}))
	if err != nil {
		return nil, err
	}
	as, err := helper.GetAllDocs[model.Asesmen](model.CollAsesmen, bson.M{"periode": model.PeriodeBawaan})
	if err != nil {
		return nil, err
	}
	byPoksi := map[string]model.Asesmen{}
	for _, a := range as {
		byPoksi[a.PoksiID] = a
	}
	out := make([]rekapBaris, 0, len(ps))
	for _, p := range ps {
		b := rekapBaris{Poksi: p, Status: "belum"}
		if a, ok := byPoksi[p.ID]; ok {
			b.AsesmenID, b.Status, b.Unggulan, b.Hasil, b.Penetapan, b.AdaMasukan = a.ID, a.Status, a.Profil["unggulan"], a.Hasil, a.Penetapan, a.Masukan != nil
			if a.DikirimAt != nil {
				b.DikirimAt = a.DikirimAt
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// AdminRekapCRL — GET /admin/crl. Semua poksi beserta status, TRL dan IRL self-declare, dan penetapan ACC.
func AdminRekapCRL(w http.ResponseWriter, r *http.Request) {
	rows, err := rekap()
	if err != nil {
		helper.WriteDBError(w, "Rekap", err)
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "rekap": rows})
}

// AdminDetailCRL — GET /admin/crl/:id. Isian, hasil, dan masukan satu asesmen.
func AdminDetailCRL(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/crl/:id", "id")
	a, err := helper.GetOneDoc[model.Asesmen](model.CollAsesmen, bson.M{"_id": id})
	if err != nil {
		if errors.Is(err, helper.ErrNoDocument) {
			helper.WriteError(w, http.StatusNotFound, "asesmen tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "Detail.baca", err)
		return
	}
	asesmenReply(w, http.StatusOK, a, nil)
}

// AdminPenetapanCRL — PUT /admin/crl/:id/penetapan. Body: {trl, irl, catatan, dimensi, crl}. ACC menetapkan TRL dan
// IRL terverifikasi dan satu tingkat CRL untuk formulir yang sudah dikirim; penetapan berikutnya menimpa yang lama.
func AdminPenetapanCRL(w http.ResponseWriter, r *http.Request) {
	in, ok := instrumen(w)
	if !ok {
		return
	}
	id := helper.URLParamValue(r.URL.Path, "/admin/crl/:id/penetapan", "id")
	var req struct {
		TRL     *int              `json:"trl"`
		IRL     *int              `json:"irl"`
		Catatan string            `json:"catatan"`
		Dimensi map[string]string `json:"dimensi"`
		CRL     *int              `json:"crl"`
	}
	if err := helper.ReadJSON(w, r, &req); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	switch {
	case req.TRL == nil || *req.TRL < 0 || *req.TRL > 9:
		helper.WriteError(w, http.StatusBadRequest, "TRL terverifikasi harus 0 sampai 9")
		return
	case req.IRL == nil || *req.IRL < 0 || *req.IRL > 9:
		helper.WriteError(w, http.StatusBadRequest, "IRL terverifikasi harus 0 sampai 9")
		return
	case req.CRL == nil || *req.CRL < 0 || *req.CRL >= len(in.CRL):
		helper.WriteError(w, http.StatusBadRequest, fmt.Sprintf("tingkat CRL harus 0 sampai %d", len(in.CRL)-1))
		return
	}
	dikenal := map[string]bool{}
	for _, d := range in.Dimensi {
		dikenal[d.Kode] = true
	}
	dimensi := map[string]string{}
	for k, v := range req.Dimensi {
		if !dikenal[k] {
			helper.WriteError(w, http.StatusBadRequest, "dimensi tidak dikenal: "+k)
			return
		}
		if v = strings.TrimSpace(v); v != "" {
			dimensi[k] = v
		}
	}
	req.Catatan = strings.TrimSpace(req.Catatan)
	for _, v := range append([]string{req.Catatan}, mapValues(dimensi)...) {
		if len([]rune(v)) > crl.MaksTeks {
			helper.WriteError(w, http.StatusBadRequest, fmt.Sprintf("isian penetapan maksimal %d karakter", crl.MaksTeks))
			return
		}
	}
	a, err := helper.GetOneDoc[model.Asesmen](model.CollAsesmen, bson.M{"_id": id})
	if err != nil {
		if errors.Is(err, helper.ErrNoDocument) {
			helper.WriteError(w, http.StatusNotFound, "asesmen tidak ditemukan")
			return
		}
		helper.WriteDBError(w, "Penetapan.baca", err)
		return
	}
	if a.Status != model.AsesmenTerkirim {
		helper.WriteError(w, http.StatusConflict, "penetapan hanya untuk formulir yang sudah dikirim")
		return
	}
	u := helper.CurrentUser(r)
	p := model.Penetapan{TRL: *req.TRL, IRL: *req.IRL, Catatan: req.Catatan, Dimensi: dimensi, CRL: *req.CRL,
		KodeCRL: in.CRL[*req.CRL].Kode, DasarDikirimAt: a.DikirimAt, DitetapkanOleh: u.ID, NamaPenetap: u.Name, DitetapkanAt: now()}
	matched, err := helper.UpdateOneRaw(model.CollAsesmen, bson.M{"_id": id, "status": model.AsesmenTerkirim},
		bson.M{"$set": bson.M{"penetapan": p}})
	if err != nil {
		helper.WriteDBError(w, "Penetapan.simpan", err)
		return
	}
	if matched == 0 {
		helper.WriteError(w, http.StatusConflict, "penetapan hanya untuk formulir yang sudah dikirim")
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "message": "penetapan tersimpan", "penetapan": p})
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// AdminMasukanCRL — PUT /admin/crl/:id/masukan. Body: Masukan (tanpa pemberi dan waktu).
func AdminMasukanCRL(w http.ResponseWriter, r *http.Request) {
	id := helper.URLParamValue(r.URL.Path, "/admin/crl/:id/masukan", "id")
	var m model.Masukan
	if err := helper.ReadJSON(w, r, &m); err != nil {
		helper.WriteError(w, http.StatusBadRequest, "body permintaan tidak valid")
		return
	}
	for _, s := range []*string{&m.Kekuatan, &m.Langkah, &m.Skema, &m.Mitra, &m.Direktorat, &m.Kematangan, &m.Catatan} {
		*s = strings.TrimSpace(*s)
		if len([]rune(*s)) > crl.MaksTeks {
			helper.WriteError(w, http.StatusBadRequest, fmt.Sprintf("isian masukan maksimal %d karakter", crl.MaksTeks))
			return
		}
	}
	switch m.Kematangan {
	case "", "Mapan", "Berkembang", "Rintisan":
	default:
		helper.WriteError(w, http.StatusBadRequest, "kematangan harus Mapan, Berkembang, atau Rintisan")
		return
	}
	u := helper.CurrentUser(r)
	m.DiberikanOleh, m.NamaPemberi, m.DiberikanAt = u.ID, u.Name, now()
	matched, err := helper.UpdateOneRaw(model.CollAsesmen, bson.M{"_id": id, "status": model.AsesmenTerkirim},
		bson.M{"$set": bson.M{"masukan": m}})
	if err != nil {
		helper.WriteDBError(w, "Masukan.simpan", err)
		return
	}
	if matched == 0 {
		helper.WriteError(w, http.StatusConflict, "masukan hanya untuk formulir yang sudah dikirim")
		return
	}
	helper.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "message": "masukan tersimpan", "masukan": m})
}

// AdminRekapCSV — GET /admin/crl.csv. Rekap semua poksi untuk dibuka di aplikasi lembar kerja.
func AdminRekapCSV(w http.ResponseWriter, r *http.Request) {
	rows, err := rekap()
	if err != nil {
		helper.WriteDBError(w, "RekapCSV", err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rekap-crl-pusat-riset.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\xef\xbb\xbf")) // BOM agar huruf terbaca benar di aplikasi lembar kerja
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Pusat Riset", "Status", "Produk atau kegiatan unggulan", "TRL diisi Pusat Riset", "IRL diisi Pusat Riset",
		"TRL terverifikasi", "IRL terverifikasi", "CRL", "Ditetapkan oleh", "Masukan"})
	for _, b := range rows {
		trl, irl, vtrl, virl, crlKode, penetap := "", "", "", "", "", ""
		if b.Hasil != nil {
			trl, irl = fmt.Sprint(b.Hasil.TRL), fmt.Sprint(b.Hasil.IRL)
		}
		if p := b.Penetapan; p != nil {
			vtrl, virl, crlKode, penetap = fmt.Sprint(p.TRL), fmt.Sprint(p.IRL), p.KodeCRL, p.NamaPenetap
		}
		masukan := "belum"
		if b.AdaMasukan {
			masukan = "sudah"
		}
		_ = cw.Write([]string{b.Poksi.Nama, b.Status, b.Unggulan, trl, irl, vtrl, virl, crlKode, penetap, masukan})
	}
	cw.Flush()
}
