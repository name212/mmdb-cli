// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/name212/govalue"
	mmdb "github.com/oschwald/maxminddb-golang/v2"
	"github.com/robfig/cron/v3"

	ucron "github.com/name212/mmdb-cli/pkg/cron"
	"github.com/name212/mmdb-cli/pkg/store"
)

type CronEntry = string

const (
	UserAgent = "mmdb-downloader/0.0"

	LogNftStoreAttr           = "nft_store"
	LogNftStorePrefixAttr     = LogNftStoreAttr + "_"
	LogNftBStoreErrorAttr     = LogNftStorePrefixAttr + "error"
	LogNftBStoreCountriesAttr = LogNftStorePrefixAttr + "countries"

	NftSetTablePlaceholder = "NTF_TABLE_IP_SET"
)

type MMDBStore interface {
	store.ROStore
	Start(ctx context.Context) error
}

type FSCronStore struct {
	storeM sync.Mutex
	stores map[string]*store.FSStore

	startM  sync.Mutex
	started bool

	mmdbStore MMDBStore
	c         *cron.Cron
	logger    *slog.Logger

	tmpDir string
}

func NewFSCronStore(ctx context.Context, params *FSCronStoreParams, mmdbStore MMDBStore) (*FSCronStore, error) {
	if err := params.PrepareAndValidate(); err != nil {
		return nil, err
	}

	if govalue.Nil(mmdbStore) {
		return nil, fmt.Errorf("passed nil mmdb store to nft.NewFSCronStore")
	}

	var l *slog.Logger
	if params.Logger != nil {
		l = slog.New(params.Logger.Handler()).With(
			slog.Bool(LogNftStoreAttr, true),
		)
	}

	stores := make(map[string]*store.FSStore, len(params.Countries))
	for _, c := range params.Countries {
		s, err := store.NewFSStore(params.Dir, fmt.Sprintf("%s.nft", c))
		if err != nil {
			return nil, fmt.Errorf("cannot nft create FSCronStore for country '%s': %w", c, err)
		}
		s = s.WithAppendTime().
			WithKeepFiles(2).
			WithLogger(l)

		stores[c] = s
	}

	res := &FSCronStore{
		stores:    stores,
		mmdbStore: mmdbStore,
		c: cron.New(
			ucron.LoggerOpt(l),
			ucron.PanicWrapperOpt(l),
		),
		logger: l,
		tmpDir: params.Dir,
	}

	_, err := res.c.AddFunc(params.CleanupCron, func() {
		res.cleanup(ctx)
	})

	if err != nil {
		return nil, fmt.Errorf("cannot add cleanup nft store job with spec '%s': %w", params.CleanupCron, err)
	}

	_, err = res.c.AddFunc(params.ConvertCron, func() {
		_, err := res.convert(ctx)
		res.logError("cron convert failed", err)
	})

	if err != nil {
		return nil, fmt.Errorf("cannot add convert nft store job with spec '%s': %w", params.ConvertCron, err)
	}

	return res, nil
}

func (s *FSCronStore) Start(ctx context.Context) error {
	s.startM.Lock()
	defer s.startM.Unlock()

	if s.started {
		return nil
	}

	if err := s.mmdbStore.Start(ctx); err != nil {
		return fmt.Errorf("cannot start nft store, mmdb store was not started: %w", err)
	}

	t, err := s.convert(ctx)

	if err != nil {
		return fmt.Errorf("cannot start nft store, convert before start failed: %w", err)
	}

	ucron.StartWithStopGoroutine(ctx, s.c, 30*time.Second, s.logger)

	s.logInfo(
		"nft store cron started",
		slog.String(store.LogFSStoreLatestTimeAttr, store.LatestTimeFormat(t)),
		slog.Int64(store.LogFSStoreLatestTimeUnixAttr, t.UnixNano()),
	)

	return nil
}

func (s *FSCronStore) GetCountryStore(country string) (store.ROStore, bool) {
	country = strings.ToUpper(country)
	res, ok := s.stores[country]
	if ok {
		return res, true
	}

	return nil, false
}

func (s *FSCronStore) logInfo(msg string, attrs ...any) {
	if s.logger == nil {
		return
	}

	s.logger.Info(msg, attrs...)
}

