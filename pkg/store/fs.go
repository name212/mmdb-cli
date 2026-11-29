// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/name212/govalue"
	"github.com/name212/netpacket/l7/http/client"

	"github.com/name212/mmdb-cli/pkg/store/tmp"
)

var _ Store = &FSStore{}

type ctxUnixTimeKey string

const (
	FSStoreTimeSeparator = "."

	LogFSStoreAttr       = "fs_store"
	LogFSStorePrefixAttr = LogFSStoreAttr + "_"

	LogFSStoreLatestPathAttr     = LogFSStorePrefixAttr + "latest_path"
	LogFSStoreLatestTimeAttr     = LogFSStorePrefixAttr + "latest_time"
	LogFSStoreLatestTimeUnixAttr = LogFSStorePrefixAttr + "latest_time_unix"
	LogFSStoreDirAttr            = LogFSStorePrefixAttr + "dir"
	LogFSStoreNameAttr           = LogFSStorePrefixAttr + "name"
	LogFSStoreErrorAttr          = LogFSStorePrefixAttr + "error"
	LogFSStoreCurFilesAttr       = LogFSStorePrefixAttr + "count_files"

	LogFSStoreCleanupAttr                = LogFSStorePrefixAttr + "cleanup"
	LogFSStoreCleanupPathAttr            = LogFSStoreCleanupAttr + "cleanup_path"
	LogFSStoreCleanupWillDeleteAttr      = LogFSStoreCleanupAttr + "will_delete_path"
	LogFSStoreCleanupNotDeletedCountAttr = LogFSStoreCleanupAttr + "not_deleted_count"
	LogFSStoreCleanupNeedKeptFilesAttr   = LogFSStoreCleanupAttr + "need_kept_files"

	ctxUnixTimeKeyName ctxUnixTimeKey = "fs-store-unix-time"
)

type FSStore struct {
	cleanupMu sync.RWMutex

	dir  string
	name string

	appendTimestamp bool
	logger          *slog.Logger
	keepFiles       int

	fullPath string
	nameRe   *regexp.Regexp

	reads *atomic.Int64
}

func NewFSStore(dir string, name ...string) (*FSStore, error) {
	n := "file"

	if len(name) > 0 && name[0] != "" {
		n = name[0]
	}

	reStr := fmt.Sprintf("^[0-9]+\\%s%s$", FSStoreTimeSeparator, regexp.QuoteMeta(n))

	re, err := regexp.Compile(reStr)
	if err != nil {
		return nil, fmt.Errorf("cannot compile regexp '%s' for file name: %w", reStr, err)
	}

	s, err := os.Stat(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("cannot stat dir '%s' for FSStore: %w", dir, err)
		}

		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("cannot create dir '%s' for FSStore: %w", dir, err)
		}
	} else if !s.IsDir() {
		return nil, fmt.Errorf("dir '%s' for FSStore is not dir", dir)
	}

	return &FSStore{
		dir:       dir,
		name:      n,
		fullPath:  path.Join(dir, n),
		nameRe:    re,
		reads:     &atomic.Int64{},
		keepFiles: 1,
	}, nil
}

func (s *FSStore) WithAppendTime() *FSStore {
	s.appendTimestamp = true
	return s
}

func (s *FSStore) WithKeepFiles(n int) *FSStore {
	if n > 0 {
		s.keepFiles = n
	}
	return s
}

func (s *FSStore) WithLogger(l *slog.Logger) *FSStore {
	if l == nil {
		return s
	}

	s.logger = slog.New(l.Handler()).With(
		slog.Bool(LogFSStoreAttr, true),
		slog.String(LogFSStoreNameAttr, s.name),
		slog.String(LogFSStoreDirAttr, s.dir),
	)

	return s
}

func (s *FSStore) Name() string {
	return s.name
}

func (s *FSStore) TmpDir() string {
	return s.dir
}

func (s *FSStore) Move(ctx context.Context, tmpFile *os.File) error {
	m := tmp.NewFileMover(s.latestDest(ctx))

	s.cleanupMu.RLock()
	defer s.cleanupMu.RUnlock()

	return m.Move(ctx, tmpFile)
}

func (s *FSStore) LatestTime() (*time.Time, error) {
	s.cleanupMu.RLock()
	defer s.cleanupMu.RUnlock()

	_, latest, latestTimeStr, err := s.findLatest()
	if err != nil {
		return nil, fmt.Errorf("got error for find latest time: %w", err)
	}

	if latest == "" {
		return nil, ErrNotPresent
	}

	res, err := LatestTimeWithReads(latest, latestTimeStr, s.reads)
	if err != nil {
		return nil, fmt.Errorf("cannot stat for get latest time: %w", err)
	}

	s.logFountLatest("time", latest, res)

	return res, nil
}

