package helper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"sync"
	"time"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	defaultTimeout = 10 * time.Second
	connectTimeout = 5 * time.Second

	// retryBackoff: setelah koneksi gagal, request berikutnya dalam rentang ini
	// langsung gagal (tidak menunggu timeout lagi); sesudahnya dicoba ulang.
	retryBackoff = 2 * time.Second
)

// ErrNoDocument = alias agar pemanggil tak perlu mengimpor driver.
var ErrNoDocument = mongo.ErrNoDocuments

// ErrDBUnavailable = DB tidak dapat dijangkau; middleware menerjemahkannya ke 503.
var ErrDBUnavailable = errors.New("database tidak tersedia")

var (
	dbMu     sync.Mutex
	dbConn   *mongo.Database
	lastFail time.Time
	lastErr  error
)

// DB mengembalikan database yang sudah terhubung. Koneksi dibuka lazy pada
// pemanggilan pertama dan dicoba ulang bila sebelumnya gagal (berbeda dari
// SLR, yang hanya mencoba sekali di init()). Indeks dipastikan ada sebelum
// koneksi dianggap siap.
func DB() (*mongo.Database, error) {
	dbMu.Lock()
	defer dbMu.Unlock()

	if dbConn != nil {
		return dbConn, nil
	}
	if lastErr != nil && time.Since(lastFail) < retryBackoff {
		return nil, fmt.Errorf("%w: %v", ErrDBUnavailable, lastErr)
	}

	d, err := connect()
	if err != nil {
		lastFail, lastErr = time.Now(), err
		log.Printf("[db] koneksi gagal: %v", err)
		return nil, fmt.Errorf("%w: %v", ErrDBUnavailable, err)
	}
	dbConn, lastErr = d, nil
	log.Printf("[db] terhubung: %s", config.MongoDBName)
	return dbConn, nil
}

func connect() (*mongo.Database, error) {
	if config.MongoString == "" {
		return nil, errors.New("MONGOSTRING kosong")
	}
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().
		ApplyURI(config.MongoString).
		SetServerSelectionTimeout(connectTimeout).
		SetMaxPoolSize(10))
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}
	d := client.Database(config.MongoDBName)
	if err := EnsureIndexes(ctx, d); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("indeks: %w", err)
	}
	if err := MigrateRoles(ctx, d); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("migrasi peran: %w", err)
	}
	return d, nil
}

// MigrateRoles mengganti peran lama "admin" menjadi superadmin. Idempoten; dipanggil sekali per koneksi baru.
func MigrateRoles(ctx context.Context, d *mongo.Database) error {
	_, err := d.Collection(model.CollUsers).UpdateMany(ctx, bson.M{"role": "admin"}, bson.M{"$set": bson.M{"role": model.RoleSuperadmin}})
	return err
}

// SetDB menyuntikkan database (dipakai uji).
func SetDB(d *mongo.Database) {
	dbMu.Lock()
	defer dbMu.Unlock()
	dbConn, lastErr = d, nil
}

// ResetDB melupakan koneksi (dipakai uji).
func ResetDB() {
	dbMu.Lock()
	defer dbMu.Unlock()
	dbConn, lastErr = nil, nil
	lastFail = time.Time{}
}

// CloseDB menutup koneksi bila ada.
func CloseDB(ctx context.Context) {
	dbMu.Lock()
	defer dbMu.Unlock()
	if dbConn != nil {
		_ = dbConn.Client().Disconnect(ctx)
		dbConn = nil
	}
}

