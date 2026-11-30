// Copyright 2026
// license that can be found in the LICENSE file.

package cron

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

func StartWithStopGoroutine(ctx context.Context, c *cron.Cron, stopTimeout time.Duration, waitStopCh chan struct{}, l *slog.Logger) {
	logInfo := func(msg string, attrs ...any) {
		if l == nil {
			return
		}

		l.Info(msg, attrs...)
	}

	logError := func(msg string, err error) {
		if l == nil {
			return
		}

		l.Error(msg, slog.String("error", err.Error()))
	}

	c.Start()
	go func() {
		<-ctx.Done()

		stopTimeoutStr := stopTimeout.String()

		logInfo(
			"receive done signal, stop cron...",
			slog.String("wait_timeout", stopTimeoutStr),
		)

		if waitStopCh != nil {
			defer func() {
				close(waitStopCh)
			}()
		}

		stopCtx := c.Stop()

		select {
		case <-stopCtx.Done():
			stopErr := stopCtx.Err()
			if stopErr != nil && !errors.Is(stopErr, context.Canceled) {
				logError("stop cron returns error", stopErr)
				return
			}
			logInfo("cron stopped")
		case <-time.After(stopTimeout):
			logError("stop cron timeout", fmt.Errorf("stop timeout %s", stopTimeoutStr))
		}
	}()
}