func (s *FSStore) LatestSHASum() (string, error) {
	s.cleanupMu.RLock()
	defer s.cleanupMu.RUnlock()

	s.reads.Add(1)

	_, latest, _, err := s.findLatest()
	if err != nil {
		return "", fmt.Errorf("cannot found latest file for copy: %w", err)
	}

	if latest == "" {
		return "", ErrNotPresent
	}

	content, err := os.ReadFile(latest)

	s.reads.Add(-1)

	err = NotExistsErr(err)
	if err != nil {
		return "", err
	}

	return SHA256(content), nil
}

func (s *FSStore) CopyLatest(dest io.Writer) (int64, *time.Time, string, error) {
	s.cleanupMu.RLock()
	defer s.cleanupMu.RUnlock()

	shaBuf := bytes.NewBuffer(nil)
	w := io.MultiWriter(dest, shaBuf)

	n, latestTime, err := s.doCopy(w)
	if err != nil {
		return n, nil, "", err
	}

	sum := SHA256(shaBuf.Bytes())
	shaBuf.Reset()

	return n, latestTime, sum, nil
}

func (s *FSStore) CleanOlds(ctx context.Context) error {
	attempts := 100
	sleepTime := 250 * time.Millisecond
	sleepTimeStr := sleepTime.String()

	cleanAttr := []any{
		slog.Bool(LogFSStoreCleanupAttr, true),
	}

	for i := 0; i < attempts; i++ {
		if i > 0 {
			s.log(
				client.LogFuncInfo, "in read, wait stop reads",
				slog.Int("attempt", i),
				slog.String("sleep", sleepTimeStr),
				cleanAttr,
			)

			time.Sleep(sleepTime)
		}

		if s.HasReads() {
			continue
		}

		return s.doClean(ctx)
	}

	return fmt.Errorf("%w all attempts %d failed", ErrCleanupFailed, attempts)
}

func (s *FSStore) HasReads() bool {
	return s.reads.Load() > 0
}

func (s *FSStore) doCopy(dest io.Writer) (int64, *time.Time, error) {
	s.reads.Add(1)

	defer func() {
		s.reads.Add(-1)
	}()

	_, latest, latestTimeStr, err := s.findLatest()
	if err != nil {
		return 0, nil, fmt.Errorf("cannot found latest file for copy: %w", err)
	}

	if latest == "" {
		return 0, nil, ErrNotPresent
	}

	if _, err := StatFile(latest); err != nil {
		return 0, nil, fmt.Errorf("cannot stat '%s' for copy latest: %w", latest, err)
	}

	latestTime, err := LatestTime(latest, latestTimeStr)
	if err != nil {
		return 0, nil, fmt.Errorf("cannot extract latest time '%s' for copy latest: %w", latest, err)
	}

	s.logFountLatest("copy", latest, latestTime)

	f, err := os.Open(latest)
	if err != nil {
		return 0, nil, fmt.Errorf("cannot open file '%s' for copy: %w", latest, err)
	}

	defer func() {
		if err := f.Close(); err != nil {
			s.logError(err, latest)
		}
	}()

	n, err := io.Copy(dest, f)
	if err != nil {
		return n, nil, fmt.Errorf("cannot copy file '%s' (copied bytes %d): %w", latest, n, err)
	}

	return n, latestTime, nil
}

