package common

import "testing"

func TestIsUrl(t *testing.T) {
	err := IsUrl("test")
	if err == nil {
		t.Error("test is url")
	}

	err = IsUrl("http://my.parallel.downloader.com/test")
	if err != nil {
		t.Error("http://my.parallel.downloader.com/test is't url")
	}

	for _, valid := range []string{"https://example.com/a/b?x=1", "http://localhost:8080/file"} {
		if err := IsUrl(valid); err != nil {
			t.Errorf("%s should be valid: %v", valid, err)
		}
	}

	for _, invalid := range []string{"", "ftp://example.com/a", "xxhttp://example.com/a", "http://", "http:///path"} {
		if err := IsUrl(invalid); err == nil {
			t.Errorf("%q should be invalid", invalid)
		}
	}
}

func TestExistsInvalidPath(t *testing.T) {
	exist, err := IsExists("bad\x00path")
	if exist || err == nil {
		t.Fatalf("expected error for invalid path, got exist=%v err=%v", exist, err)
	}
}

func TestIsExists(t *testing.T) {
	exist, err := IsExists("./")
	if err != nil || !exist {
		t.Error("./ is exist")
	}
}

func TestGetHeaderRange(t *testing.T) {
	startId, endId := 0, 3
	if GetHeaderRange(startId, endId) != "bytes=0-3" {
		t.Error("not as expect")
	}

	if GetDefaultHeaderRange() != "bytes=0-3" {
		t.Error("not as expect")
	}
}
