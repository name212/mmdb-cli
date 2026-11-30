// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/name212/netpacket/l7/http/client"
	"github.com/robfig/cron/v3"

	ucron "github.com/name212/mmdb-cli/pkg/cron"
	"github.com/name212/mmdb-cli/pkg/downloader"
	"github.com/name212/mmdb-cli/pkg/store"
)

type CronEntry = string

const (
	UserAgent = "mmdb-downloader/0.0"

	LogMMDBStoreAttr             = "mmdb_store"
	LogMMDBStorePrefixAttr       = LogMMDBStoreAttr + "_"
	LogMMDBStoreErrorAttr        = LogMMDBStorePrefixAttr + "error"
	LogMMDBStoreCronDownloadAttr = LogMMDBStorePrefixAttr + "cron_download"
	LogMMDBStoreCronCleanupAttr  = LogMMDBStorePrefixAttr + "cron_cleanup"
)

type FSCronStore struct {
	storeM sync.Mutex
	*store.FSStore

	startM  sync.Mutex
	started bool

	d *downloader.Downloader
	c *cron.Cron

	logger *slog.Logger
	params *FSCronStoreParams
}

func NewFSCronStore(ctx context.Context, params *FSCronStoreParams) (*FSCronStore, error) {
	if err := params.PrepareAndValidate(); err != nil {
		return nil, err
	}

	var l *slog.Logger
	if params.Logger != nil {
		l = slog.New(params.Logger.Handler()).With(
			slog.Bool(LogMMDBStoreAttr, true),
		)
	}

	clientOpts := []client.ClientOpt{
		client.WithClientLogger(l),
		client.WithClientUserAgent(UserAgent),
		client.WithClientTimeout(1 * time.Minute),
	}

	if params.RetryAttempts > 0 {
		retryCodes := make([]int, 0, 10)
		retryCodes = append(retryCodes, client.RetryInternalErrorCodes...)
		retryCodes = append(retryCodes, client.RetryBadRequestCodes...)
		clientOpts = append(clientOpts, client.WithClientRetryAttempts(
			params.RetryAttempts,
			params.RetrySleepAttempt,
			retryCodes...,
		))
	}

	if params.UserID != "" {
		clientOpts = append(clientOpts, client.WithClientUserID(params.UserID))
	}

	d, err := downloader.NewDownloader(params.URL, clientOpts...)
	if err != nil {
		return nil, fmt.Errorf("cannot create downloader for mmdb.FSCronStore: %w", err)
	}

	d.WithLogger(l)

	s, err := store.NewFSStore(params.Dir, "mmdb")
	if err != nil {
		return nil, fmt.Errorf("cannot create store for mmdb.FSCronStore: %w", err)
	}

	s = s.WithAppendTime().
		WithKeepFiles(2).
		WithLogger(l)

	res := &FSCronStore{
		FSStore: s,
		d:       d,
		c: cron.New(
			ucron.LoggerOpt(l),
			ucron.PanicWrapperOpt(l),
			cron.WithLocation(time.UTC),
		),
		logger: l,
		params: params,
	}

	_, err = res.c.AddFunc(params.CleanupCron, func() {
		res.cleanup(ctx)
	})

	if err != nil {
		return nil, fmt.Errorf("cannot add cleanup mmdb store job with spec '%s': %w", params.CleanupCron, err)
	}

	_, err = res.c.AddFunc(params.DownloadCron, func() {
		_ = res.download(ctx)
	})

	if err != nil {
		return nil, fmt.Errorf("cannot add download mmdb store job with spec '%s': %w", params.DownloadCron, err)
	}

	return res, nil
}

func (s *FSCronStore) Start(ctx context.Context, waitStopCh chan struct{}) error {
	s.startM.Lock()
	defer s.startM.Unlock()

	if s.started {
		return nil
	}

	t, err := s.LatestTime()
	if err != nil {
		if !store.IsNotPresent(err) {
			return fmt.Errorf("cannot start mmdb store, cannot get latest mmdb time: %w", err)
		}

		s.logInfoMMDB("no any mmdb was found. start download first")

		errD := s.download(ctx)
		if errD != nil {
			return fmt.Errorf("cannot start mmdb store, latest mmdb file not present and cannot downloaded: %w", errD)
		}

		var errL error
		t, errL = s.LatestTime()
		if errL != nil {
			return fmt.Errorf("cannot start mmdb store, cannot get latest time after first download: %w", errL)
		}
	}

	ucron.StartWithStopGoroutine(ctx, s.c, 30*time.Second, waitStopCh, s.logger)

	s.started = true

	s.logInfoMMDB(
		"mmdb store cron started",
		slog.String(store.LogFSStoreLatestTimeAttr, store.LatestTimeFormat(t)),
		slog.Int64(store.LogFSStoreLatestTimeUnixAttr, t.UnixNano()),
		slog.String(LogMMDBStoreCronDownloadAttr, s.params.DownloadCron),
		slog.String(LogMMDBStoreCronCleanupAttr, s.params.CleanupCron),
	)

	return nil
}

func (s *FSCronStore) logInfoMMDB(msg string, attrs ...any) {
	if s.logger == nil {
		return
	}

	s.logger.Info(msg, attrs...)
}

func (s *FSCronStore) logErrorMMDB(msg string, err error) {
	if s.logger == nil {
		return
	}

	s.logger.Error(msg, slog.String(LogMMDBStoreErrorAttr, err.Error()))
}

func (s *FSCronStore) download(ctx context.Context) error {
	s.storeM.Lock()
	defer s.storeM.Unlock()

	err := s.d.DownloadToStore(ctx, s)
	if err != nil {
		s.logErrorMMDB("download mmdb failed", err)
		return err
	}

	return nil
}

func (s *FSCronStore) cleanup(ctx context.Context) {
	s.storeM.Lock()
	defer s.storeM.Unlock()

	err := s.CleanOlds(ctx)
	if err != nil {
		s.logErrorMMDB("cleanup mmdb store failed", err)
	}
}