func (s *FSStore) doClean(_ context.Context) error {
	s.cleanupMu.Lock()
	defer s.cleanupMu.Unlock()

	all, _, _, err := s.findLatest()
	if err != nil {
		return fmt.Errorf("%w not found latest: %w", ErrCleanupFailed, err)
	}

	cleanAttr := slog.Bool(LogFSStoreCleanupAttr, true)
	needKeptAttr := slog.Int(LogFSStoreCleanupNeedKeptFilesAttr, s.keepFiles)

	l := len(all)

	if l == 0 {
		s.log(client.LogFuncInfo, "no any files presents", cleanAttr)
		return nil
	}

	if l <= s.keepFiles {
		s.log(
			client.LogFuncInfo,
			"store has keep files count",
			cleanAttr,
			needKeptAttr,
			slog.Int(LogFSStoreCleanupNeedKeptFilesAttr, l),
		)
		return nil
	}

	forRemove := all[s.keepFiles-1:]

	s.log(
		client.LogFuncInfo,
		"start cleanup",
		cleanAttr,
		needKeptAttr,
		slog.Int(LogFSStoreCurFilesAttr, l),
		slog.Int(LogFSStoreCurFilesAttr, len(forRemove)),
	)

	var notRemoved []string

	for _, f := range forRemove {
		pathAttr := slog.String(LogFSStoreCleanupPathAttr, f)
		s.log(
			client.LogFuncInfo,
			"start delete file",
			cleanAttr,
			pathAttr,
		)

		if err := os.Remove(f); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				s.log(
					client.LogFuncInfo,
					"file not exists",
					cleanAttr,
					pathAttr,
				)
				continue
			}

			s.log(
				client.LogFuncErr,
				"cannot remove file",
				cleanAttr,
				pathAttr,
				slog.String(LogFSStoreErrorAttr, err.Error()),
			)
			notRemoved = append(notRemoved, f)
			continue
		}

		s.log(
			client.LogFuncInfo,
			"file removed",
			cleanAttr,
			pathAttr,
		)
	}

	allCount := -1
	latestT := &time.Time{}

	all, latest, latestTimeStr, err := s.findLatest()
	if err == nil {
		allCount = len(all)
		parsedTime, errT := LatestTime(latest, latestTimeStr)
		if errT == nil {
			latestT = parsedTime
		}
	}

	allCountAttr := slog.Int(LogFSStoreCurFilesAttr, allCount)
	latestAttr := slog.String(LogFSStoreLatestPathAttr, latest)
	latestTimeUnixAttr := slog.Int64(LogFSStoreLatestTimeUnixAttr, latestT.UnixNano())
	latestTimeStrAttr := slog.String(LogFSStoreLatestTimeAttr, LatestTimeFormat(latestT))

	nl := len(notRemoved)
	if nl > 0 {
		s.log(
			client.LogFuncErr,
			"cleanup failed: some files not removed",
			cleanAttr,
			slog.Int(LogFSStoreCleanupNotDeletedCountAttr, nl),
			allCountAttr,
			latestAttr,
			latestTimeStrAttr,
			latestTimeUnixAttr,
		)

		return ErrCleanupFailed
	}

	s.log(
		client.LogFuncInfo,
		"cleanup success",
		cleanAttr,
		allCountAttr,
		latestAttr,
		latestTimeStrAttr,
		latestTimeUnixAttr,
	)

	return nil
}

func (s *FSStore) latestDest(ctx context.Context) string {
	if !s.appendTimestamp {
		return s.fullPath
	}

	timeToPath := time.Now().UnixNano()

	timeAny := ctx.Value(ctxUnixTimeKeyName)
	if govalue.NotNil(timeAny) {
		timeInt, ok := timeAny.(int64)
		if ok {
			timeToPath = timeInt
		}
	}

	return fmt.Sprintf("%d%s%s", timeToPath, FSStoreTimeSeparator, s.fullPath)
}

func (s *FSStore) findLatest() ([]string, string, string, error) {
	if s.appendTimestamp {
		return []string{s.fullPath}, s.fullPath, "", nil
	}

	forSort := make([]string, 0, 4)
	timeToName := make(map[string]string, 4)

	err := filepath.Walk(s.dir, func(path string, info fs.FileInfo, err error) error {
		if info.IsDir() {
			return nil
		}

		n := info.Name()

		if !s.nameRe.MatchString(n) {
			return nil
		}

		t := extractTimestamp(n)

		forSort = append(forSort, n)
		timeToName[t] = n

		return nil
	})

	if err != nil {
		return nil, "", "", fmt.Errorf("cannot walk store dir '%s': %w", s.dir, err)
	}

	if len(forSort) == 0 {
		return nil, "", "", nil
	}

	sort.Strings(forSort)
	slices.Reverse(forSort)

	res := make([]string, 0, len(forSort))

	for _, p := range forSort {
		res = append(res, timeToName[p])
	}

	last := path.Join(s.dir, res[0])
	lastTime := forSort[0]

	return res, last, lastTime, nil
}

func (s *FSStore) logFountLatest(msg, path string, t *time.Time) {
	if s.logger == nil {
		return
	}

	var unix int64 = 0
	timeStr := ""

	if t != nil && !t.IsZero() {
		timeStr = t.Format(time.RFC3339)
		unix = t.UnixNano()
	}

	m := "found latest file"

	if msg != "" {
		m = fmt.Sprintf("%s: %s", m, msg)
	}

	s.logger.Debug(
		m,
		slog.String(LogFSStoreLatestPathAttr, path),
		slog.Int64(LogFSStoreLatestTimeUnixAttr, unix),
		slog.String(LogFSStoreLatestTimeAttr, timeStr),
	)
}

func (s *FSStore) logError(err error, path string) {
	if s.logger == nil {
		return
	}

	s.logger.Debug("fs store error",
		slog.String(LogFSStoreLatestPathAttr, path),
		slog.String(LogFSStoreErrorAttr, err.Error()),
	)
}

func (s *FSStore) log(c client.LogFuncConsumer, msg string, attrs ...any) {
	if s.logger == nil {
		return
	}

	c(s.logger)(msg, attrs...)
}

func extractTimestamp(n string) string {
	return strings.Split(n, FSStoreTimeSeparator)[0]
}

func SetCtxUnixTime(parent context.Context, t int64) context.Context {
	return context.WithValue(parent, ctxUnixTimeKeyName, t)
}
