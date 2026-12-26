// seed-admin membuat akun superadmin pertama.
//
//	go run ./tools/seed-admin --email admin@contoh.id --name "Nama Admin"
//	go run ./tools/seed-admin --email peserta@contoh.id --promote
//
// Koneksi memakai env MONGOSTRING dan MONGODB_NAME (dari .env bila ada).
// Kata sandi dibaca dari prompt tanpa gema (atau dari stdin bila bukan terminal);
// tidak pernah lewat argumen perintah supaya tidak tersimpan di riwayat shell.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"syscall"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/helper"
	"github.com/joho/godotenv"
	"golang.org/x/term"
)

func main() {
	email := flag.String("email", "", "email superadmin (wajib)")
	name := flag.String("name", "", "nama tampil (bawaan: Administrator)")
	promote := flag.Bool("promote", false, "jadikan akun yang sudah ada sebagai superadmin")
	flag.Parse()
	if *email == "" {
		fmt.Fprintln(os.Stderr, "wajib: --email")
		os.Exit(2)
	}

	_ = godotenv.Load()
	config.SetEnv()
	if config.MongoString == "" {
		fmt.Fprintln(os.Stderr, "MONGOSTRING belum diisi")
		os.Exit(2)
	}
	defer helper.CloseDB(context.Background())

	pw, err := readPassword()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gagal membaca kata sandi:", err)
		os.Exit(2)
	}
	created, err := helper.SeedAdmin(*email, *name, pw, *promote)
	switch {
	case err != nil:
		fmt.Fprintln(os.Stderr, "gagal:", err)
		os.Exit(1)
	case created:
		fmt.Printf("superadmin dibuat: %s (db: %s)\n", strings.ToLower(*email), config.MongoDBName)
	case *promote:
		fmt.Printf("akun dijadikan superadmin: %s\n", strings.ToLower(*email))
	default:
		fmt.Printf("sudah superadmin aktif, tidak ada perubahan: %s\n", strings.ToLower(*email))
	}
}

func readPassword() (string, error) {
	fd := int(syscall.Stdin)
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "Kata sandi (8-72 karakter): ")
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("stdin kosong")
	}
	return strings.TrimRight(line, "\r\n"), nil
}
