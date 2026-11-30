// Copyright 2026
// license that can be found in the LICENSE file.

package sort

import (
	"slices"
	"sort"
)

var _ SortableExtractor = &SortableExtractorFunc{}

type SortablePartExtractor func(path string) string
type PostSortFunc func(path string) string

type SortableExtractor interface {
	ExtractForSort(path string) string
	Sort(indexes []string, pathToIndex map[string]string, postSort PostSortFunc) []string
}

type SortableExtractorFunc struct {
	extractor  SortablePartExtractor
	sorter     func([]string)
}

func NewSortableExtractorFunc(extractor SortablePartExtractor) *SortableExtractorFunc {
	res := &SortableExtractorFunc{
		extractor: extractor,
	}

	return res.WithDesc()
}

func NewSortableExtractorNoExtractor() *SortableExtractorFunc {
	return NewSortableExtractorFunc(NoExtractor)
}

func (s *SortableExtractorFunc) WithAsc() *SortableExtractorFunc {
	return s.withSorter(false)
}

func (s *SortableExtractorFunc) WithDesc() *SortableExtractorFunc {
	return s.withSorter(true)
}

func noReverse([]string) {}

var reverse = slices.Reverse[[]string]

func (s *SortableExtractorFunc) withSorter(desc bool) *SortableExtractorFunc {
	sorter := reverse
	if !desc {
		sorter = noReverse
	}

	s.sorter = sorter

	return s
}

func (s *SortableExtractorFunc) Sort(indexes []string, pathToIndex map[string]string, postSort PostSortFunc) []string {
	if len(pathToIndex) == 0 {
		return nil
	}

	li := len(indexes)
	lMap := len(pathToIndex)

	if li > 0 && li == lMap {
		s.sortStrings(indexes)

		iToPath := make(map[string]string, lMap)

		for p, i := range pathToIndex {
			iToPath[i] = p
		}

		res := make([]string, 0, lMap)
		for _, i := range indexes {
			res = append(res, postSort(iToPath[i]))
		}

		return res
	}

	res := make([]string, 0, lMap)
	for p := range pathToIndex {
		res = append(res, postSort(p))
	}

	s.sortStrings(res)

	return res
}

func (s *SortableExtractorFunc) ExtractForSort(path string) string {
	return s.extractor(path)
}

func (s *SortableExtractorFunc) sortStrings(indexes []string) {
	sort.Strings(indexes)
	s.sorter(indexes)
}

func NoExtractor(_ string) string {
	return ""
}