package entity

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGetSaveInfo(t *testing.T) {
	var dcp Downloader
	dcp.Out = "./download_cmd_param_test.go"
	err := dcp.getSaveInfo()
	if err != nil {
		t.Error("not as expect")
	}

	if dcp.Option.SaveName != "download_cmd_param_test.go" {
		t.Error("not as expect")
	}
	if !dcp.Option.ExplicitName {
		t.Error("explicit file name should be detected")
	}
}

func TestResolveOut(t *testing.T) {
	dir := t.TempDir()

	gotDir, gotName, isFile, err := ResolveOut(dir)
	if err != nil || isFile || gotName != "" || gotDir != dir {
		t.Fatalf("dir out: got (%q, %q, %v, %v)", gotDir, gotName, isFile, err)
	}

	target := filepath.Join(dir, "a.bin")
	gotDir, gotName, isFile, err = ResolveOut(target)
	if err != nil || !isFile || gotName != "a.bin" || gotDir != dir {
		t.Fatalf("file out: got (%q, %q, %v, %v)", gotDir, gotName, isFile, err)
	}

	if _, _, _, err = ResolveOut(filepath.Join(dir, "missing", "b.bin")); err == nil {
		t.Fatal("expected error for missing parent dir")
	}
	if _, _, _, err = ResolveOut(filepath.Join(dir, "missing") + string(os.PathSeparator)); err == nil {
		t.Fatal("expected error for missing dir")
	}
	if _, _, _, err = ResolveOut(filepath.Join(dir, "bad\x00name")); err == nil {
		t.Fatal("expected error for invalid path")
	}

	gotDir, gotName, isFile, err = ResolveOut("")
	if err != nil || isFile || gotName != "" || gotDir == "" {
		t.Fatalf("empty out should resolve to current dir: got (%q, %q, %v, %v)", gotDir, gotName, isFile, err)
	}
}

func TestClientOptions(t *testing.T) {
	// Explicit proxy + insecure TLS.
	d := &Downloader{
		DownloadCmdParam: DownloadCmdParam{Timeout: 30, ProxyEnv: "on", Concurrent: 4},
		Option:           DownloadOption{ProxyHost: "http://127.0.0.1:8080", InsecureTLS: true},
	}
	client, err := d.Client()
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("unexpected transport type %T", client.Transport)
	}
	if transport.Proxy == nil {
		t.Fatal("expected proxy func for explicit ProxyHost")
	}
	proxyURL, err := transport.Proxy(nil)
	if err != nil || proxyURL == nil || proxyURL.Host != "127.0.0.1:8080" {
		t.Fatalf("unexpected proxy url %v err %v", proxyURL, err)
	}
	if transport.TLSClientConfig == nil || !transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("expected InsecureSkipVerify to be enabled")
	}
	if transport.MaxIdleConnsPerHost != 4 {
		t.Fatalf("MaxIdleConnsPerHost = %d, want 4", transport.MaxIdleConnsPerHost)
	}
	if again, err := d.Client(); err != nil || again != client {
		t.Fatal("client should be cached")
	}

	// Env proxy.
	d = &Downloader{DownloadCmdParam: DownloadCmdParam{Timeout: 30, ProxyEnv: "on"}}
	client, err = d.Client()
	if err != nil {
		t.Fatal(err)
	}
	if client.Transport.(*http.Transport).Proxy == nil {
		t.Fatal("expected ProxyFromEnvironment when ProxyEnv=on")
	}

	// No proxy.
	d = &Downloader{DownloadCmdParam: DownloadCmdParam{Timeout: 30, ProxyEnv: "off"}}
	client, err = d.Client()
	if err != nil {
		t.Fatal(err)
	}
	if client.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("expected no proxy when ProxyEnv=off")
	}

	// Invalid proxy URL.
	d = &Downloader{
		DownloadCmdParam: DownloadCmdParam{Timeout: 30},
		Option:           DownloadOption{ProxyHost: "://bad"},
	}
	if _, err := d.Client(); err == nil {
		t.Fatal("expected error for invalid proxy url")
	}
}

