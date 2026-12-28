package request

import (
	"context"
	"net/http"

	"parallel.downloader.com/common"
	"parallel.downloader.com/entity"
)

type HttpMethod string

const (
	HTTP_METHOD_GET  HttpMethod = "GET"
	HTTP_METHOD_POST HttpMethod = "POST"
)

func HttpRequest(ctx context.Context, d *entity.Downloader, method HttpMethod, rangeStr string) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	request, err := http.NewRequestWithContext(ctx, string(method), d.Target, nil)
	if err != nil {
		return nil, err
	}

	for k, v := range d.Headers {
		request.Header.Set(k, v)
	}
	if request.Header.Get("Accept-Encoding") == "" {
		// Keep the byte stream identical to the remote file so that block
		// offsets from Content-Range stay valid.
		request.Header.Set("Accept-Encoding", "identity")
	}
	if rangeStr != "" {
		request.Header.Set(common.HeaderRange, rangeStr)
	}

	client, err := d.Client()
	if err != nil {
		return nil, err
	}
	return client.Do(request)
}
