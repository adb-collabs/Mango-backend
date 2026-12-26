package controller

import (
	"encoding/csv"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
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

// GetAsesmenSaya — GET /asesmen/saya
func GetAsesmenSaya(w http.ResponseWriter, r *http.Request) {
	if a, ok := asesmenSaya(w, r); ok {
		asesmenReply(w, http.StatusOK, a, nil)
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
	set := bson.M{"profil": f.Profil, "jawaban": f.Jawaban, "capaian": f.Capaian, "dokumen": f.Dokumen, "bukti": f.Bukti, "daftar": f.Daftar,
		"status": model.AsesmenDraf, "diubah_oleh": helper.GetUserID(r), "updated_at": t}
	if err := helper.UpdateOneDoc(model.CollAsesmen, bson.M{"_id": a.ID}, set); err != nil {
		helper.WriteDBError(w, "Asesmen.simpan", err)
		return
	}
	a.Formulir, a.Status, a.UpdatedAt = f, model.AsesmenDraf, t
	asesmenReply(w, http.StatusOK, a, map[string]any{"message": "draf tersimpan"})
}

// KirimAsesmenSaya — POST /asesmen/saya/kirim. Memeriksa kelengkapan, lalu menghitung dan menyimpan hasil final.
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
	asesmenReply(w, http.StatusOK, a, map[string]any{"message": "formulir terkirim; CRL sudah dihitung"})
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
	Poksi      model.Poksi `json:"poksi"`
	AsesmenID  string      `json:"asesmen_id,omitempty"`
	Status     string      `json:"status"` // belum, draf, terkirim
	Unggulan   string      `json:"unggulan,omitempty"`
	Hasil      *crl.Hasil  `json:"hasil,omitempty"`
	AdaMasukan bool        `json:"ada_masukan"`
	DikirimAt  any         `json:"dikirim_at,omitempty"`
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
			b.AsesmenID, b.Status, b.Unggulan, b.Hasil, b.AdaMasukan = a.ID, a.Status, a.Profil["unggulan"], a.Hasil, a.Masukan != nil
			if a.DikirimAt != nil {
				b.DikirimAt = a.DikirimAt
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// AdminRekapCRL — GET /admin/crl. Semua poksi beserta status dan hasil CRL.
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
	_ = cw.Write([]string{"Pusat Riset", "Status", "Produk atau kegiatan unggulan", "TRL", "IRL", "CRL", "Gate berikutnya", "Dokumen belum ada", "Masukan"})
	for _, b := range rows {
		trl, irl, crlKode, berikut, dok := "", "", "", "", ""
		if b.Hasil != nil {
			trl, irl, crlKode = fmt.Sprint(b.Hasil.TRL), fmt.Sprint(b.Hasil.IRL), b.Hasil.KodeCRL
			if k := b.Hasil.Kekurangan; k != nil {
				berikut = fmt.Sprintf("Gate %d %s", k.Gate, k.NamaGate)
				d := append([]string(nil), k.DokumenBelum...)
				sort.Strings(d)
				dok = strings.Join(d, "; ")
			}
		}
		masukan := "belum"
		if b.AdaMasukan {
			masukan = "sudah"
		}
		_ = cw.Write([]string{b.Poksi.Nama, b.Status, b.Unggulan, trl, irl, crlKode, berikut, dok, masukan})
	}
	cw.Flush()
}
