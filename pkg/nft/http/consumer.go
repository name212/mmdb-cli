// Copyright 2026
// license that can be found in the LICENSE file.

package http

import (
	"net/http"
	"strings"

	nftstore "github.com/name212/mmdb-cli/pkg/nft/store"
	"github.com/name212/mmdb-cli/pkg/store"
)

func NewConsumer(s *nftstore.FSCronStore) func(r *http.Request) (store.ROStore, bool) {
	return func(r *http.Request) (store.ROStore, bool) {
		country := r.URL.Query().Get("country")
		if country == "" {
			return nil, false
		}

		return s.GetCountryStore(strings.ToUpper(country))
	}
}
