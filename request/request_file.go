package request

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"parallel.downloader.com/entity"
)

const probeRange = "bytes=0-0"

// CheckFileSupportPartialAndFileName probes the remote file: it determines the
// total size, whether the server supports Range requests, and updates the save
// name from Content-Disposition if present.
func CheckFileSupportPartialAndFileName(d *entity.Downloader, ctx context.Context) error {
	resp, err := HttpRequest(ctx, d, HTTP_METHOD_GET, probeRange)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	d.SetDownloadFileInfo(resp.Header)

	switch resp.StatusCode {
	case http.StatusPartialContent:
		start, end, total, err := ParseContentRange(resp.Header.Get("Content-Range"))
		if err != nil {
			return err
		}
		if start != 0 || end < start {
			return fmt.Errorf("unexpected Content-Range: %q", resp.Header.Get("Content-Range"))
		}
		if total <= 0 {
			return errors.New("failed to get file size from Content-Range")
		}
		d.Size = total
		d.SupportPartial = true
		return nil
	case http.StatusOK:
		// The server ignored the Range header and started sending the whole
		// body. We only rely on Content-Length here and fall back to a single
		// stream download.
		if resp.ContentLength < 0 {
			return errors.New("failed to get file size from Content-Length")
		}
		d.Size = resp.ContentLength
		d.SupportPartial = false
		return nil
	case http.StatusRequestedRangeNotSatisfiable:
		// Some servers reject the probe range on an empty file with
		// "416" and "Content-Range: bytes */0".
		total, err := ParseUnsatisfiedRangeTotal(resp.Header.Get("Content-Range"))
		if err != nil {
			return fmt.Errorf("failed to get file info, status code err : %d", resp.StatusCode)
		}
		d.Size = total
		d.SupportPartial = false
		return nil
	default:
		return fmt.Errorf("failed to get file info, status code err : %d", resp.StatusCode)
	}
}

// ParseContentRange parses a header like "bytes 0-0/12345".
func ParseContentRange(value string) (start, end, total int64, err error) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "bytes ") {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	value = strings.TrimSpace(strings.TrimPrefix(value, "bytes "))
	rangePart, totalPart, ok := strings.Cut(value, "/")
	if !ok {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	bounds := strings.SplitN(rangePart, "-", 2)
	if len(bounds) != 2 {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	start, err = strconv.ParseInt(bounds[0], 10, 64)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	end, err = strconv.ParseInt(bounds[1], 10, 64)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	if totalPart == "*" {
		total = -1
	} else {
		total, err = strconv.ParseInt(totalPart, 10, 64)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("invalid Content-Range: %q", value)
		}
	}
	if start < 0 || end < start || (total >= 0 && end >= total) {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	return start, end, total, nil
}

// ParseUnsatisfiedRangeTotal parses "Content-Range: bytes */<total>" returned
// with 416 responses. It returns the total file size.
func ParseUnsatisfiedRangeTotal(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "bytes ") {
		return 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	value = strings.TrimSpace(strings.TrimPrefix(value, "bytes "))
	if !strings.HasPrefix(value, "*/") {
		return 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	total, err := strconv.ParseInt(strings.TrimPrefix(value, "*/"), 10, 64)
	if err != nil || total < 0 {
		return 0, fmt.Errorf("invalid Content-Range: %q", value)
	}
	return total, nil
}
