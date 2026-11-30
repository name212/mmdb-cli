// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/robfig/cron/v3"

	"github.com/name212/mmdb-cli/pkg/utils/env"
)

const (
	FSCronStoreParamsEnvPrefix          = "NFT_STORE"
	FSCronStoreParamsConvertCronEnvName = "CRON_CONVERT"
	FSCronStoreParamsCleanupCronEnvName = "CRON_CLEANUP"
	FSCronStoreParamsDirEnvName         = "DIR"
	FSCronStoreParamsCountriesEnvName   = "COUNTRIES"

	DefaultConvertV4Cron CronEntry = "15 4 * * *"
	DefaultConvertV6Cron CronEntry = "17 4 * * *"
	DefaultCleanupCron CronEntry = "0 9 * * *"
)

type FSCronStoreParams struct {
	ConvertCron CronEntry
	CleanupCron CronEntry
	Logger      *slog.Logger
	Dir         string
	Countries   []string

	prepared bool
}

func ExtractParamsFromEnvs(logger *slog.Logger, prefix ...string) (*FSCronStoreParams, error) {
	ep := FSCronStoreParamsEnvPrefix
	if len(prefix) > 0 && prefix[0] != "" {
		ep = prefix[0] + "_" + ep
	}

	res := &FSCronStoreParams{}

	c := env.NewEnvsConsumer(ep).WithMapDelimiter(",", "")

	var err error

	res.Countries, err = c.StringSliceTrimmed(FSCronStoreParamsCountriesEnvName)
	if err != nil {
		return nil, fmt.Errorf("cannot extract countries: %w", err)
	}

	res.ConvertCron, _ = c.Str(FSCronStoreParamsConvertCronEnvName)
	res.CleanupCron, _ = c.Str(FSCronStoreParamsCleanupCronEnvName)

	res.Dir, _ = c.Str(FSCronStoreParamsDirEnvName)
	res.Logger = logger

	if err := res.PrepareAndValidate(); err != nil {
		return nil, err
	}

	return res, nil
}

func (p *FSCronStoreParams) PrepareAndValidate() error {
	if p == nil {
		return fmt.Errorf("nft.FSCronStoreParams is nil for FSCronStore")
	}

	if p.prepared {
		return nil
	}

	var errs []error

	if p.Dir == "" {
		p.Dir = os.TempDir()
	}

	if p.CleanupCron == "" {
		p.CleanupCron = DefaultCleanupCron
	}

	if p.ConvertCron == "" {
		p.ConvertCron = DefaultConvertV4Cron
	}

	if _, err := cron.ParseStandard(p.ConvertCron); err != nil {
		errs = append(errs, fmt.Errorf("invalid convert cron '%s': %w", p.ConvertCron, err))
	}

	if _, err := cron.ParseStandard(p.CleanupCron); err != nil {
		errs = append(errs, fmt.Errorf("invalid cleanup cron '%s': %w", p.CleanupCron, err))
	}

	if len(p.Countries) == 0 {
		errs = append(errs, fmt.Errorf("countries not passed"))
	}

	if len(errs) > 0 {
		e := make([]error, 0, len(errs)+1)
		e = append(e, fmt.Errorf("invalid nft.FSCronStoreParams"))
		e = append(e, errs...)

		return errors.Join(e...)
	}

	countries := make([]string, 0, len(p.Countries))
	for _, c := range p.Countries {
		countries = append(countries, countyPreparator(c))
	}
	p.Countries = countries

	p.prepared = true

	return nil
}

func countyPreparator(c string) string {
	return strings.ToUpper(c)
}
