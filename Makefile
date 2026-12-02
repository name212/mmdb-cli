# Copyright 2026
# license that can be found in the LICENSE file.

include $(CURDIR)/makefile-go/include.mk.inc

export HELP_LIBRARIES_FIRST = true

export HELP_LIBRARIES_OUT = $(CURDIR)/makefile-go

lint: go/lint ## Lint code

lint/fix: go/lint/fix ## Lint and fix code

license: go/check/license ## Check license comment present

tidy: go/tidy ## Run go mod tidy

.PHONY: lint lint/fix license tidy