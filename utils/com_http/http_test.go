package com_http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPOption(t *testing.T) {
	setting := &config{
		headers: make(map[string]string),
		close:   false,
	}

	options := []Option{
		WithHeader("Content-Type", "application/x-www-form-urlencoded"),
		WithClose(),
	}

	for _, f := range options {
		f(setting)
	}

	if !setting.close || len(setting.headers) != 1 || setting.headers["Content-Type"] != "application/x-www-form-urlencoded" || setting.cookies != nil {
		t.Fatalf("unexpected HTTP options: %+v", setting)
	}
}

func TestClientTrust(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer srv.Close()
	if resp, err := Get(t.Context(), srv.URL); err == nil {
		resp.Body.Close()
		t.Fatal("unexpected trust for test CA")
	}
	resp, err := NewHTTPClient(srv.Client()).Do(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || string(data) != "ok" {
		t.Fatal(err, string(data))
	}
}
