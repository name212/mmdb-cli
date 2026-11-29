// Copyright 2026
// license that can be found in the LICENSE file.

package cron

import (
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/name212/govalue"
	"github.com/robfig/cron/v3"
)

type PanicHandler struct {
	l   *slog.Logger
	job cron.Job
}

func PanicWrapper(l *slog.Logger) cron.JobWrapper {
	return func(j cron.Job) cron.Job {
		return NewPanicHandler(j, l)
	}
}

func PanicWrapperOpt(l *slog.Logger) cron.Option {
	return cron.WithChain(PanicWrapper(l))
}

func NewPanicHandler(job cron.Job, l *slog.Logger) *PanicHandler {
	return &PanicHandler{
		l:   l,
		job: job,
	}
}

func (h *PanicHandler) Run() {
	defer func() {
		err := recover()
		if govalue.Nil(err) {
			return
		}

		stack := debug.Stack()

		l := h.l
		if l == nil {
			l = slog.Default()
		}

		l.Error(
			"cronjob panicked",
			slog.String("error", fmt.Sprintf("%v", err)),
			slog.Bool("panic", true),
			slog.String("stack", string(stack)),
		)
	}()

	h.job.Run()
}
