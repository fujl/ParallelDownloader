package request

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"parallel.downloader.com/entity"
)

func TestHttpRequestAppliesHeadersAndRange(t *testing.T) {
	var gotRange, gotAuth, gotEncoding string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRange = r.Header.Get("Range")
		gotAuth = r.Header.Get("Authorization")
		gotEncoding = r.Header.Get("Accept-Encoding")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target:   srv.URL + "/file.bin",
		Timeout:  30,
		ProxyEnv: "off",
		Headers:  map[string]string{"Authorization": "Bearer token"},
	}}
	resp, err := HttpRequest(context.Background(), d, HTTP_METHOD_GET, "bytes=0-9")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if gotRange != "bytes=0-9" {
		t.Errorf("Range = %q", gotRange)
	}
	if gotAuth != "Bearer token" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotEncoding != "identity" {
		t.Errorf("Accept-Encoding = %q, want identity", gotEncoding)
	}
}

func TestHttpRequestKeepsUserAcceptEncoding(t *testing.T) {
	var gotEncoding string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEncoding = r.Header.Get("Accept-Encoding")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target:   srv.URL + "/file.bin",
		Timeout:  30,
		ProxyEnv: "off",
		Headers:  map[string]string{"Accept-Encoding": "gzip"},
	}}
	resp, err := HttpRequest(context.Background(), d, HTTP_METHOD_GET, "")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if gotEncoding != "gzip" {
		t.Errorf("Accept-Encoding = %q, want gzip", gotEncoding)
	}
}

func TestHttpRequestNilContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target: srv.URL, Timeout: 30, ProxyEnv: "off",
	}}
	//nolint:staticcheck // nil context is explicitly supported by HttpRequest.
	resp, err := HttpRequest(nil, d, HTTP_METHOD_GET, "")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestHttpRequestErrors(t *testing.T) {
	// Invalid target URL.
	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{Target: "://bad", Timeout: 30}}
	if _, err := HttpRequest(context.Background(), d, HTTP_METHOD_GET, ""); err == nil {
		t.Error("expected error for invalid url")
	}

	// Invalid method.
	d = &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{Target: "http://example.com", Timeout: 30}}
	if _, err := HttpRequest(context.Background(), d, HttpMethod("BAD METHOD"), ""); err == nil {
		t.Error("expected error for invalid method")
	}

	// Client creation error (invalid proxy).
	d = &entity.Downloader{
		DownloadCmdParam: entity.DownloadCmdParam{Target: "http://example.com", Timeout: 30},
		Option:           entity.DownloadOption{ProxyHost: "://bad"},
	}
	if _, err := HttpRequest(context.Background(), d, HTTP_METHOD_GET, ""); err == nil {
		t.Error("expected error for invalid proxy")
	}
}
