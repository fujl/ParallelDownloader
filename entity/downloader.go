package entity

import (
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"parallel.downloader.com/common"
)

type Downloader struct {
	DownloadCmdParam
	Size           int64
	SupportPartial bool
	Handle         *os.File
	Option         DownloadOption
	Queue          []*DownloadQueue

	queueMu    sync.Mutex
	clientOnce sync.Once
	client     *http.Client
	clientErr  error
}

type DownloadOption struct {
	SaveName     string
	SavePath     string
	ProxyHost    string
	ExplicitName bool
	InsecureTLS  bool
}

type DownloadQueue struct {
	Start int64
	End   int64
	Type  QueueType
}

type QueueType int

const (
	QUEUE_TYPE_NONE        QueueType = 0
	QUEUE_TYPE_DOWNLOADING QueueType = 1
	QUEUE_TYPE_FINISH      QueueType = 2
)

// ResolveOut resolves the -o value into a directory and an optional explicit file name.
// If the target is a directory (existing dir or trailing separator), isFile is false
// and name is empty, meaning the file name should be derived from the response/URL.
func ResolveOut(out string) (dir string, name string, isFile bool, err error) {
	if strings.TrimSpace(out) == "" {
		out = DefaultOut
	}

	absPath, err := filepath.Abs(out)
	if err != nil {
		return "", "", false, err
	}

	info, statErr := os.Stat(absPath)
	switch {
	case statErr == nil && info.IsDir():
		return absPath, "", false, nil
	case statErr == nil:
		return filepath.Dir(absPath), filepath.Base(absPath), true, nil
	case !os.IsNotExist(statErr):
		return "", "", false, statErr
	}

	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, "\\") {
		return "", "", false, errors.New("out dir isn't exist")
	}

	parent := filepath.Dir(absPath)
	exist, err := common.IsExists(parent)
	if err != nil {
		return "", "", false, err
	}
	if !exist {
		return "", "", false, errors.New("out dir isn't exist")
	}
	return parent, filepath.Base(absPath), true, nil
}

func (d *Downloader) Preload() error {
	if err := d.getSaveInfo(); err != nil {
		return err
	}
	if d.Option.SaveName == "" {
		d.Option.SaveName = filenameFromURL(d.Target)
	}
	return nil
}

func (d *Downloader) getSaveInfo() error {
	dir, name, isFile, err := ResolveOut(d.Out)
	if err != nil {
		return err
	}
	d.Option.SavePath = dir
	if isFile {
		d.Option.SaveName = name
		d.Option.ExplicitName = true
	} else if !d.Option.ExplicitName {
		d.Option.SaveName = ""
	}
	return nil
}

// Client returns the shared HTTP client. It is created once per Downloader so
// concurrent block requests reuse connections.
func (d *Downloader) Client() (*http.Client, error) {
	d.clientOnce.Do(func() {
		maxIdlePerHost := d.Concurrent
		if maxIdlePerHost < 2 {
			maxIdlePerHost = 2
		}
		transport := &http.Transport{
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: d.Option.InsecureTLS},
			MaxIdleConns:          maxIdlePerHost * 2,
			MaxIdleConnsPerHost:   maxIdlePerHost,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		}
		if d.Option.ProxyHost != "" {
			proxyStr, parseErr := url.Parse(d.Option.ProxyHost)
			if parseErr != nil {
				d.clientErr = parseErr
				return
			}
			transport.Proxy = http.ProxyURL(proxyStr)
		} else if strings.EqualFold(d.ProxyEnv, "on") {
			transport.Proxy = http.ProxyFromEnvironment
		}
		d.client = &http.Client{
			Timeout:   time.Duration(d.Timeout) * time.Second,
			Transport: transport,
		}
	})
	return d.client, d.clientErr
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		switch r {
		case ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, ". ")
	if name == "" || name == "." || name == ".." || name == "/" {
		return ""
	}
	// Avoid Windows reserved device names (CON, NUL, COM1...).
	base := name
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = base[:dot]
	}
	if isWindowsReservedName(base) {
		name = "_" + name
	}
	return name
}

func isWindowsReservedName(base string) bool {
	upper := strings.ToUpper(base)
	switch upper {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) {
		c := upper[3]
		return c >= '1' && c <= '9'
	}
	return false
}

func filenameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "download"
	}
	if u.Path == "" || strings.HasSuffix(u.Path, "/") {
		return "download"
	}
	name := sanitizeFilename(path.Base(u.Path))
	if name == "" {
		return "download"
	}
	return name
}

func (d *Downloader) matchFilename(disposition string) error {
	_, params, err := mime.ParseMediaType(disposition)
	if err != nil {
		return errors.New("failed to parse content-disposition")
	}
	name := sanitizeFilename(params["filename"])
	if name == "" {
		return errors.New("failed to match filename")
	}
	d.Option.SaveName = name
	return nil
}

// SetDownloadFileInfo updates the save name from response headers when the user
// did not explicitly specify an output file name.
func (d *Downloader) SetDownloadFileInfo(header http.Header) {
	disposition := header.Get("Content-Disposition")
	if disposition == "" || d.Option.ExplicitName {
		return
	}
	// A malformed Content-Disposition should not fail the download; fall back
	// to the name derived from the URL.
	if err := d.matchFilename(disposition); err != nil {
		return
	}
}

// BuildQueue splits the file into blocks according to d.Block. An empty file
// produces an empty queue.
func (d *Downloader) BuildQueue() error {
	if d.Size < 0 {
		return errors.New("file size is invalid")
	}
	block := int64(d.Block)
	if block <= 0 {
		return errors.New("block size is invalid")
	}
	if d.Size == 0 {
		d.Queue = nil
		return nil
	}
	queues := make([]*DownloadQueue, 0, (d.Size+block-1)/block)
	for start := int64(0); start < d.Size; start += block {
		end := start + block - 1
		if end >= d.Size {
			end = d.Size - 1
		}
		queues = append(queues, &DownloadQueue{
			Start: start,
			End:   end,
			Type:  QUEUE_TYPE_NONE,
		})
	}
	d.Queue = queues
	return nil
}

func (d *Downloader) SetQueueType(index int, queueType QueueType) {
	d.queueMu.Lock()
	if index >= 0 && index < len(d.Queue) {
		d.Queue[index].Type = queueType
	}
	d.queueMu.Unlock()
}

func (d *Downloader) GetQueueType(index int) QueueType {
	d.queueMu.Lock()
	defer d.queueMu.Unlock()
	if index < 0 || index >= len(d.Queue) {
		return QUEUE_TYPE_NONE
	}
	return d.Queue[index].Type
}

// PrepareFile creates the destination file and extends it to the target size.
func (d *Downloader) PrepareFile() error {
	if d.Option.SaveName == "" {
		return errors.New("save name is empty")
	}
	if d.Option.SavePath == "" {
		return errors.New("save path is empty")
	}
	if d.Size < 0 {
		return errors.New("file size is invalid")
	}
	fullPath := filepath.Join(d.Option.SavePath, d.Option.SaveName)
	handle, err := os.OpenFile(fullPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0666)
	if err != nil {
		return fmt.Errorf("failed to create file %s: %w", fullPath, err)
	}
	if err := handle.Truncate(d.Size); err != nil {
		handle.Close()
		return fmt.Errorf("failed to allocate file %s: %w", fullPath, err)
	}
	d.Handle = handle
	return nil
}

func (d *Downloader) Close() error {
	if d.Handle != nil {
		err := d.Handle.Close()
		d.Handle = nil
		return err
	}
	return nil
}
