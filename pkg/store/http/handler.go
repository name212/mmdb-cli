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

func AddMuxHandlers(mux *http.ServeMux, path string, s store.ROStore) {
	h := NewHandler(s)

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
	s    store.ROStore
	name string
}

func NewHandler(s store.ROStore) *Handler {
	return &Handler{
		s:    s,
		name: s.Name(),
	}
}

func (h *Handler) Head(w http.ResponseWriter, r *http.Request) {
	t, err := h.s.LatestTime()

	if h.handleErr(w, r, err, t) {
		return
	}

	response.Head(w, r, http.StatusOK, h.baseHeaders(t))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	buf := bytes.NewBuffer(nil)

	n, t, sum, err := h.s.CopyLatest(buf)

	if h.handleErr(w, r, err, t) {
		return
	}

	if n < 1 {
		zeroMsg := "got zero bytes from store"
		response.InternalError(w, r, zeroMsg, fmt.Errorf("%s", zeroMsg))
	}

	headers := response.HeadersWithContentType(content.TypeBytes, h.baseHeaders(t))
	headers[HeaderSum] = sum

	response.OK(w, r, buf.Bytes(), headers)
}

func (h *Handler) baseHeaders(t *time.Time) response.Headers {
	return response.Headers{
		HeaderUnixTime:  fmt.Sprintf("%d", t.UnixNano()),
		HeaderStoreName: h.name,
		HeaderTime:      t.Format(time.RFC3339Nano),
	}
}

func (h *Handler) handleErr(w http.ResponseWriter, r *http.Request, err error, t *time.Time) bool {
	if err != nil {
		if errors.Is(err, store.ErrNotPresent) {
			response.NotFound(w, r)
			return true
		}

		response.InternalError(
			w,
			r,
			"cannot accept store",
			fmt.Errorf("store '%s' error: %w", h.name, err),
		)
		return true
	}

	if t == nil || t.IsZero() {
		response.NotFound(w, r)
		return true
	}

	return false
}
