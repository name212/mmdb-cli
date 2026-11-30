# Copyright 2026
# license that can be found in the LICENSE file.

include $(CURDIR)/makefile-go/include.mk.inc

export HELP_LIBRARIES_FIRST = true

export HELP_LIBRARIES_OUT = $(CURDIR)/makefile-go

lint: go/lint
lint/fix: go/lint/fix
license: go/check/license
