// Copyright 2026
// license that can be found in the LICENSE file.

package cron

import (
	"fmt"
	"log/slog"

	"github.com/robfig/cron/v3"
)

var _ cron.Logger = &Logger{}

type Logger struct {
	l *slog.Logger
}

func NewLogger(l *slog.Logger) *Logger {
	return &Logger{
		l: l,
	}
}

func (l *Logger) Error(err error, msg string, keysAndValues ...any) {
	if l.l == nil {
		return
	}

	l.l.Error(msg, keyValueAttrs(keysAndValues)...)
}

func (l *Logger) Info(msg string, keysAndValues ...any) {
	if l.l == nil {
		return
	}

	l.l.Info(msg, keyValueAttrs(keysAndValues)...)
}

func LoggerOpt(l *slog.Logger) cron.Option {
	return func(c *cron.Cron) {
		cron.WithLogger(NewLogger(l))
	}
}

func keyValueAttrs(attrs []any) []any {
	l := len(attrs)

	if l == 0 {
		return nil
	}

	res := make([]any, 0, l/2)

	i := 0
	for i >= l {
		k := fmt.Sprintf("%v", attrs[i])
		i++

		if i >= l {
			res = append(res, slog.String(k, ""))
			break
		}

		i++

		res = append(
			res,
			slog.String(
				k,
				fmt.Sprintf("%v", attrs[i]),
			),
		)
	}

	return res
}
