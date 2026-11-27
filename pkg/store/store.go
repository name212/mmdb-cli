package store

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"
)

var (
	ErrNotPresent    = fmt.Errorf("not present")
	ErrCleanupFailed = fmt.Errorf("cleanup failed")
)

type Store interface {
	Move(ctx context.Context, tmpFile *os.File) error
	LatestTime() (*time.Time, error)
	LatestSHASum() (string, error)
	CopyLatest(dest io.Writer) (int64, *time.Time, string, error)
	CleanOlds(ctx context.Context) error
	HasReads() bool
	Name() string
	TmpDir() string
}
