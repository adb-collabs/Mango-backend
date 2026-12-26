package helper

import (
	"log"
	"net/http"
	"time"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Sesi per akun.
//
// Setiap login membuat satu sesi; satu akun paling banyak punya MaxSessions
// sesi sekaligus. Login berikutnya mengeluarkan sesi yang paling lama tidak
// dipakai, sehingga sesi yang ditinggalkan tanpa logout (data peramban
// dibersihkan, jendela privat) tergeser lebih dulu daripada perangkat yang
// masih aktif. Hitungannya per akun, bukan per IP.
const (
	MaxSessions = 2

	// Sesi yang sedang dipakai dicatat "terakhir aktif"-nya paling sering
	// sekali per selang ini, supaya tidak ada penulisan di setiap permintaan.
	// Selang ini juga ketelitian "paling lama tidak dipakai": dua sesi yang
	// sama-sama dipakai dalam selang yang sama diurutkan menurut catatan
	// terakhirnya, bukan pemakaian sesungguhnya.
	sessionTouchEvery = time.Minute

	maxUserAgentLen = 300
)

// CreateSession mencatat sesi baru untuk userID lalu mengeluarkan sesi lama
// yang melebihi batas.
func CreateSession(userID string, r *http.Request) (model.Session, error) {
	t := Now().UTC()
	// UUID v7 naik berurutan menurut waktu pembuatan (juga di dalam milidetik yang sama), sehingga _id menjadi
	// pemutus seri yang benar bila last_seen_at dan created_at sama (MongoDB menyimpan waktu sampai milidetik).
	id, err := uuid.NewV7()
	if err != nil {
		return model.Session{}, err
	}
	s := model.Session{
		ID: id.String(), UserID: userID,
		CreatedAt: t, LastSeenAt: t, ExpiresAt: t.Add(config.TokenExpiry),
	}
	if r != nil {
		s.IP = ClientIP(r)
		ua := []rune(r.UserAgent())
		if len(ua) > maxUserAgentLen {
			ua = ua[:maxUserAgentLen]
		}
		s.UserAgent = string(ua)
	}
	if err := InsertOneDoc(model.CollSessions, s); err != nil {
		return model.Session{}, err
	}
	if err := evictOldSessions(userID, t); err != nil {
		// Sesi baru sudah sah; kelebihan sesi dirapikan pada login berikutnya.
		log.Printf("[sesi] rapikan (user=%s): %v", userID, err)
	}
	return s, nil
}

// evictOldSessions menghapus sesi di luar MaxSessions yang terakhir dipakai.
// Aman dijalankan bersamaan: tiap pemanggil hanya menghapus sesi yang di luar
// batas menurut pembacaannya sendiri, jadi yang tersisa tidak pernah kurang
// dari batas karena pemanggil lain.
func evictOldSessions(userID string, t time.Time) error {
	old, err := GetAllDocs[model.Session](model.CollSessions, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "last_seen_at", Value: -1}, {Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}).SetSkip(MaxSessions))
	if err != nil || len(old) == 0 {
		return err
	}
	ids := make([]string, 0, len(old))
	live := 0
	for _, s := range old {
		ids = append(ids, s.ID)
		if s.ExpiresAt.After(t) {
			live++
		}
	}
	n, err := DeleteManyDocs(model.CollSessions, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return err
	}
	// Hanya sesi yang masih berlaku yang dihitung sebagai "tergeser": itulah
	// tanda akun dipakai di lebih banyak perangkat daripada batasnya.
	if live > int(n) {
		live = int(n)
	}
	if live > 0 {
		_, err = UpdateOneRaw(model.CollUsers, bson.M{"_id": userID}, bson.M{
			"$inc": bson.M{"sessions_evicted": live},
			"$set": bson.M{"last_evicted_at": t},
		})
	}
	return err
}

// GetSession mengambil sesi milik userID; ErrNoDocument bila sudah tidak ada.
func GetSession(id, userID string) (model.Session, error) {
	return GetOneDoc[model.Session](model.CollSessions, bson.M{"_id": id, "user_id": userID})
}

// TouchSession memperbarui "terakhir aktif" bila sudah cukup lama. Kegagalan
// tidak menggagalkan permintaan.
func TouchSession(s *model.Session) {
	t := Now().UTC()
	if t.Sub(s.LastSeenAt) < sessionTouchEvery {
		return
	}
	if _, err := UpdateOneRaw(model.CollSessions, bson.M{"_id": s.ID}, bson.M{"$set": bson.M{"last_seen_at": t}}); err != nil {
		log.Printf("[sesi] catat aktif: %v", err)
	}
}

// ListSessions = sesi akun, yang terakhir aktif lebih dulu.
func ListSessions(userID string) ([]model.Session, error) {
	return GetAllDocs[model.Session](model.CollSessions, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "last_seen_at", Value: -1}, {Key: "_id", Value: 1}}))
}

// DeleteSession mengakhiri satu sesi (logout).
func DeleteSession(id, userID string) error {
	_, err := DeleteOneDoc(model.CollSessions, bson.M{"_id": id, "user_id": userID})
	return err
}

// DeleteUserSessions mengeluarkan akun dari semua perangkat.
func DeleteUserSessions(userID string) (int64, error) {
	return DeleteManyDocs(model.CollSessions, bson.M{"user_id": userID})
}
