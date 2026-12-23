// Server pengembangan lokal (pola gocroot/gcp/run).
//
//	go run ./run   # http://localhost:8080
package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/route"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load() // hanya lokal; di GCF env diisi saat deploy
	config.SetEnv()
	if err := config.Validate(); err != nil {
		log.Fatalf("[run] %v (salin .env.example ke .env dan isi)", err)
	}
	defer helper.CloseDB(context.Background())

	srv := &http.Server{
		Addr:              ":" + config.Port,
		Handler:           http.HandlerFunc(route.URL),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	log.Printf("server lokal: http://localhost:%s", config.Port)
	log.Fatal(srv.ListenAndServe())
}
