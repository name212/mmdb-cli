package store

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/name212/mmdb-cli/pkg/downloader"
	"github.com/robfig/cron/v3"
)

type FSCronStoreParams struct {
	URL          *downloader.URL
	DownloadCron CronEntry
	CleanupCron  CronEntry
	Logger       *slog.Logger
	Insecure     bool
	Dir          string
	UserID       string
	Attempts     int
	RetryTimeout time.Duration
}

func (p *FSCronStoreParams) PrepareAndValidate() error {
	if p == nil {
		return fmt.Errorf("mmdb.FSCronStoreParams is nil for FSCronStore")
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
		p.CleanupCron = "0 * * * *"
	}

	if p.DownloadCron == "" {
		p.DownloadCron = "12 4 * * *"
	}

	if _, err := cron.ParseStandard(p.DownloadCron); err != nil {
		errs = append(errs, fmt.Errorf("invalid download cron '%s': %w", p.DownloadCron, err))
	}

	if _, err := cron.ParseStandard(p.CleanupCron); err != nil {
		errs = append(errs, fmt.Errorf("invalid cleanup cron '%s': %w", p.CleanupCron, err))
	}

	if p.Attempts < 0 {
		p.Attempts = 0
	}

	if p.Attempts > 0 && p.RetryTimeout < 1 {
		p.RetryTimeout = 5 * time.Second
	}

	if len(errs) > 0 {
		e := []error{
			fmt.Errorf("invalid mmdb.FSCronStoreParams"),
		}

		e = append(e, errs...)

		return errors.Join(e...)
	}

	return nil
}
