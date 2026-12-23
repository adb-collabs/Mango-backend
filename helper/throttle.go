package helper

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"crlpoksi.local/gocroot/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Pembatas laju untuk jalur autentikasi (login, register, reset, SSO).
//
// Satu aturan = satu kunci + batas hitungan dalam satu jendela waktu. Hitungan
// disimpan di koleksi auth_throttle dengan indeks TTL pada expires_at, jadi
// dokumen kedaluwarsa hilang sendiri. Subjek (email, IP) di-hash agar koleksi
// tidak menyimpan email mentah.

// Now dapat diganti di uji.
var Now = time.Now

type ThrottleRule struct {
	Key    string
	Limit  int
	Window time.Duration
}

type throttleDoc struct {
	ID          string    `bson:"_id"`
	Count       int       `bson:"count"`
	WindowStart time.Time `bson:"window_start"`
	ExpiresAt   time.Time `bson:"expires_at"`
}

// ThrottleKey membentuk kunci dari lingkup (mis. "login"), jenis (mis. "email"), dan subjek.
func ThrottleKey(scope, kind, subject string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(subject))))
	return scope + "|" + kind + "|" + hex.EncodeToString(sum[:16])
}

// Throttled menjawab apakah salah satu aturan sudah mencapai batasnya dalam jendela aktif.
func Throttled(rules ...ThrottleRule) (bool, error) {
	now := Now().UTC()
	for _, r := range rules {
		d, err := GetOneDoc[throttleDoc](model.CollAuthThrottle, bson.M{
			"_id": r.Key, "expires_at": bson.M{"$gt": now},
		})
		if errors.Is(err, ErrNoDocument) {
			continue
		}
		if err != nil {
			return false, err
		}
		if d.Count >= r.Limit {
			return true, nil
		}
	}
	return false, nil
}

// ThrottleHit menambah hitungan semua aturan (membuka jendela baru bila belum ada atau sudah habis).
func ThrottleHit(rules ...ThrottleRule) error {
	for _, r := range rules {
		if err := hitOne(r); err != nil {
			return err
		}
	}
	return nil
}

func hitOne(r ThrottleRule) error {
	now := Now().UTC()
	matched, err := UpdateOneRaw(model.CollAuthThrottle,
		bson.M{"_id": r.Key, "expires_at": bson.M{"$gt": now}},
		bson.M{"$inc": bson.M{"count": 1}})
	if err != nil {
		return err
	}
	if matched > 0 {
		return nil
	}
	// Jendela baru. ReplaceOne+upsert menimpa dokumen lama yang sudah habis
	// tetapi belum dihapus monitor TTL.
	c, err := coll(model.CollAuthThrottle)
	if err != nil {
		return err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	_, err = c.ReplaceOne(ctx, bson.M{"_id": r.Key}, throttleDoc{
		ID: r.Key, Count: 1, WindowStart: now, ExpiresAt: now.Add(r.Window),
	}, options.Replace().SetUpsert(true))
	if err != nil && mongo.IsDuplicateKeyError(err) {
		// Balapan dengan permintaan lain yang membuka jendela yang sama.
		_, err = UpdateOneRaw(model.CollAuthThrottle, bson.M{"_id": r.Key}, bson.M{"$inc": bson.M{"count": 1}})
	}
	return err
}

// ThrottleClear menghapus hitungan (mis. setelah login berhasil).
func ThrottleClear(keys ...string) {
	for _, k := range keys {
		_, _ = DeleteOneDoc(model.CollAuthThrottle, bson.M{"_id": k})
	}
}
