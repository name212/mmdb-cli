// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path"
	"time"

	"github.com/name212/mmdb-cli/pkg/store"
)

type writeStats struct {
	written           map[string]int
	notMatchCountry   int
	notMatchIPVersion int
}

type nftWriter struct {
	tmps         map[string]*os.File
	now          int64
	tmpDir       string
	writtenFirst map[string]struct{}
	stats        writeStats
	version      IPVersion
}

func newNftWriter(version IPVersion, tmpDir string, countries []string) *nftWriter {
	tmps := make(map[string]*os.File, len(countries))

	for _, c := range countries {
		tmps[c] = nil
	}

	written := make(map[string]int, len(countries))
	for _, c := range countries {
		written[c] = 0
	}

	return &nftWriter{
		now:          time.Now().UnixNano(),
		tmpDir:       tmpDir,
		tmps:         tmps,
		writtenFirst: make(map[string]struct{}),
		stats: writeStats{
			written: written,
		},
		version: version,
	}
}

func (w *nftWriter) init() error {
	versionName := w.version.Name()

	for c := range w.tmps {
		cTmpPath := path.Join(w.tmpDir, fmt.Sprintf("__tmp_nft_dest.%s.%s.%d", c, versionName, w.now))
		cTmp, err := os.OpenFile(cTmpPath, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return fmt.Errorf("cannot open tmp nft file for country '%s' path '%s': %w", c, cTmpPath, err)
		}

		w.tmps[c] = cTmp
	}

	for c, tmp := range w.tmps {
		headerStr := fmt.Sprintf(`# %s set for country %s
elements = {
`, versionName, c)

		_, err := tmp.Write([]byte(headerStr))
		if err != nil {
			return fmt.Errorf("cannot write nft table set header for country '%s' to '%s': %w", c, tmp.Name(), err)
		}
	}

	return nil
}

func (w *nftWriter) writePrefix(p *netip.Prefix, country string) error {
	if !w.version.MatchVersion(p) {
		w.stats.notMatchIPVersion++
		return nil
	}

	country = countyPreparator(country)

	f, ok := w.tmps[country]
	if !ok {
		w.stats.notMatchCountry++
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

	w.stats.written[country]++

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

func (s *writeStats) skippedAndWritten(all int) (int, int) {
	w := 0

	for _, c := range s.written {
		w += c
	}

	return w, all - w
}
