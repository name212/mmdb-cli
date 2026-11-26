// Copyright 2026
// license that can be found in the LICENSE file.

package downloader

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"time"

	"github.com/name212/netpacket/l7/http/client"
)

type Downloader struct {
	u               *URL
	appendTimestamp bool
	logger          *slog.Logger

	cl *client.Client
}

func NewDownloader(u *URL, opts ...client.ClientOpt) (*Downloader, error) {
	if err := u.InitAndValidate(); err != nil {
		return nil, err
	}

	var resOpts []client.ClientOpt
	resOpts = append(resOpts, opts...)

	if len(u.preparedHeaders) > 0 {
		resOpts = append(resOpts, client.WithClientHeaders(u.preparedHeaders))
	}

	cl, err := client.NewClientForURL(u.preparedUrl, resOpts...)
	if err != nil {
		return nil, err
	}

	return &Downloader{
		cl: cl,
		u:  u,
	}, nil
}

func (d *Downloader) WithAppendUnixTimestamp() *Downloader {
	d.appendTimestamp = true
	return d
}

func (d *Downloader) WithLogger(l *slog.Logger) *Downloader {
	if l != nil {
		l = slog.New(l.Handler()).With(
			slog.String("url_template", d.u.Template),
			slog.Bool("append_timestamp", d.appendTimestamp),
			slog.String(client.LogTypeAttr, "mmdb-downloader"),
		)
	}
	d.logger = l
	return d
}

func (d *Downloader) DownloadFile(ctx context.Context, dest string) error {
	destStat, err := os.Stat(dest)
	if err == nil && destStat.IsDir() {
		return fmt.Errorf("destination file is dir")
	}

	now := time.Now().UnixNano()

	tempName := fmt.Sprintf(
		"%s.%d.tmp",
		path.Base(dest),
		now,
	)

	tempFull := path.Join(
		path.Dir(dest),
		tempName,
	)

	if d.appendTimestamp {
		dest = fmt.Sprintf("%s.%d", dest, now)
	}

	logAttrs := []any{
		slog.String("destination", dest),
		slog.String("temp_file", tempFull),
	}

	d.log(
		logDebug,
		"start download file",
		logAttrs,
	)

	if err := d.doRequest(ctx, tempFull, dest, logAttrs); err != nil {
		logAttrs = append(logAttrs, slog.String(client.LogErrAttr, err.Error()))
		d.log(client.LogFuncErr, "cannot download", logAttrs)

		return err
	}

	d.log(client.LogFuncInfo, "download succeeded", logAttrs)
	return nil
}

func logDebug(l *slog.Logger) client.LogFunc {
	return l.Debug
}

func logWarn(l *slog.Logger) client.LogFunc {
	return l.Warn
}

func (d *Downloader) log(c client.LogFuncConsumer, msg string, attrs []any) {
	if d.logger == nil {
		return
	}

	c(d.logger)(msg, attrs...)
}

func (d *Downloader) doRequest(ctx context.Context, tmpFileName, dest string, logAttrs []any) error {
	tmpFile, err := os.OpenFile(tmpFileName, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("cannot open temp file for download: %w", err)
	}

	tmpFileName = tmpFile.Name()

	warn := func(msg string, err error) {
		if d.logger == nil {
			return
		}

		a := make([]any, 0, len(logAttrs)+1)
		a = append(a, logAttrs...)
		a = append(a, slog.String(client.LogErrAttr, err.Error()))

		d.log(logWarn, msg, a)
	}

	defer func() {
		if tmpFile != nil {
			if err := tmpFile.Close(); err != nil {
				warn("cannot close temp file, file not removed", err)
				return
			}
		}

		if err := os.Remove(tmpFileName); err != nil && !errors.Is(err, os.ErrNotExist) {
			warn("cannot remove temp file", err)
		}

	}()

	if err := tmpFile.Truncate(0); err != nil {
		return fmt.Errorf("cannot truncate temp file '%s': %w", tmpFile.Name(), err)
	}

	path := client.GetFullPathFromURL(d.u.preparedUrl)

	body, err := d.cl.Get(ctx, path)
	defer func() {
		if err := body.Close(); err != nil {
			warn("cannot close response body", err)
		}
	}()

	if err != nil {
		return fmt.Errorf("cannot perform request")
	}

	if body == nil {
		return fmt.Errorf("request returns no body")
	}

	n, err := body.Copy(tmpFile)
	if err != nil {
		return fmt.Errorf("cannot copy body to tmp file")
	}

	if n < 1 {
		return fmt.Errorf("write zero bytes from body")
	}

	if err := tmpFile.Close(); err != nil {
		tmpFile = nil
		return fmt.Errorf("cannot close temp file '%s' after download: %w", tmpFileName, err)
	}

	tmpFile = nil

	if err := os.Rename(tmpFileName, dest); err != nil {
		return fmt.Errorf("cannot move temp file '%s' to destination '%s': %w", tmpFileName, dest, err)
	}

	return nil
}