// EnsureIndexes membuat semua indeks yang menjadi dasar keunikan dan TTL.
// Idempoten; dipanggil sekali per koneksi baru.
func EnsureIndexes(ctx context.Context, d *mongo.Database) error {
	type spec struct {
		coll string
		idx  []mongo.IndexModel
	}
	specs := []spec{
		{model.CollUsers, []mongo.IndexModel{
			{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_email")},
			{Keys: bson.D{{Key: "google_sub", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true).SetName("uniq_google_sub")},
			{Keys: bson.D{{Key: "created_at", Value: -1}}, Options: options.Index().SetName("created_at_desc")},
		}},
		{model.CollEnrollments, []mongo.IndexModel{
			{Keys: bson.D{{Key: "user_id", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_user")},
			{Keys: bson.D{{Key: "status", Value: 1}}, Options: options.Index().SetName("status_lookup")},
			{Keys: bson.D{{Key: "poksi_id", Value: 1}}, Options: options.Index().SetName("poksi_lookup")},
		}},
		{model.CollInviteCodes, []mongo.IndexModel{
			{Keys: bson.D{{Key: "code", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_code")},
		}},
		{model.CollResetTokens, []mongo.IndexModel{
			{Keys: bson.D{{Key: "user_id", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_user")},
			{Keys: bson.D{{Key: "token_hash", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_token_hash")},
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0).SetName("ttl_expires")},
		}},
		{model.CollSessions, []mongo.IndexModel{
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("user_created_desc")},
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0).SetName("ttl_expires")},
		}},
		{model.CollPoksi, []mongo.IndexModel{
			{Keys: bson.D{{Key: "nama", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_nama")},
		}},
		{model.CollAsesmen, []mongo.IndexModel{
			{Keys: bson.D{{Key: "poksi_id", Value: 1}, {Key: "periode", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_poksi_periode")},
		}},
		{model.CollAuthThrottle, []mongo.IndexModel{
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0).SetName("ttl_expires")},
		}},
	}
	for _, s := range specs {
		if err := ensureCollIndexes(ctx, d.Collection(s.coll), s.idx); err != nil {
			return fmt.Errorf("%s: %w", s.coll, err)
		}
	}
	return nil
}

// ensureCollIndexes membuat indeks satu koleksi, setelah lebih dulu membuang
// indeks bernama sama yang definisinya sudah berbeda. Tanpa itu, mengubah kunci
// sebuah indeks tanpa mengganti namanya membuat createIndexes galat, dan karena
// Connect membatalkan koneksi saat EnsureIndexes galat, seluruh aplikasi
// kehilangan database sampai indeks lama dibuang dengan tangan.
func ensureCollIndexes(ctx context.Context, c *mongo.Collection, idx []mongo.IndexModel) error {
	cur, err := c.Indexes().List(ctx)
	if err != nil {
		return err
	}
	var ada []struct {
		Name   string `bson:"name"`
		Key    bson.D `bson:"key"`
		Unique bool   `bson:"unique"`
	}
	if err := cur.All(ctx, &ada); err != nil {
		return err
	}
	for _, m := range idx {
		nama, unik := indexNameUnique(m)
		if nama == "" {
			continue
		}
		for _, e := range ada {
			if e.Name != nama {
				continue
			}
			if sameIndexKey(e.Key, m.Keys) && e.Unique == unik {
				break
			}
			if _, err := c.Indexes().DropOne(ctx, nama); err != nil {
				return fmt.Errorf("buang indeks lama %s: %w", nama, err)
			}
			log.Printf("[db] indeks %s.%s berubah definisi: yang lama dibuang lalu dibuat ulang", c.Name(), nama)
			break
		}
	}
	_, err = c.Indexes().CreateMany(ctx, idx)
	return err
}

func indexNameUnique(m mongo.IndexModel) (string, bool) {
	if m.Options == nil {
		return "", false
	}
	nama := ""
	if m.Options.Name != nil {
		nama = *m.Options.Name
	}
	return nama, m.Options.Unique != nil && *m.Options.Unique
}

// sameIndexKey membandingkan kunci indeks beserta urutannya; nilai arah
// disimpan Mongo sebagai int32, sedangkan spesifikasi memakai int.
func sameIndexKey(punya bson.D, mau any) bool {
	spec, ok := mau.(bson.D)
	if !ok || len(punya) != len(spec) {
		return false
	}
	arah := func(v any) (int64, bool) {
		switch n := v.(type) {
		case int:
			return int64(n), true
		case int32:
			return int64(n), true
		case int64:
			return n, true
		}
		return 0, false
	}
	for i := range spec {
		if punya[i].Key != spec[i].Key {
			return false
		}
		a, okA := arah(punya[i].Value)
		b, okB := arah(spec[i].Value)
		if !okA || !okB || a != b {
			return false
		}
	}
	return true
}

func withTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), defaultTimeout)
}

func coll(name string) (*mongo.Collection, error) {
	d, err := DB()
	if err != nil {
		return nil, err
	}
	return d.Collection(name), nil
}

// IsDuplicateKey = galat pelanggaran indeks unik.
func IsDuplicateKey(err error) bool { return mongo.IsDuplicateKeyError(err) }

// GetOneDoc mengambil satu dokumen. Mengembalikan ErrNoDocument bila tak ada.
func GetOneDoc[T any](collName string, filter bson.M) (T, error) {
	var out T
	c, err := coll(collName)
	if err != nil {
		return out, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	err = c.FindOne(ctx, filter).Decode(&out)
	return out, err
}

// GetAllDocs mengambil semua dokumen yang cocok.
func GetAllDocs[T any](collName string, filter bson.M, opts ...*options.FindOptions) ([]T, error) {
	c, err := coll(collName)
	if err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	cur, err := c.Find(ctx, filter, opts...)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []T{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func InsertOneDoc(collName string, doc any) error {
	c, err := coll(collName)
	if err != nil {
		return err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	_, err = c.InsertOne(ctx, doc)
	return err
}

// UpdateOneDoc menerapkan $set pada satu dokumen; ErrNoDocument bila tak ada yang cocok.
func UpdateOneDoc(collName string, filter bson.M, set bson.M) error {
	c, err := coll(collName)
	if err != nil {
		return err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	res, err := c.UpdateOne(ctx, filter, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNoDocument
	}
	return nil
}

// UpdateOneRaw menerapkan dokumen update apa adanya ($set, $inc, $unset, ...).
func UpdateOneRaw(collName string, filter bson.M, update bson.M) (matched int64, err error) {
	c, err := coll(collName)
	if err != nil {
		return 0, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	res, err := c.UpdateOne(ctx, filter, update)
	if err != nil {
		return 0, err
	}
	return res.MatchedCount, nil
}

// UpsertOneDoc: $set semua field kecuali _id, dan $setOnInsert untuk _id.
func UpsertOneDoc(collName string, filter bson.M, doc bson.M) error {
	c, err := coll(collName)
	if err != nil {
		return err
	}
	set := bson.M{}
	var id any
	for k, v := range doc {
		if k == "_id" {
			id = v
			continue
		}
		set[k] = v
	}
	update := bson.M{}
	if len(set) > 0 {
		update["$set"] = set
	}
	if id != nil {
		update["$setOnInsert"] = bson.M{"_id": id}
	}
	ctx, cancel := withTimeout()
	defer cancel()
	_, err = c.UpdateOne(ctx, filter, update, options.Update().SetUpsert(true))
	return err
}

// DeleteOneDoc menghapus satu dokumen dan mengembalikan jumlah yang terhapus.
func DeleteOneDoc(collName string, filter bson.M) (int64, error) {
	c, err := coll(collName)
	if err != nil {
		return 0, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	res, err := c.DeleteOne(ctx, filter)
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

func DeleteManyDocs(collName string, filter bson.M) (int64, error) {
	c, err := coll(collName)
	if err != nil {
		return 0, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	res, err := c.DeleteMany(ctx, filter)
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

func CountDocs(collName string, filter bson.M) (int64, error) {
	c, err := coll(collName)
	if err != nil {
		return 0, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	return c.CountDocuments(ctx, filter)
}

// AggregateDocs menjalankan pipeline agregasi.
func AggregateDocs[T any](collName string, pipeline any) ([]T, error) {
	c, err := coll(collName)
	if err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	cur, err := c.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []T{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FindOneAndUpdateDoc: ubah satu dokumen secara atomik lalu kembalikan versi sesudahnya.
// ErrNoDocument bila tak ada yang cocok dengan filter.
func FindOneAndUpdateDoc[T any](collName string, filter bson.M, update bson.M) (T, error) {
	var out T
	c, err := coll(collName)
	if err != nil {
		return out, err
	}
	ctx, cancel := withTimeout()
	defer cancel()
	err = c.FindOneAndUpdate(ctx, filter, update,
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&out)
	return out, err
}

// ── Paginasi (server-side) ──────────────────────────────────

const (
	DefaultPageSize = 50
	MaxPageSize     = 200
)

type PageParams struct {
	Page  int
	Limit int
}

func ReadPageParams(q url.Values) PageParams {
	p := PageParams{Page: 1, Limit: DefaultPageSize}
	if n, err := strconv.Atoi(q.Get("page")); err == nil && n > 0 {
		p.Page = n
	}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		p.Limit = n
	}
	if p.Limit > MaxPageSize {
		p.Limit = MaxPageSize
	}
	return p
}

func (p PageParams) Skip() int64 { return int64((p.Page - 1) * p.Limit) }

func (p PageParams) TotalPages(total int64) int {
	if total <= 0 {
		return 0
	}
	return int((total + int64(p.Limit) - 1) / int64(p.Limit))
}

func (p PageParams) Meta(total int64) map[string]any {
	return map[string]any{"page": p.Page, "limit": p.Limit, "total": total, "total_pages": p.TotalPages(total)}
}
