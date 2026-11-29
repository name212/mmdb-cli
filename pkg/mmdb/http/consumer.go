package http

import (
	"net/http"

	"github.com/name212/mmdb-cli/pkg/store"
)

func NewConsumer(s store.ROStore) func(r *http.Request) (store.ROStore, bool) {
	return func(r *http.Request) (store.ROStore, bool) {
		return s, true
	}
}
