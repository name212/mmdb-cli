// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/name212/mmdb-cli/pkg/downloader"
	"github.com/name212/mmdb-cli/pkg/utils/env"
)

const (
	FSCronStoreParamsEnvPrefix                 = "MMDB_STORE"
	FSCronStoreParamsDownloadCronEnvName       = "CRON_DOWNLOAD"
	FSCronStoreParamsCleanupCronEnvName        = "CRON_CLEANUP"
	FSCronStoreParamsDirEnvName                = "DIR"
	FSCronStoreParamsUserIDEnvName             = "USER_ID"
	FSCronStoreParamsDownloadAttemptsIDEnvName = "ATTEMPTS_DOWNLOAD"
	FSCronStoreParamsDownloadSleepEnvName      = "RETRY_SLEEP_DOWNLOAD"

	DefaultCleanupCron  = "0 * * * *"
	DefaultDownloadCron = "12 4 * * *"
)

type FSCronStoreParams struct {
	URL               *downloader.URL
	DownloadCron      CronEntry
	CleanupCron       CronEntry
	Logger            *slog.Logger
	Dir               string
	UserID            string
	RetryAttempts     int
	RetrySleepAttempt time.Duration

	prepared bool
}

func ExtractParamsFromEnvs(logger *slog.Logger, prefix ...string) (*FSCronStoreParams, error) {
	ep := FSCronStoreParamsEnvPrefix
	if len(prefix) > 0 && prefix[0] != "" {
		ep = prefix[0] + "_" + ep
	}

	url, err := downloader.ExtractURLFromEnvs(ep)
	if err != nil {
		return nil, fmt.Errorf("cannot extract mmdb download url for envs: %w", err)
	}

	res := &FSCronStoreParams{
		URL: url,
	}

	c := env.NewEnvsConsumer(ep)

	res.RetryAttempts, err = c.Int(FSCronStoreParamsDownloadAttemptsIDEnvName)
	if err != nil {
		return nil, fmt.Errorf("cannot extract mmdb download attempts: %w", err)
	}

	res.RetrySleepAttempt, err = c.Duration(FSCronStoreParamsDownloadSleepEnvName)
	if err != nil {
		return nil, fmt.Errorf("cannot extract mmdb download retry sleep: %w", err)
	}

	res.DownloadCron, _ = c.Str(FSCronStoreParamsDownloadCronEnvName)
	res.CleanupCron, _ = c.Str(FSCronStoreParamsCleanupCronEnvName)
	res.Dir, _ = c.Str(FSCronStoreParamsDirEnvName)
	res.UserID, _ = c.Str(FSCronStoreParamsUserIDEnvName)

	res.Logger = logger

	if err := res.PrepareAndValidate(); err != nil {
		return nil, err
	}

	return res, nil
}

func (p *FSCronStoreParams) PrepareAndValidate() error {
	if p == nil {
		return fmt.Errorf("mmdb.FSCronStoreParams is nil for FSCronStore")
	}

	if p.prepared {
		return nil
	}

	var errs []error

	if p.URL == nil {
		errs = append(errs, fmt.Errorf("url is nil for mmdb.FSCronStore"))
	} else {
		if err := p.URL.InitAndValidate(); err != nil {
			errs = append(errs, fmt.Errorf("invalid url for mmdb.FSCronStore: %w", err))
		}
	}

	if p.Dir == "" {
		p.Dir = os.TempDir()
	}

	if p.CleanupCron == "" {
		p.CleanupCron = DefaultCleanupCron
	}

	if p.DownloadCron == "" {
		p.DownloadCron = DefaultDownloadCron
	}

	if _, err := cron.ParseStandard(p.DownloadCron); err != nil {
		errs = append(errs, fmt.Errorf("invalid download cron '%s': %w", p.DownloadCron, err))
	}

	if _, err := cron.ParseStandard(p.CleanupCron); err != nil {
		errs = append(errs, fmt.Errorf("invalid cleanup cron '%s': %w", p.CleanupCron, err))
	}

	if p.RetryAttempts < 0 {
		p.RetryAttempts = 0
	}

	if p.RetryAttempts > 0 && p.RetrySleepAttempt < 1 {
		p.RetrySleepAttempt = 5 * time.Second
	}

	if len(errs) > 0 {
		e := make([]error, 0, len(errs)+1)
		e = append(e, fmt.Errorf("invalid mmdb.FSCronStoreParams"))
		e = append(e, errs...)

		return errors.Join(e...)
	}

	p.prepared = true

	return nil
}
