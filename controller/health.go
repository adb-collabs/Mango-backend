package controller

import (
	"net/http"

	"crlpoksi.local/gocroot/crl"
	"crlpoksi.local/gocroot/helper"
)

// Health — GET /. Selalu 200 selama proses hidup; keadaan DB dan instrumen dilaporkan di badan.
func Health(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{"status": "ok", "service": "mango"}
	if _, err := helper.DB(); err != nil {
		resp["db"] = "tidak tersedia"
	} else {
		resp["db"] = "ok"
	}
	if in, err := crl.Get(); err != nil {
		resp["instrumen"] = "galat"
	} else {
		resp["instrumen"] = "ok"
		resp["versi_aturan"] = in.VersiAturan
	}
	helper.WriteJSON(w, http.StatusOK, resp)
}

func NotFound(w http.ResponseWriter, r *http.Request) {
	helper.WriteError(w, http.StatusNotFound, "endpoint tidak ditemukan")
}
