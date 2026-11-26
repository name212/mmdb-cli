// Copyright 2026
// license that can be found in the LICENSE file.

package downloader

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"

	"github.com/name212/mmdb-cli/pkg/store/tmp"
	"github.com/name212/netpacket/l7/http/client"
)

type Downloader struct {
	logger *slog.Logger
	doer   *requestDoer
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
		doer: &requestDoer{
			u:  u,
			cl: cl,
		},
	}, nil
}

func (d *Downloader) WithLogger(l *slog.Logger) *Downloader {
	if l != nil {
		l = slog.New(l.Handler()).With(
			slog.String("url_template", d.doer.u.Template),
			slog.Bool("mmdb-downloader", true),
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

	mover := tmp.NewFileMover(dest)
	runner, err := tmp.NewViaTmpFileRunner(
		mover,
		tmp.WithLogger(d.logger),
		tmp.WithName(path.Base(dest)),
		tmp.WithTmpDir(path.Dir(dest)),
	)

	if err != nil {
		return fmt.Errorf("cannot create tmp file runner: %w", err)
	}

	logAttrs := []any{
		slog.String("destination", dest),
	}

	d.log(
		logDebug,
		"start download file",
		logAttrs,
	)

	if err := runner.Do(ctx, d.doer); err != nil {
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

func (d *Downloader) log(c client.LogFuncConsumer, msg string, attrs []any) {
	if d.logger == nil {
		return
	}

	c(d.logger)(msg, attrs...)
}

type responseBody struct {
	body *client.ResponseBody
}

func (b *responseBody) Copy(dest io.Writer) (int64, error) {
	return b.body.Copy(dest)
}

func (b *responseBody) Close() error {
	return b.body.Close()
}

type requestDoer struct {
	u  *URL
	cl *client.Client
}

func (r *requestDoer) Do(ctx context.Context) (tmp.Copier, error) {
	path := client.GetFullPathFromURL(r.u.preparedUrl)
	b, err := r.cl.Get(ctx, path)

	body := &responseBody{
		body: b,
	}

	if err != nil {
		return body, fmt.Errorf("cannot perform request: %w", err)
	}

	if b == nil {
		return body, fmt.Errorf("request returns no body response")
	}

	return body, nil
}
