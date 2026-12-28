package request

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"parallel.downloader.com/entity"
)

func TestParseContentRange(t *testing.T) {
	start, end, total, err := ParseContentRange("bytes 0-0/12345")
	if err != nil || start != 0 || end != 0 || total != 12345 {
		t.Fatalf("got (%d, %d, %d, %v)", start, end, total, err)
	}

	_, _, total, err = ParseContentRange("bytes 10-20/*")
	if err != nil || total != -1 {
		t.Fatalf("got total=%d err=%v", total, err)
	}

	for _, bad := range []string{"", "items 0-0/10", "bytes 5-2/10", "bytes 0-10/10", "bytes a-b/c", "bytes 0-0", "bytes 0-0/abc", "bytes -1-0/10"} {
		if _, _, _, err := ParseContentRange(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestParseUnsatisfiedRangeTotal(t *testing.T) {
	total, err := ParseUnsatisfiedRangeTotal("bytes */0")
	if err != nil || total != 0 {
		t.Fatalf("got (%d, %v)", total, err)
	}
	total, err = ParseUnsatisfiedRangeTotal("bytes */123")
	if err != nil || total != 123 {
		t.Fatalf("got (%d, %v)", total, err)
	}
	for _, bad := range []string{"", "bytes 0-0/10", "bytes */-1", "bytes */abc", "items */0"} {
		if _, err := ParseUnsatisfiedRangeTotal(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestCheckEmptyFileReturns416(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes */0")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target: srv.URL + "/empty.bin", Timeout: 30, ProxyEnv: "off",
	}}
	if err := CheckFileSupportPartialAndFileName(d, context.Background()); err != nil {
		t.Fatal(err)
	}
	if d.Size != 0 {
		t.Fatalf("expected size 0, got %d", d.Size)
	}
}

func TestCheckEmptyFileReturns200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target: srv.URL + "/empty.bin", Timeout: 30, ProxyEnv: "off",
	}}
	if err := CheckFileSupportPartialAndFileName(d, context.Background()); err != nil {
		t.Fatal(err)
	}
	if d.Size != 0 || d.SupportPartial {
		t.Fatalf("got size=%d partial=%v", d.Size, d.SupportPartial)
	}
}

func newProbeServer(t *testing.T, body []byte, supportRange bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="from-header.bin"`)
		rng := r.Header.Get("Range")
		if supportRange && strings.HasPrefix(rng, "bytes=") {
			parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
			start, _ := strconv.Atoi(parts[0])
			end, _ := strconv.Atoi(parts[1])
			if end >= len(body) {
				end = len(body) - 1
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
			w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(body[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		w.Write(body)
	}))
}

func TestCheckFileSupportPartialAndFileName(t *testing.T) {
	body := []byte("0123456789")
	srv := newProbeServer(t, body, true)
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target: srv.URL + "/file.bin", Timeout: 30, ProxyEnv: "off",
	}}
	if err := CheckFileSupportPartialAndFileName(d, context.Background()); err != nil {
		t.Fatal(err)
	}
	if !d.SupportPartial || d.Size != int64(len(body)) {
		t.Fatalf("got partial=%v size=%d", d.SupportPartial, d.Size)
	}
	if d.Option.SaveName != "from-header.bin" {
		t.Fatalf("unexpected save name %q", d.Option.SaveName)
	}
}

func TestCheckFileSupportErrorBranches(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "server error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
		},
		{
			name: "partial content without content-range",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", "1")
				w.WriteHeader(http.StatusPartialContent)
				w.Write([]byte("a"))
			},
		},
		{
			name: "partial content wrong start",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Range", "bytes 5-5/10")
				w.Header().Set("Content-Length", "1")
				w.WriteHeader(http.StatusPartialContent)
				w.Write([]byte("a"))
			},
		},
		{
			name: "partial content unknown total",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Range", "bytes 0-0/*")
				w.Header().Set("Content-Length", "1")
				w.WriteHeader(http.StatusPartialContent)
				w.Write([]byte("a"))
			},
		},
		{
			name: "ok without content-length",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				w.Write([]byte("chunked"))
			},
		},
		{
			name: "range not satisfiable without valid header",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
				Target: srv.URL + "/file.bin", Timeout: 30, ProxyEnv: "off",
			}}
			if err := CheckFileSupportPartialAndFileName(d, context.Background()); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestCheckUnsatisfiedRangeWithNonEmptyTotal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes */123")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target: srv.URL + "/file.bin", Timeout: 30, ProxyEnv: "off",
	}}
	if err := CheckFileSupportPartialAndFileName(d, context.Background()); err != nil {
		t.Fatal(err)
	}
	if d.Size != 123 || d.SupportPartial {
		t.Fatalf("got size=%d partial=%v", d.Size, d.SupportPartial)
	}
}

func TestCheckFileSupportNoRange(t *testing.T) {
	body := []byte("0123456789")
	srv := newProbeServer(t, body, false)
	defer srv.Close()

	d := &entity.Downloader{DownloadCmdParam: entity.DownloadCmdParam{
		Target: srv.URL + "/file.bin", Timeout: 30, ProxyEnv: "off",
	}}
	if err := CheckFileSupportPartialAndFileName(d, context.Background()); err != nil {
		t.Fatal(err)
	}
	if d.SupportPartial || d.Size != int64(len(body)) {
		t.Fatalf("got partial=%v size=%d", d.SupportPartial, d.Size)
	}
}
