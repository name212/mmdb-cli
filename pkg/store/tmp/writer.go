// Copyright 2026
// license that can be found in the LICENSE file.

package tmp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"time"

	"github.com/name212/govalue"
)

type Copier interface {
	io.Closer
	Copy(dest io.Writer) (int64, error)
}

type Mover interface {
	Move(ctx context.Context, tmpFile *os.File) error
}

type Action interface {
	Do(ctx context.Context) (Copier, error)
}

type ActionFun func(ctx context.Context) (Copier, error)

func (f ActionFun) Do(ctx context.Context) (Copier, error) {
	return f(ctx)
}

type DoOpts struct {
	logger *slog.Logger
	tmpDir string
	name   string
}

type DoOpt func(o *DoOpts)

func WithLogger(logger *slog.Logger) DoOpt {
	return func(o *DoOpts) {
		o.logger = logger
	}
}

func WithTmpDir(dir string) DoOpt {
	return func(o *DoOpts) {
		if dir == "" || dir == "/" {
			return
		}

		o.tmpDir = dir
	}
}

func WithName(n string) DoOpt {
	return func(o *DoOpts) {
		if n != "" {
			o.name = n
		}
	}
}

type ViaTmpFileRunner struct {
	opts  *DoOpts
	mover Mover
}

func NewViaTmpFileRunner(mover Mover, opts ...DoOpt) (*ViaTmpFileRunner, error) {
	if govalue.Nil(mover) {
		return nil, fmt.Errorf("passed nil mover to NewViaTmpFileRunner")
	}

	o, err := newOpts(opts)
	if err != nil {
		return nil, fmt.Errorf("cannot create ViaTmpFileRunner: %w", err)
	}

	return &ViaTmpFileRunner{
		mover: mover,
		opts:  o,
	}, nil
}

func (r *ViaTmpFileRunner) Do(ctx context.Context, action Action) error {
	if govalue.Nil(action) {
		return fmt.Errorf("nil action passed to ViaTmpFileRunner.Do")
	}

	now := time.Now().UnixNano()

	tmpFileName := path.Join(r.opts.tmpDir, fmt.Sprintf("%s.%d", r.opts.name, now))

	tmpFile, err := os.OpenFile(tmpFileName, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("cannot open temp file for download: %w", err)
	}

	defer func() {
		if tmpFile != nil {
			if err := tmpFile.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
				r.warn("cannot close temp file, file not removed", err, tmpFileName)
				return
			}
		}

		if err := os.Remove(tmpFileName); err != nil && !errors.Is(err, os.ErrNotExist) {
			r.warn("cannot remove temp file", err, tmpFileName)
		}
	}()

	if err := tmpFile.Truncate(0); err != nil {
		return fmt.Errorf("cannot truncate temp file '%s': %w", tmpFile.Name(), err)
	}

	res, err := action.Do(ctx)

	defer func() {
		if govalue.IsNil(res) {
			return
		}

		if err := res.Close(); err != nil {
			r.warn("cannot close result of action", err, tmpFileName)
		}
	}()

	if err != nil {
		return fmt.Errorf("action ViaTmpFileRunner.Do failed: %w", err)
	}

	n, err := res.Copy(tmpFile)
	if err != nil {
		return fmt.Errorf("cannot copy result of action to tmp file '%s': %w", tmpFileName, err)
	}

	if n < 1 {
		return fmt.Errorf("write zero bytes from result of action")
	}

	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("cannot reset tmp file '%s' to start: %w", tmpFileName, err)
	}

	if err := r.mover.Move(ctx, tmpFile); err != nil {
		return fmt.Errorf("cannot move tmp file '%s': %w", tmpFileName, err)
	}

	return nil
}

func newOpts(opts []DoOpt) (*DoOpts, error) {
	res := &DoOpts{
		name: "tmp",
	}

	for _, o := range opts {
		o(res)
	}

	if res.tmpDir == "" {
		res.tmpDir = os.TempDir()
	}

	s, err := os.Stat(res.tmpDir)
	if err != nil {
		return nil, fmt.Errorf("cannot stat tmp dir '%s': %w", res.tmpDir, err)
	}

	if !s.IsDir() {
		return nil, fmt.Errorf("tmp dir '%s' is not dir", res.tmpDir)
	}

	return res, nil
}

func (r *ViaTmpFileRunner) warn(msg string, err error, fileName string) {
	if r.opts.logger == nil {
		return
	}

	r.opts.logger.Warn(
		msg,
		slog.String("error", err.Error()),
		slog.String("tmp_file", fileName),
	)
}
