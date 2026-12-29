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

	"github.com/name212/govalue"
	"github.com/name212/netpacket/l7/http/client"
	"github.com/name212/netpacket/l7/url"

	"github.com/name212/mmdb-cli/pkg/store"
	"github.com/name212/mmdb-cli/pkg/store/tmp"
)

const (
	LogDownloaderAttr       = "downloader"
	LogDownloaderPrefixAttr = LogDownloaderAttr + "_"

	LogDownloaderDestAttr = LogDownloaderAttr + "dest"
	LogDownloaderURLAttr  = LogDownloaderAttr + "url_template"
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

	if u.Insecure {
		resOpts = append(resOpts, client.WithClientInsecure())
	}

	if u.UserAgent != "" {
		resOpts = append(resOpts, client.WithClientUserAgent(u.UserAgent))
	}

	cl, err := client.NewClientForURL(u.preparedURL, resOpts...)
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
			slog.String(LogDownloaderURLAttr, d.doer.u.Template),
			slog.Bool(LogDownloaderAttr, true),
		)
	}
	d.logger = l
	return d
}

func (d *Downloader) DownloadFile(ctx context.Context, dest string) error {
	destStat, err := os.Stat(dest)
	if err == nil && destStat.IsDir() {
		return fmt.Errorf("destination file '%s' is dir", dest)
	}

	mover := tmp.NewFileMover(dest)

	opts := []tmp.DoOpt{
		tmp.WithName(path.Base(dest)),
		tmp.WithTmpDir(path.Dir(dest)),
	}

	return d.download(ctx, mover, dest, opts)
}

func (d *Downloader) DownloadToStore(ctx context.Context, s store.Store) error {
	if govalue.Nil(s) {
		return fmt.Errorf("pass nil store to DownloadToStore")
	}

	name := "__" + s.Name()
	dest := fmt.Sprintf("store: %s", name)

	opts := []tmp.DoOpt{
		tmp.WithName(name),
		tmp.WithTmpDir(s.TmpDir()),
	}

	return d.download(ctx, s, dest, opts)
}

func (d *Downloader) download(ctx context.Context, mover tmp.Mover, destStr string, opts []tmp.DoOpt) error {
	opts = append(opts, tmp.WithLogger(d.logger))

	runner, err := tmp.NewViaTmpFileRunner(mover, opts...)
	if err != nil {
		return fmt.Errorf("cannot create tmp file runner: %w", err)
	}

	logAttrs := []any{
		slog.String(LogDownloaderDestAttr, destStr),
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
	path := url.GetFullPathFromURL(r.u.preparedURL)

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
