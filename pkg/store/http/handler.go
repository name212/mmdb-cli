// Copyright 2026
// license that can be found in the LICENSE file.

package http

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/name212/netpacket/l7/http/content"
	"github.com/name212/netpacket/l7/http/server"
	"github.com/name212/netpacket/l7/http/server/response"

	"github.com/name212/mmdb-cli/pkg/store"
)

const (
	HeaderUnixTime  = "Store-Latest-Unix-Time"
	HeaderTime      = "Store-Latest-Time"
	HeaderSum       = "Store-Latest-Checksum"
	HeaderStoreName = "Store-Name"
)

type StoreConsumer func(r *http.Request) (store.ROStore, bool)

func AddMuxHandlers(mux *http.ServeMux, path string, consumer StoreConsumer) {
	if consumer == nil {
		panic("pass nil consumer in AddMuxHandlers")
	}

	h := NewHandler(consumer)

	incorrectMethodErrMsg := "incorrect method, should GET or HEAD"
	incorrectMethodErr := fmt.Errorf("%s", incorrectMethodErrMsg)

	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case server.IsGet(r):
			h.Get(w, r)
			return
		case server.IsHead(r):
			h.Head(w, r)
			return
		default:
			response.Error(w, r, http.StatusBadRequest, incorrectMethodErrMsg, incorrectMethodErr)
			return
		}
	})
}

type Handler struct {
	consumer StoreConsumer
}

func NewHandler(consumer StoreConsumer) *Handler {
	return &Handler{
		consumer: consumer,
	}
}

func (h *Handler) Head(w http.ResponseWriter, r *http.Request) {
	s, found := h.getStore(w, r)
	if !found {
		return
	}

	t, err := s.LatestTime()

	if h.handleErr(w, r, err, t, s.Name()) {
		return
	}

	response.Head(w, r, http.StatusOK, h.baseHeaders(t, s.Name()))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	s, found := h.getStore(w, r)
	if !found {
		return
	}

	buf := bytes.NewBuffer(nil)

	n, t, sum, err := s.CopyLatest(buf)

	if h.handleErr(w, r, err, t, s.Name()) {
		return
	}

	if n < 1 {
		zeroMsg := "got zero bytes from store"
		response.InternalError(w, r, zeroMsg, fmt.Errorf("%s", zeroMsg))
	}

	headers := response.HeadersWithContentType(content.TypeBytes, h.baseHeaders(t, s.Name()))
	headers[HeaderSum] = sum

	response.OK(w, r, buf.Bytes(), headers)
}

func (h *Handler) baseHeaders(t *time.Time, name string) response.Headers {
	return response.Headers{
		HeaderUnixTime:  fmt.Sprintf("%d", t.UnixNano()),
		HeaderStoreName: name,
		HeaderTime:      t.Format(time.RFC3339Nano),
	}
}

func (h *Handler) handleErr(w http.ResponseWriter, r *http.Request, err error, t *time.Time, name string) bool {
	if err != nil {
		if errors.Is(err, store.ErrNotPresent) {
			response.NotFound(w, r)
			return true
		}

		response.InternalError(
			w,
			r,
			"cannot accept store",
			fmt.Errorf("store '%s' error: %w", name, err),
		)
		return true
	}

	if t == nil || t.IsZero() {
		response.NotFound(w, r)
		return true
	}

	return false
}

const StoreNotFoundMsg = "store not found"

var errStoreNotFound = fmt.Errorf("%s", StoreNotFoundMsg)

func (h *Handler) getStore(w http.ResponseWriter, r *http.Request) (store.ROStore, bool) {
	s, ok := h.consumer(r)
	if !ok {
		response.Error(w, r, http.StatusBadRequest, "store not found", errStoreNotFound)
		return nil, false
	}

	return s, true
}