func TestPrepareFileErrors(t *testing.T) {
	dir := t.TempDir()

	d := &Downloader{Size: 10}
	if err := d.PrepareFile(); err == nil {
		t.Fatal("expected error for empty save name")
	}

	d = &Downloader{Size: 10, Option: DownloadOption{SaveName: "a.bin"}}
	if err := d.PrepareFile(); err == nil {
		t.Fatal("expected error for empty save path")
	}

	d = &Downloader{Size: -1, Option: DownloadOption{SaveName: "a.bin", SavePath: dir}}
	if err := d.PrepareFile(); err == nil {
		t.Fatal("expected error for negative size")
	}

	d = &Downloader{Size: 10, Option: DownloadOption{SaveName: "a.bin", SavePath: filepath.Join(dir, "missing")}}
	if err := d.PrepareFile(); err == nil {
		t.Fatal("expected error for missing save dir")
	}

	// Target path is an existing directory -> open must fail.
	if err := os.Mkdir(filepath.Join(dir, "conflict"), 0755); err != nil {
		t.Fatal(err)
	}
	d = &Downloader{Size: 10, Option: DownloadOption{SaveName: "conflict", SavePath: dir}}
	if err := d.PrepareFile(); err == nil {
		t.Fatal("expected error when target path is a directory")
	}

	d = &Downloader{Size: 10, Option: DownloadOption{SaveName: "ok.bin", SavePath: dir}}
	if err := d.PrepareFile(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "ok.bin"))
	if err != nil || info.Size() != 10 {
		t.Fatalf("unexpected file state: info=%v err=%v", info, err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("second close should be no-op: %v", err)
	}
}

func TestPreloadDerivesNameFromUrl(t *testing.T) {
	d := &Downloader{
		DownloadCmdParam: DownloadCmdParam{
			Target: "http://example.com/files/report.pdf?token=1",
			Out:    t.TempDir(),
		},
	}
	if err := d.Preload(); err != nil {
		t.Fatal(err)
	}
	if d.Option.SaveName != "report.pdf" {
		t.Fatalf("unexpected save name %q", d.Option.SaveName)
	}
	if d.Option.ExplicitName {
		t.Fatal("should not be explicit")
	}
}

func TestMatchFilename(t *testing.T) {
	cases := []struct {
		disposition string
		want        string
		wantErr     bool
	}{
		{`attachment; filename="download.zip"`, "download.zip", false},
		{`attachment; filename="../../evil.sh"`, "evil.sh", false},
		{`attachment; filename*=UTF-8''%E4%B8%AD%E6%96%87.txt`, "中文.txt", false},
		{`inline`, "", true},
		{`attachment; filename=""`, "", true},
	}
	for _, c := range cases {
		var d Downloader
		err := d.matchFilename(c.disposition)
		if c.wantErr {
			if err == nil {
				t.Errorf("%q: expected error", c.disposition)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: unexpected error %v", c.disposition, err)
			continue
		}
		if d.Option.SaveName != c.want {
			t.Errorf("%q: got %q want %q", c.disposition, d.Option.SaveName, c.want)
		}
	}
}

func TestSetDownloadFileInfoRespectsExplicitName(t *testing.T) {
	d := &Downloader{Option: DownloadOption{SaveName: "mine.bin", ExplicitName: true}}
	header := map[string][]string{"Content-Disposition": {`attachment; filename="other.bin"`}}
	d.SetDownloadFileInfo(header)
	if d.Option.SaveName != "mine.bin" {
		t.Fatalf("explicit name was overridden: %q", d.Option.SaveName)
	}

	d = &Downloader{}
	d.SetDownloadFileInfo(header)
	if d.Option.SaveName != "other.bin" {
		t.Fatalf("unexpected save name %q", d.Option.SaveName)
	}

	d = &Downloader{Option: DownloadOption{SaveName: "url.bin"}}
	d.SetDownloadFileInfo(map[string][]string{"Content-Disposition": {`malformed`}})
	if d.Option.SaveName != "url.bin" {
		t.Fatalf("malformed disposition should keep existing name, got %q", d.Option.SaveName)
	}
}

func TestSanitizeFilenameAndUrlName(t *testing.T) {
	cases := map[string]string{
		`a:b*c?.txt`:  "a_b_c_.txt",
		`CON`:         "_CON",
		`nul.txt`:     "_nul.txt",
		`COM1.log`:    "_COM1.log",
		`COM10.log`:   "COM10.log",
		`name. `:      "name",
		`../../x.bin`: "x.bin",
		`..`:          "",
	}
	for input, want := range cases {
		if got := sanitizeFilename(input); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", input, got, want)
		}
	}

	if got := filenameFromURL("http://example.com/dir/"); got != "download" {
		t.Errorf("trailing slash url: got %q", got)
	}
	if got := filenameFromURL("http://example.com/"); got != "download" {
		t.Errorf("root url: got %q", got)
	}
	if got := filenameFromURL("http://example.com/a/b.txt"); got != "b.txt" {
		t.Errorf("normal url: got %q", got)
	}
	if got := filenameFromURL("://bad"); got != "download" {
		t.Errorf("invalid url: got %q", got)
	}
	if got := filenameFromURL("http://example.com/%zz"); got != "download" {
		t.Errorf("malformed escape url: got %q", got)
	}
}