func (s *FSCronStore) logError(msg string, err error) {
	if s.logger == nil {
		return
	}

	s.logger.Error(msg, slog.String(LogNftBStoreErrorAttr, err.Error()))
}

func (s *FSCronStore) convert(ctx context.Context) (*time.Time, error) {
	s.storeM.Lock()
	defer s.storeM.Unlock()

	mmdbLatestTime, err := s.mmdbStore.LatestTime()
	if err != nil {
		return nil, fmt.Errorf("cannot extract mmdb latest time: %w", err)
	}

	mmdbLatestUnix := mmdbLatestTime.UnixNano()

	toConvert := make(map[string]*store.FSStore)
	toConvertCountries := make([]string, 0)

	for c, cStore := range s.stores {
		cStoreTime, err := cStore.LatestTime()
		if err != nil {
			return nil, fmt.Errorf("cannot extract nft latest time for country '%s': %w", c, err)
		}
		if mmdbLatestUnix != cStoreTime.UnixNano() {
			toConvert[c] = cStore
			toConvertCountries = append(toConvertCountries, c)
		}
	}

	latestUnixAttr := slog.Int64(store.LogFSStoreLatestTimeUnixAttr, mmdbLatestUnix)
	latestTimeAttr := slog.String(store.LogFSStoreLatestTimeAttr, store.LatestTimeFormat(mmdbLatestTime))

	if len(toConvert) == 0 {
		s.logInfo(
			"all countries converted to latest mmdb",
			latestTimeAttr,
			latestUnixAttr,
		)

		return nil, nil
	}

	countriesAttr := slog.String(LogNftBStoreCountriesAttr, strings.Join(toConvertCountries, ","))

	s.logInfo(
		"start converted to latest mmdb",
		latestTimeAttr,
		latestUnixAttr,
		countriesAttr,
	)

	mmdbTmpPath := path.Join(s.tmpDir, fmt.Sprintf("__mmdb_read.%d", time.Now().UnixNano()))

	mmdbFile, err := os.OpenFile(mmdbTmpPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open tmp mmdb file for '%s' convert: %w", mmdbTmpPath, err)
	}

	mmdbTmpPath = mmdbFile.Name()

	defer func() {
		if err := mmdbFile.Close(); err != nil {
			if !errors.Is(err, os.ErrClosed) {
				s.logError(fmt.Sprintf("cannot close tmp mmdb file '%s'", mmdbTmpPath), err)
			}
			return
		} else {
			if err := os.Remove(mmdbTmpPath); err != nil && errors.Is(err, os.ErrNotExist) {
				s.logError(fmt.Sprintf("cannot remove tmp mmdb file '%s'", mmdbTmpPath), err)
				return
			}
		}
	}()

	n, _, _, err := s.mmdbStore.CopyLatest(mmdbFile)
	if err != nil || n < 1 {
		return nil, fmt.Errorf("cannot copy latest mmdb to tmp '%s': %w", mmdbTmpPath, err)
	}

	if err := mmdbFile.Close(); err != nil {
		return nil, fmt.Errorf("cannot close mmdb tmp '%s' before read: %w", mmdbTmpPath, err)
	}

	db, err := mmdb.Open(mmdbTmpPath)
	if err != nil {
		return nil, fmt.Errorf("cannot open mmdb database '%s': %w", mmdbTmpPath, err)
	}

	defer func() {
		if err := db.Close(); err != nil {
			s.logError("cannot close mmdb database", err)
		}
	}()

	writer := newNftWriter(s.tmpDir, toConvertCountries)
	defer writer.close(s.logError)

	if err := writer.init(); err != nil {
		return nil, err
	}

	networks := db.Networks(mmdb.SkipEmptyValues())

	record := mmdbRecord{}

	i := -1
	for n := range networks {
		i++
		err := n.Decode(&record)
		if err != nil {
			return nil, fmt.Errorf("cannot decode network record from mmdb base on index %d: %w", i, err)
		}

		p := n.Prefix()
		if err := writer.writePrefix(&p, record.Country.ISOCode); err != nil {
			return nil, err
		}
	}

	if err := writer.finish(ctx, mmdbLatestUnix, toConvert); err != nil {
		return nil, fmt.Errorf("cannot finalize nft writer: %w", err)
	}

	s.logInfo(
		"end converted to latest mmdb",
		latestTimeAttr,
		latestUnixAttr,
		slog.String(LogNftBStoreCountriesAttr, strings.Join(toConvertCountries, ",")),
	)

	return nil, nil
}

