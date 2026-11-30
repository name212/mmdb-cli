// Copyright 2026
// license that can be found in the LICENSE file.

package fs

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"

	"github.com/name212/mmdb-cli/pkg/utils/sort"
)

func FindFilesSort(dir string, re *regexp.Regexp, sortableExtractor sort.SortableExtractor, fullPath ...bool) ([]string, error) {
	indexes := make([]string, 0, 4)
	pathToIndex := make(map[string]string)

	err := filepath.Walk(dir, func(path string, info fs.FileInfo, err error) error {
		if info.IsDir() {
			return nil
		}

		n := info.Name()

		if !re.MatchString(n) {
			return nil
		}

		t := sortableExtractor.ExtractForSort(n)

		pathToIndex[n] = t

		if t != "" {
			indexes = append(indexes, t)
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("cannot walk dir '%s': %w", dir, err)
	}

	postSort := noFull
	if len(fullPath) == 0 || fullPath[0] {
		postSort = func(p string) string {
			return filepath.Join(dir, p)
		}
	}

	return sortableExtractor.Sort(indexes, pathToIndex, postSort), nil
}

func noFull(p string) string {
	return p
}
