// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

var (
	ErrNotPresent    = fmt.Errorf("not present")
	ErrCleanupFailed = fmt.Errorf("cleanup failed")
)

type ROStore interface {
	LatestTime() (*time.Time, error)
	LatestSHASum() (string, error)
	CopyLatest(dest io.Writer) (int64, *time.Time, string, error)
	Name() string
}

type Store interface {
	ROStore
	Move(ctx context.Context, tmpFile *os.File) error
	CleanOlds(ctx context.Context) error
	HasReads() bool
	TmpDir() string
}

func IsNotPresent(err error) bool {
	return errors.Is(err, ErrNotPresent)
}
