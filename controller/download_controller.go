package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"parallel.downloader.com/entity"
	"parallel.downloader.com/request"
)

const writeBufferSize = 32 * 1024

// Download runs the full download flow: resolve output path, probe the remote
// file, split it into blocks and fetch the blocks concurrently.
func Download(ctx context.Context, d *entity.Downloader) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := d.Preload(); err != nil {
		return err
	}
	if err := request.CheckFileSupportPartialAndFileName(d, ctx); err != nil {
		return err
	}
	if d.Size < 0 {
		return fmt.Errorf("invalid file size: %d", d.Size)
	}
	if err := d.BuildQueue(); err != nil {
		return err
	}
	if err := d.PrepareFile(); err != nil {
		return err
	}

	var err error
	switch {
	case d.Size == 0:
		log.Printf("remote file is empty, created empty file: %s", d.Option.SaveName)
	case !d.SupportPartial:
		log.Printf("server does not support partial download, downloading in a single stream")
		err = downloadWithRetry(ctx, d, -1, false)
	default:
		err = downloadParallel(ctx, d)
	}

	closeErr := d.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func downloadParallel(ctx context.Context, d *entity.Downloader) error {
	total := len(d.Queue)
	if total == 0 {
		return nil
	}
	workers := d.Concurrent
	if workers < 1 {
		workers = 1
	}
	if workers > total {
		workers = total
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan int)
	var wg sync.WaitGroup
	var firstErr error
	var errOnce sync.Once
	var finished int64

	go func() {
		defer close(jobs)
		for i := 0; i < total; i++ {
			select {
			case jobs <- i:
			case <-ctx.Done():
				return
			}
		}
	}()

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := downloadWithRetry(ctx, d, idx, true); err != nil {
					errOnce.Do(func() {
						firstErr = err
						cancel()
					})
					return
				}
				done := atomic.AddInt64(&finished, 1)
				log.Printf("progress: %d/%d blocks finished", done, total)
			}
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if atomic.LoadInt64(&finished) != int64(total) {
		if err := ctx.Err(); err != nil {
			return err
		}
		return fmt.Errorf("download incomplete: %d/%d blocks finished", atomic.LoadInt64(&finished), total)
	}
	return nil
}

func downloadWithRetry(ctx context.Context, d *entity.Downloader, idx int, useRange bool) error {
	q := entity.DownloadQueue{Start: 0, End: d.Size - 1}
	if idx >= 0 {
		q = *d.Queue[idx]
	}

	attempts := d.RetryTimes
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if idx >= 0 {
			d.SetQueueType(idx, entity.QUEUE_TYPE_DOWNLOADING)
		}

		err := downloadBlockOnce(ctx, d, q, useRange)
		if err == nil {
			if idx >= 0 {
				d.SetQueueType(idx, entity.QUEUE_TYPE_FINISH)
			}
			return nil
		}
		lastErr = err
		log.Printf("block %d-%d attempt %d/%d failed: %v", q.Start, q.End, attempt, attempts, err)

		if attempt == attempts || ctx.Err() != nil {
			break
		}
		if !sleepWithContext(ctx, retryBackoff(attempt)) {
			return ctx.Err()
		}
	}
	return fmt.Errorf("block %d-%d failed after %d attempts: %w", q.Start, q.End, attempts, lastErr)
}

func retryBackoff(attempt int) time.Duration {
	backoff := time.Duration(attempt) * 200 * time.Millisecond
	if backoff > 2*time.Second {
		backoff = 2 * time.Second
	}
	return backoff
}

func sleepWithContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func downloadBlockOnce(ctx context.Context, d *entity.Downloader, q entity.DownloadQueue, useRange bool) error {
	if d.Handle == nil {
		return errors.New("download handle is nil")
	}

	rangeStr := ""
	if useRange {
		rangeStr = fmt.Sprintf("bytes=%d-%d", q.Start, q.End)
	}

	resp, err := request.HttpRequest(ctx, d, request.HTTP_METHOD_GET, rangeStr)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if useRange {
		if resp.StatusCode != http.StatusPartialContent {
			return fmt.Errorf("unexpected status code %d for ranged request", resp.StatusCode)
		}
		start, end, _, err := request.ParseContentRange(resp.Header.Get("Content-Range"))
		if err != nil {
			return err
		}
		if start != q.Start || end != q.End {
			return fmt.Errorf("unexpected Content-Range for block %d-%d: got %d-%d", q.Start, q.End, start, end)
		}
	} else if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}

	expected := q.End - q.Start + 1
	buf := make([]byte, writeBufferSize)
	var written int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if written+int64(n) > expected {
				return fmt.Errorf("response body exceeds expected block size %d", expected)
			}
			if _, writeErr := d.Handle.WriteAt(buf[:n], q.Start+written); writeErr != nil {
				return writeErr
			}
			written += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}

	if written != expected {
		return fmt.Errorf("incomplete block: got %d bytes, want %d", written, expected)
	}
	return nil
}