func TestBuildQueueEmptyFile(t *testing.T) {
	d := &Downloader{Size: 0, DownloadCmdParam: DownloadCmdParam{Block: 4}}
	if err := d.BuildQueue(); err != nil {
		t.Fatal(err)
	}
	if len(d.Queue) != 0 {
		t.Fatalf("expected empty queue, got %d", len(d.Queue))
	}
}

func TestBuildQueue(t *testing.T) {
	d := &Downloader{Size: 10, DownloadCmdParam: DownloadCmdParam{Block: 4}}
	if err := d.BuildQueue(); err != nil {
		t.Fatal(err)
	}
	want := []DownloadQueue{
		{Start: 0, End: 3},
		{Start: 4, End: 7},
		{Start: 8, End: 9},
	}
	if len(d.Queue) != len(want) {
		t.Fatalf("got %d blocks, want %d", len(d.Queue), len(want))
	}
	for i, w := range want {
		if d.Queue[i].Start != w.Start || d.Queue[i].End != w.End || d.Queue[i].Type != QUEUE_TYPE_NONE {
			t.Errorf("block %d: got %+v want %+v", i, *d.Queue[i], w)
		}
	}

	d.SetQueueType(1, QUEUE_TYPE_FINISH)
	if d.GetQueueType(1) != QUEUE_TYPE_FINISH {
		t.Error("queue type not updated")
	}
	// Out-of-range indexes must not panic.
	d.SetQueueType(-1, QUEUE_TYPE_FINISH)
	d.SetQueueType(99, QUEUE_TYPE_FINISH)
	if d.GetQueueType(-1) != QUEUE_TYPE_NONE || d.GetQueueType(99) != QUEUE_TYPE_NONE {
		t.Error("out-of-range queue type should be NONE")
	}

	d = &Downloader{Size: -1, DownloadCmdParam: DownloadCmdParam{Block: 4}}
	if err := d.BuildQueue(); err == nil {
		t.Error("expected error for negative size")
	}
	d = &Downloader{Size: 10, DownloadCmdParam: DownloadCmdParam{Block: 0}}
	if err := d.BuildQueue(); err == nil {
		t.Error("expected error for zero block")
	}
}

func TestParseHeaders(t *testing.T) {
	headers, err := ParseHeaders([]string{"Authorization: Bearer a:b", " X-Test : v ", ""})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Authorization": "Bearer a:b", "X-Test": "v"}
	if !reflect.DeepEqual(headers, want) {
		t.Fatalf("got %v want %v", headers, want)
	}

	for _, bad := range []string{"no-colon", ":value", "bad key:v"} {
		if _, err := ParseHeaders([]string{bad}); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}
