package common

import (
	"errors"
	"fmt"
	"net/url"
	"os"
)

const (
	HeaderRange         = "Range"
	HeaderRangeTemplate = "bytes=%d-%d"
	DefaultRangeStart   = 0
	DefaultRangeEnd     = 3
)

func IsUrl(raw string) error {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return errors.New("target is invalid")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("target is invalid")
	}
	if u.Host == "" {
		return errors.New("target is invalid")
	}
	return nil
}

func IsExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}

	return false, err
}

func GetHeaderRange(startId, endId int) string {
	return fmt.Sprintf(HeaderRangeTemplate, startId, endId)
}

func GetDefaultHeaderRange() string {
	return GetHeaderRange(DefaultRangeStart, DefaultRangeEnd)
}
