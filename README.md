# Mango: backend

API untuk Mango, Instrumen Penilaian Collaboration Readiness Level (CRL) Pusat Riset ADB Collaboration Centre (ACC).
Go `net/http` bergaya GoCroot, MongoDB, dan Google Cloud Functions gen2. Frontend ada di repo `Mango-frontend`.

## Struktur

```
main.go            entri GCF (fungsi HTTP terdaftar di init(), entry point "WebHook")
run/               server lokal
config/            env, validasi, CORS
crl/               instrumen.json (di-embed) dan mesin hitung TRL dan IRL self-declare
helper/            MongoDB, PASETO, middleware, throttle, email
model/             struct data
controller/        logika endpoint
route/             dispatcher per awalan path
testutil/          lingkungan uji integrasi
tools/             genkeys, seed-admin
```

## Instrumen

`crl/instrumen.json` (Versi 3) memuat petunjuk, arti capaian, butir identitas dan modalitas, indikator TRL dan IRL
beserta pilihan jawabannya, empat dimensi kesiapan kolaborasi, dan tingkat CRL beserta acuan TRL dan IRL-nya. Berkas ini
dibangkitkan dari sumber yang sama dengan dokumen instrumen (`scripts/build_instrumen_json_v3.py`) dan tidak disunting
langsung. Setiap capaian disimpan sebagai persen dari pilihan yang dipilih.

Aturan hitung:

- Rata-rata suatu tingkat TRL atau IRL adalah rata-rata capaian seluruh indikator dalam satu daftar; indikator yang tidak
  diisi dihitung 0. Setiap tingkat memakai rata-rata yang lebih tinggi di antara daftar teknologi dan produk serta daftar
  padanannya.
- Tingkat 1 dan 3 tercapai bila rata-ratanya minimal 80; tingkat 2 juga memerlukan tingkat 1; tingkat 4 sampai 9 juga
  memerlukan dua tingkat di bawahnya.

TRL dan IRL hasil hitung adalah pernyataan Pusat Riset sendiri (self-declare) dan disimpan bersama versi aturannya saat
formulir dikirim. CRL tidak dihitung: Dir ACC atau Superadmin memeriksa ulang TRL dan IRL, lalu menyimpan penetapan
(`PUT /admin/crl/:id/penetapan`) berisi TRL dan IRL terverifikasi, catatan pemeriksaan, pertimbangan empat dimensi, dan
satu tingkat CRL. Pusat Riset melihat penetapan tanpa pertimbangan dimensi.

## Menjalankan lokal

```bash
docker compose up -d                       # MongoDB di 127.0.0.1:27017
cp .env.example .env
go run ./tools/genkeys                     # tempel keluarannya ke .env
go run ./tools/seed-admin --email admin@contoh.id --name "Admin"   # superadmin pertama; kata sandi lewat prompt
go run ./run                               # http://localhost:8080
```

`.env` tidak di-commit. `go test` dan uji peramban tidak membaca `.env`; keduanya memakai `TEST_MONGOSTRING`
(bawaan `mongodb://localhost:27018`). `config.Validate()` menolak start bila variabel wajib kosong.

## Uji

```bash
mongod --dbpath <folder sementara> --port 27018
go vet ./... && go test ./... -count=1
REQUIRE_MONGO=1 go test ./...              # gagal (bukan dilewati) bila MongoDB tak terjangkau
```

Uji integrasi memakai database unik per tes dan lewat `route.URL` (tanpa jaringan).

## Deploy

`.github/workflows/main.yml` menjalankan uji lalu `gcloud functions deploy` (gen2). Selama variabel repo `GCF_NAME`
kosong, job deploy dilewati.

- Secret repo: `MONGOSTRING`, `MONGODB_NAME`, `PASETO_PRIVATE_KEY`, `PASETO_PUBLIC_KEY`, dan opsional `GOOGLE_CLIENT_ID`,
  `BREVO_API_KEY`. Pasangan kunci PASETO dibuat dengan `go run ./tools/genkeys`. Nilai rahasia tidak boleh memuat
  karakter `|`.
- Workload Identity Federation: secret repo `GCP_WIF_PROVIDER` dan `GCP_WIF_SA`.
- Variabel repo: `GCF_NAME`, `GCF_REGION`, `GCP_PROJECT`, `GCF_RUNTIME_SA`, `GCF_BUILD_SA`, `ALLOWED_ORIGINS` (origin
  tanpa path), `FRONTEND_BASE_URL` (boleh memuat path), `MAIL_SENDER_EMAIL`, `MAIL_SENDER_NAME`.
- Akses publik fungsi (`allUsers` pada `roles/run.invoker`) diberikan sekali secara manual.
- Daftar akses jaringan MongoDB Atlas harus mengizinkan alamat keluar fungsi.

## Rute

| Kelompok | Rute |
|---|---|
| Publik | `GET /`, `POST /register`, `/login`, `/auth/google`, `/auth/forgot-password`, `/auth/reset-password`, `GET\|POST /logout`, `GET /instrumen` |
| Pengguna | `GET /me`, `POST /me/profile`, `POST /api/enroll`, `GET /api/enrollments` |
| Pusat Riset | `GET /asesmen/saya`, `PUT /asesmen/saya`, `POST /asesmen/saya/kirim` |
| Dir ACC dan Superadmin | `/admin/dashboard` (Dir ACC hanya angka formulir dan Pusat Riset), `/admin/crl`, `/admin/crl.csv`, `/admin/crl/:id`, `PUT /admin/crl/:id/penetapan`, `PUT /admin/crl/:id/masukan` |
| Superadmin | `/admin/users`, `/admin/users/:id` (+ `toggle-active`, `revoke-sessions`, `change-role`), `/admin/invite-codes` (+ `:id/toggle`, `PATCH :id`), `/admin/enrollments` (+ `:id/approve`, `:id/revoke`), `/admin/poksi` |

Autentikasi lewat header `Authorization: Bearer <token PASETO V4 public>`.

Peran akun: `user` (pengurus Pusat Riset), `diracc` (Dir ACC: rekap CRL, isian, CSV, penetapan CRL, dan masukan), dan `superadmin` (seluruh panel ACC). Pendaftaran selalu membuat `user`; Superadmin mengubah peran lewat `change-role`. Akun berperan lama `admin` diubah menjadi `superadmin` saat koneksi database dibuka.
