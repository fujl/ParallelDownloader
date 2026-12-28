package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"parallel.downloader.com/entity"
)

func TestExecCmdParsesFlags(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{
		"ParallelDownloader",
		"--url", "http://example.com/file.bin",
		"--out", "./",
		"--concurrent", "4",
		"--block", "1024",
		"--header", "Authorization: Bearer token",
		"--header", "X-Test:value",
	}

	dcp := new(entity.DownloadCmdParam)
	if err := dcp.ExecCmd(); err != nil {
		t.Fatalf("ExecCmd failed: %v", err)
	}
	if dcp.Target != "http://example.com/file.bin" {
		t.Errorf("unexpected target %q", dcp.Target)
	}
	if dcp.Concurrent != 4 || dcp.Block != 1024 {
		t.Errorf("unexpected concurrent/block: %d/%d", dcp.Concurrent, dcp.Block)
	}
	if dcp.Headers["Authorization"] != "Bearer token" || dcp.Headers["X-Test"] != "value" {
		t.Errorf("unexpected headers: %v", dcp.Headers)
	}
}

func TestExecCmdWithoutHeaderFlag(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"ParallelDownloader", "-u", "http://example.com/file.bin"}
	dcp := new(entity.DownloadCmdParam)
	if err := dcp.ExecCmd(); err != nil {
		t.Fatalf("ExecCmd without --header failed: %v", err)
	}
	if len(dcp.Headers) != 0 {
		t.Errorf("expected no headers, got %v", dcp.Headers)
	}
}

func TestExecCmdHelpAndVersion(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	for _, flag := range []string{"--help", "--version"} {
		os.Args = []string{"ParallelDownloader", flag}
		dcp := new(entity.DownloadCmdParam)
		if err := dcp.ExecCmd(); err != nil {
			t.Fatalf("%s should not fail: %v", flag, err)
		}
		if dcp.Executed() {
			t.Fatalf("%s should not execute the download action", flag)
		}
	}
}

func TestExecCmdEmptyUrlFails(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"ParallelDownloader", "--url", ""}
	dcp := new(entity.DownloadCmdParam)
	if err := dcp.ExecCmd(); err == nil {
		t.Fatal("expected error for empty --url")
	}
	if !dcp.Executed() {
		t.Fatal("action should have run for --url \"\"")
	}
}

func TestRunHelp(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"ParallelDownloader", "--help"}
	if code := run(); code != 0 {
		t.Fatalf("help exit code = %d, want 0", code)
	}
}

func TestRunInvalidArgs(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"ParallelDownloader", "--url", "not-a-url"}
	if code := run(); code != 1 {
		t.Fatalf("invalid args exit code = %d, want 1", code)
	}
}

func TestRunDownloadSuccess(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	body := bytes.Repeat([]byte("run-e2e-"), 4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if strings.HasPrefix(rng, "bytes=") {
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
	defer srv.Close()

	outFile := filepath.Join(t.TempDir(), "run.bin")
	os.Args = []string{
		"ParallelDownloader",
		"--url", srv.URL + "/file.bin",
		"--out", outFile,
		"--concurrent", "2",
		"--block", "4096",
		"--retrytimes", "3",
		"--timeout", "30",
		"--proxy", "off",
	}
	if code := run(); code != 0 {
		t.Fatalf("download exit code = %d, want 0", code)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("content mismatch: got %d bytes, want %d", len(got), len(body))
	}
}

func TestRunDownloadFailure(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	os.Args = []string{
		"ParallelDownloader",
		"--url", srv.URL + "/file.bin",
		"--out", filepath.Join(t.TempDir(), "fail.bin"),
		"--proxy", "off",
	}
	if code := run(); code != 1 {
		t.Fatalf("failed download exit code = %d, want 1", code)
	}
}

func TestExecCmdInvalidHeader(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"ParallelDownloader", "-u", "http://example.com/file.bin", "--header", "bad-header"}
	dcp := new(entity.DownloadCmdParam)
	if err := dcp.ExecCmd(); err == nil {
		t.Fatal("expected error for malformed header")
	}
}
