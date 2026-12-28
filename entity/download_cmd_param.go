package entity

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli"
	"parallel.downloader.com/common"
)

type DownloadCmdParam struct {
	Target     string
	Out        string
	Concurrent int
	Block      int
	RetryTimes int
	Timeout    int
	ProxyEnv   string
	Insecure   bool
	Headers    map[string]string

	executed bool
}

// Executed reports whether cli actually ran the app action. It is false when
// the process only printed help or version information.
func (dcp *DownloadCmdParam) Executed() bool {
	return dcp.executed
}

const (
	DefaultOut        = "./"
	DefaultConcurrent = 20
	DefaultBlock      = 1024 * 1024
	DefaultRetryTimes = 10
	DefaultTimeout    = 30
)

func (dcp *DownloadCmdParam) ExecCmd() error {
	app := cli.NewApp()
	app.Name = "ParallelDownloader"
	app.Version = "v1.0.0"

	dcp.Headers = make(map[string]string)
	dcp.executed = false

	app.Flags = []cli.Flag{
		cli.StringFlag{
			Name:        "url, u",
			Usage:       "download target url",
			Destination: &dcp.Target,
			Required:    true,
		},
		cli.StringFlag{
			Name:        "out, o",
			Usage:       "download out location, default is ./",
			Value:       DefaultOut,
			Destination: &dcp.Out,
		},
		cli.IntFlag{
			Name:        "concurrent, c",
			Usage:       "download max concurrent number, default is 20, [1, 1000]",
			Value:       DefaultConcurrent,
			Destination: &dcp.Concurrent,
		},
		cli.IntFlag{
			Name:        "block, b",
			Usage:       "download block size, default is 1MB",
			Value:       DefaultBlock,
			Destination: &dcp.Block,
		},
		cli.IntFlag{
			Name:        "retrytimes, r",
			Usage:       "download retry times, default is 10",
			Value:       DefaultRetryTimes,
			Destination: &dcp.RetryTimes,
		},
		cli.IntFlag{
			Name:        "timeout, t",
			Usage:       "download timeout, default is 30",
			Value:       DefaultTimeout,
			Destination: &dcp.Timeout,
		},
		cli.StringFlag{
			Name:        "proxy, p",
			Usage:       "download proxy from env, default is on [on/off]",
			Value:       "on",
			Destination: &dcp.ProxyEnv,
		},
		cli.BoolFlag{
			Name:        "insecure",
			Usage:       "skip TLS certificate verification",
			Destination: &dcp.Insecure,
		},
		cli.StringSliceFlag{
			Name:  "header",
			Usage: "download header, example --header 'Content-Length:1024'",
		},
	}
	app.Action = func(ctx *cli.Context) error {
		headers, err := ParseHeaders(ctx.StringSlice("header"))
		if err != nil {
			return err
		}
		dcp.Headers = headers
		dcp.executed = true
		return nil
	}

	if err := app.Run(os.Args); err != nil {
		return err
	}
	// Help/version are handled by cli itself and exit before the action runs.
	if !dcp.executed {
		return nil
	}

	return dcp.Verify()
}

// ParseHeaders parses "Key:Value" strings into a header map.
func ParseHeaders(raw []string) (map[string]string, error) {
	headers := make(map[string]string, len(raw))
	for _, item := range raw {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		kv := strings.SplitN(v, ":", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("%q's format invalid", v)
		}
		key := strings.TrimSpace(kv[0])
		if key == "" || strings.ContainsAny(key, " \t\r\n") {
			return nil, fmt.Errorf("%q's format invalid", v)
		}
		headers[key] = strings.TrimSpace(kv[1])
	}
	return headers, nil
}

func (dcp *DownloadCmdParam) Verify() error {
	if err := common.IsUrl(dcp.Target); err != nil {
		return errors.New("target is invalid")
	}

	if _, _, _, err := ResolveOut(dcp.Out); err != nil {
		return err
	}

	if dcp.Concurrent < 1 || dcp.Concurrent > 1000 {
		return errors.New("concurrent is invalid, [1, 1000]")
	}

	if dcp.Block < 1 || dcp.Block > 1<<30 {
		return errors.New("block is invalid, [1, 1073741824]")
	}

	if dcp.RetryTimes < 3 || dcp.RetryTimes > 100 {
		return errors.New("try times is invalid, [3, 100]")
	}

	if dcp.Timeout < 30 || dcp.Timeout > 1000 {
		return errors.New("timeout is invalid, [30, 1000]")
	}

	dcp.ProxyEnv = strings.ToLower(strings.TrimSpace(dcp.ProxyEnv))
	if dcp.ProxyEnv != "on" && dcp.ProxyEnv != "off" {
		return errors.New("proxyenv is invalid,[on/off],[ON/OFF]")
	}

	for k := range dcp.Headers {
		if strings.TrimSpace(k) == "" {
			return errors.New("header name is invalid")
		}
	}

	return nil
}
