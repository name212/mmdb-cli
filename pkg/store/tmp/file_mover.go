// Copyright 2026
// license that can be found in the LICENSE file.

package tmp

import (
	"context"
	"fmt"
	"os"
	"sync"
)

var _ Mover = &FileMover{}

type FileMover struct {
	m    sync.Mutex
	dest string
}

func NewFileMover(dest string) *FileMover {
	return &FileMover{
		dest: dest,
	}
}

func (m *FileMover) SetDest(dst string) {
	if dst != "" {
		m.m.Lock()
		m.dest = dst
		m.m.Unlock()
	}
}

func (m *FileMover) Move(_ context.Context, tmpFile *os.File) error {
	m.m.Lock()
	defer m.m.Unlock()

	tmpFileName := tmpFile.Name()

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("cannot close temp file '%s' before move to '%s': %w", tmpFileName, m.dest, err)
	}

	if err := os.Rename(tmpFileName, m.dest); err != nil {
		return fmt.Errorf("cannot move temp file '%s' to destination '%s': %w", tmpFileName, m.dest, err)
	}

	return nil
}
