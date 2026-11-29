// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

const StoreTimeFormat = time.RFC3339

func StatFile(path string) (os.FileInfo, error) {
	stat, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotPresent
		}

		return nil, fmt.Errorf("cannot stat file '%s': %w", path, err)
	}

	if stat.IsDir() {
		return nil, fmt.Errorf("file '%s' is dir", path)
	}

	return stat, nil
}

func UnixTimeStrToTime(s string) (*time.Time, error) {
	if s == "" {
		return &time.Time{}, nil
	}

	uTime, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("cannot parse unix time str '%s': %w", s, err)
	}

	res := time.Unix(0, uTime)

	return &res, nil
}

func LatestTimeFormat(t *time.Time) string {
	if t == nil {
		return ""
	}

	return t.Format(StoreTimeFormat)
}

var dummyReads = &atomic.Int64{}

func LatestTime(path, latestTimeStr string) (*time.Time, error) {
	return LatestTimeWithReads(path, latestTimeStr, dummyReads)
}

func LatestTimeWithReads(path, latestTimeStr string, reads *atomic.Int64) (*time.Time, error) {
	if latestTimeStr == "" {
		reads.Add(1)

		stat, err := StatFile(path)

		reads.Add(-1)

		err = NotExistsErr(err)
		if err != nil {
			return nil, err
		}

		m := stat.ModTime()

		return &m, nil
	}

	return UnixTimeStrToTime(latestTimeStr)
}

func SHA256(b []byte) string {
	sumBytes := sha256.Sum256(b)
	return fmt.Sprintf("%x", sumBytes)
}

func NotExistsErr(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return ErrNotPresent
	}

	return err
}