func (s *FSCronStore) cleanup(ctx context.Context) {
	s.storeM.Lock()
	defer s.storeM.Unlock()

	for c, cStore := range s.stores {
		if err := cStore.CleanOlds(ctx); err != nil {
			s.logError(
				fmt.Sprintf("cannot cleanup nft store for country '%s'", c),
				err,
			)
		}
	}
}

type nftWriter struct {
	tmps         map[string]*os.File
	now          int64
	tmpDir       string
	writtenFirst map[string]struct{}
}

func newNftWriter(tmpDir string, countries []string) *nftWriter {
	tmps := make(map[string]*os.File, len(countries))

	for _, c := range countries {
		tmps[c] = nil
	}

	return &nftWriter{
		now:          time.Now().UnixNano(),
		tmpDir:       tmpDir,
		tmps:         tmps,
		writtenFirst: make(map[string]struct{}),
	}
}

func (w *nftWriter) init() error {
	for c := range w.tmps {
		cTmpPath := path.Join(w.tmpDir, fmt.Sprintf("__tmp_nft_dest.%s.%d", c, w.now))
		cTmp, err := os.OpenFile(cTmpPath, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return fmt.Errorf("cannot open tmp nft file for country '%s' path '%s': %w", c, cTmpPath, err)
		}

		w.tmps[c] = cTmp
	}

	headerStr := fmt.Sprintf(`flush set inet filter %s
add element inet filter %s {
`, NftSetTablePlaceholder, NftSetTablePlaceholder)

	header := []byte(headerStr)

	for c, tmp := range w.tmps {
		_, err := tmp.Write(header)
		if err != nil {
			return fmt.Errorf("cannot write nft table set header for country '%s' to '%s': %w", c, tmp.Name(), err)
		}
	}

	return nil
}

func (w *nftWriter) writePrefix(p *netip.Prefix, country string) error {
	addr := p.Addr()
	if !addr.Is4() {
		return nil
	}

	f, ok := w.tmps[country]
	if !ok {
		return nil
	}

	pStr := p.String()

	var toWrite string
	if _, ok := w.writtenFirst[country]; ok {
		toWrite = fmt.Sprintf(",\n  %s", pStr)
	} else {
		w.writtenFirst[country] = struct{}{}
		toWrite = fmt.Sprintf("  %s", pStr)
	}

	_, err := f.Write([]byte(toWrite))
	if err != nil {
		return fmt.Errorf("cannot write prefix '%s' to country '%s' to file '%s': %w", pStr, country, f.Name(), err)
	}

	return nil
}

func (w *nftWriter) close(logger func(msg string, err error)) {
	for c, cTmp := range w.tmps {
		if cTmp == nil {
			continue
		}

		cTmpName := cTmp.Name()
		if err := cTmp.Close(); err != nil {
			if !errors.Is(err, os.ErrClosed) {
				logger(
					fmt.Sprintf(
						"cannot close tmp nft file '%s' for country '%s'",
						cTmpName,
						c,
					),
					err,
				)
			}
			continue
		}

		if err := os.Remove(cTmpName); err != nil && errors.Is(err, os.ErrNotExist) {
			logger(
				fmt.Sprintf("cannot remove tmp nft file '%s' for country '%s'",
					cTmpName,
					c,
				),
				err,
			)
		}
	}
}

func (w *nftWriter) finish(ctx context.Context, unixTime int64, stores map[string]*store.FSStore) error {
	suffix := []byte("\n}\n")
	for c, tmp := range w.tmps {
		if _, err := tmp.Write(suffix); err != nil {
			return fmt.Errorf("cannot write file end for country '%s' to file '%s': %w", c, tmp.Name(), err)
		}
	}

	moveCtx := store.SetCtxUnixTime(ctx, unixTime)

	for c, cStore := range stores {
		tmp, ok := w.tmps[c]
		if !ok {
			return fmt.Errorf("tmp file not found for store country '%s'", c)
		}

		if err := cStore.Move(moveCtx, tmp); err != nil {
			return fmt.Errorf("cannot move nft tmp for country '%s': %w", c, err)
		}
	}

	return nil
}

type mmdbRecord struct {
	Country struct {
		ISOCode string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
}
