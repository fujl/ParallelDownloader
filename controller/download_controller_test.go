package controller

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"parallel.downloader.com/entity"
)

func newDownloadServer(t *testing.T, body []byte, supportRange bool, failOnce bool) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	failed := make(map[string]bool)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if failOnce && rng != "bytes=0-0" {
			mu.Lock()
			alreadyFailed := failed[rng]
			failed[rng] = true
			mu.Unlock()
			if !alreadyFailed {
				http.Error(w, "temporary failure", http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Disposition", `attachment; filename="server-name.bin"`)
		if supportRange && strings.HasPrefix(rng, "bytes=") {
			parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end, _ := strconv.ParseInt(parts[1], 10, 64)
			if end >= int64(len(body)) {
				end = int64(len(body)) - 1
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(body[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		w.Write(body)
	}))
}

func newTestDownloader(target, out string) *entity.Downloader {
	return &entity.Downloader{
		DownloadCmdParam: entity.DownloadCmdParam{
			Target:     target,
			Out:        out,
			Concurrent: 4,
			Block:      16 * 1024,
			RetryTimes: 3,
			Timeout:    30,
			ProxyEnv:   "off",
		},
	}
}

func TestDownloadWithRangeAndRetry(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 10*1024) // 160KB
	srv := newDownloadServer(t, body, true, true)
	defer srv.Close()

	outDir := t.TempDir()
	d := newTestDownloader(srv.URL+"/original.bin", outDir)
	if err := Download(context.Background(), d); err != nil {
		t.Fatal(err)
	}

	if !d.SupportPartial {
		t.Fatal("expected partial support")
	}
	if d.Option.SaveName != "server-name.bin" {
		t.Fatalf("unexpected save name %q", d.Option.SaveName)
	}
	got, err := os.ReadFile(filepath.Join(outDir, "server-name.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch: got %d bytes want %d", len(got), len(body))
	}
	for i := range d.Queue {
		if d.GetQueueType(i) != entity.QUEUE_TYPE_FINISH {
			t.Errorf("block %d not finished: %v", i, d.GetQueueType(i))
		}
	}
}

func TestDownloadWithoutRangeSupport(t *testing.T) {
	body := bytes.Repeat([]byte("single-stream-"), 2048)
	srv := newDownloadServer(t, body, false, false)
	defer srv.Close()

	outFile := filepath.Join(t.TempDir(), "explicit.bin")
	d := newTestDownloader(srv.URL+"/original.bin", outFile)
	if err := Download(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if d.SupportPartial {
		t.Fatal("expected single stream fallback")
	}
	if d.Option.SaveName != "explicit.bin" {
		t.Fatalf("explicit name should be kept, got %q", d.Option.SaveName)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch: got %d bytes want %d", len(got), len(body))
	}
}

func TestDownloadFailsOnServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	d := newTestDownloader(srv.URL+"/file.bin", t.TempDir())
	if err := Download(context.Background(), d); err == nil {
		t.Fatal("expected error on HTTP 500")
	}
}

func TestDownloadEmptyFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			w.Header().Set("Content-Range", "bytes */0")
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	outFile := filepath.Join(t.TempDir(), "empty.bin")
	d := newTestDownloader(srv.URL+"/empty.bin", outFile)
	if err := Download(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatalf("expected empty file, got %d bytes", info.Size())
	}
}

func TestDownloadClampsZeroConcurrent(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 8*1024)
	srv := newDownloadServer(t, body, true, false)
	defer srv.Close()

	outFile := filepath.Join(t.TempDir(), "zero-concurrent.bin")
	d := newTestDownloader(srv.URL+"/file.bin", outFile)
	d.Concurrent = 0
	if err := Download(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch: got %d bytes want %d", len(got), len(body))
	}
}

func TestDownloadRejectsMismatchedContentRange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", "bytes 0-0/100")
			w.Header().Set("Content-Length", "1")
			w.WriteHeader(http.StatusPartialContent)
			w.Write([]byte("a"))
			return
		}
		// Wrong start offset: claims bytes 10-10 instead of the requested block.
		w.Header().Set("Content-Range", "bytes 10-10/100")
		w.Header().Set("Content-Length", "1")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte("b"))
	}))
	defer srv.Close()

	d := newTestDownloader(srv.URL+"/file.bin", t.TempDir())
	d.RetryTimes = 1
	if err := Download(context.Background(), d); err == nil {
		t.Fatal("expected error for mismatched Content-Range")
	}
}

func TestDownloadPreloadError(t *testing.T) {
	d := newTestDownloader("http://example.com/file.bin", filepath.Join(t.TempDir(), "missing", "x.bin"))
	// nil context is supported and covers the default-context branch.
	if err := Download(nil, d); err == nil {
		t.Fatal("expected preload error for missing output dir")
	}
}

func TestDownloadBuildQueueError(t *testing.T) {
	body := bytes.Repeat([]byte("a"), 32)
	srv := newDownloadServer(t, body, true, false)
	defer srv.Close()

	d := newTestDownloader(srv.URL+"/file.bin", filepath.Join(t.TempDir(), "x.bin"))
	d.Block = 0
	if err := Download(context.Background(), d); err == nil {
		t.Fatal("expected error for invalid block size")
	}
}

func TestDownloadPrepareFileError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="conflict"`)
		if r.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", "bytes 0-0/10")
			w.Header().Set("Content-Length", "1")
			w.WriteHeader(http.StatusPartialContent)
			w.Write([]byte("a"))
			return
		}
		w.Header().Set("Content-Range", "bytes 0-9/10")
		w.Header().Set("Content-Length", "10")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte("0123456789"))
	}))
	defer srv.Close()

	outDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(outDir, "conflict"), 0755); err != nil {
		t.Fatal(err)
	}
	d := newTestDownloader(srv.URL+"/file.bin", outDir)
	if err := Download(context.Background(), d); err == nil {
		t.Fatal("expected PrepareFile error when save name collides with a directory")
	}
}

func TestDownloadCanceledContext(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", "bytes 0-0/1000")
			w.Header().Set("Content-Length", "1")
			w.WriteHeader(http.StatusPartialContent)
			w.Write([]byte("a"))
			return
		}
		w.Header().Set("Content-Range", "bytes 0-999/1000")
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte("a"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		once.Do(func() { close(started) })
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	outFile := filepath.Join(t.TempDir(), "cancel.bin")
	d := newTestDownloader(srv.URL+"/file.bin", outFile)
	d.Block = 1024
	d.RetryTimes = 100

	errCh := make(chan error, 1)
	go func() { errCh <- Download(ctx, d) }()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("block request did not start")
	}
	cancel()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected error after context cancel")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Download did not return after cancel")
	}
}

func TestDownloadPreCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	d := newTestDownloader("http://127.0.0.1:1/file.bin", filepath.Join(t.TempDir(), "x.bin"))
	if err := Download(ctx, d); err == nil {
		t.Fatal("expected error for canceled context")
	}
}

func TestDownloadFailsWhenRangedRequestReturns200(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 64*1024)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 && r.Header.Get("Range") == "bytes=0-0" {
			// Probe succeeds and reports a 64KB partial-capable file.
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(body)))
			w.Header().Set("Content-Length", "1")
			w.WriteHeader(http.StatusPartialContent)
			w.Write(body[:1])
			return
		}
		// Block requests are answered with 200 instead of 206.
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		w.Write(body)
	}))
	defer srv.Close()

	d := newTestDownloader(srv.URL+"/file.bin", t.TempDir())
	if err := Download(context.Background(), d); err == nil {
		t.Fatal("expected error when ranged request returns 200")
	}
}
