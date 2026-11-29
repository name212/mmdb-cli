// Copyright 2026
// license that can be found in the LICENSE file.

package env

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var ErrNotAppendToResultSlice = fmt.Errorf("will not append")

type ConsumerFunc func(string) string

type EnvsConsumer struct {
	prefix     string
	envConsume ConsumerFunc
	entryDelim string
	valDelim   string
}

func NewEnvsConsumer(prefix string) *EnvsConsumer {
	return &EnvsConsumer{
		prefix:     strings.TrimSuffix(prefix, "_"),
		envConsume: os.Getenv,
	}
}

func (c *EnvsConsumer) WithConsumeFunc(f ConsumerFunc) *EnvsConsumer {
	if f != nil {
		c.envConsume = f
	}

	return c
}

func (c *EnvsConsumer) WithMapDelimiter(entryDelim, valDelim string) *EnvsConsumer {
	if entryDelim != "" {
		c.entryDelim = entryDelim
	}

	if valDelim != "" {
		c.valDelim = valDelim
	}

	return c
}

func (c *EnvsConsumer) Str(name string, required ...bool) (string, error) {
	return c.consumeFull(c.fullName(name), required)
}

func (c *EnvsConsumer) Bool(name string, required ...bool) (bool, error) {
	s, err := c.consumeFull(c.fullName(name), required)
	if err != nil {
		return false, err
	}

	if s == "" {
		return false, nil
	}

	s = strings.ToLower(s)

	return s == "true" || s == "1" || s == "yes", nil
}

func (c *EnvsConsumer) Int(name string, required ...bool) (int, error) {
	name = c.fullName(name)

	s, err := c.consumeFull(name, required)
	if err != nil {
		return 0, err
	}

	if s == "" {
		return 0, nil
	}

	v, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("cannot parse int val '%s' for '%s': %w", s, name, err)
	}

	return int(v), nil
}

func (c *EnvsConsumer) Duration(name string, required ...bool) (time.Duration, error) {
	name = c.fullName(name)

	s, err := c.consumeFull(name, required)
	if err != nil {
		return 0, err
	}

	if s == "" {
		return 0, nil
	}

	v, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("cannot parse duration val '%s' for '%s': %w", s, name, err)
	}

	return v, nil
}

func (c *EnvsConsumer) Slice[T any](name string, parser func(string) (T, error), required ...bool) ([]T, error) {
	name = c.fullName(name)

	if parser == nil {
		return nil, fmt.Errorf("parser not passed for %s", name)
	}

	if c.entryDelim == "" {
		return nil, fmt.Errorf("entries delimiter not passed for %s", name)
	}

	res := make([]T, 0)

	envStr, err := c.consumeFull(name, required)
	if err != nil {
		return nil, err
	}

	if envStr == "" {
		return res, nil
	}

	for indx, entry := range strings.Split(envStr, c.entryDelim) {
		v, err := parser(entry)
		if err != nil {
			if errors.Is(err, ErrNotAppendToResultSlice) {
				continue
			}
			return nil, fmt.Errorf("entry %d cannot parsed for %s: %w", indx, name, err)
		}

		res = append(res, v)
	}

	return res, nil
}

func dummyStringParser(v string) (string, error) {
	return v, nil
}

func trimStringParser(v string) (string, error) {
	t := strings.TrimSpace(v)
	if t == "" {
		return "", ErrNotAppendToResultSlice
	}

	return t, nil
}

func (c *EnvsConsumer) StringSlice(name string, required ...bool) ([]string, error) {
	return c.Slice(name, dummyStringParser, required...)
}
func (c *EnvsConsumer) StringSliceTrimmed(name string, required ...bool) ([]string, error) {
	res, err := c.Slice(name, trimStringParser, required...)
	if err != nil {
		return nil, err
	}

	if len(res) == 0 && (len(required) > 0 && required[0]) {
		return nil, fmt.Errorf("got empty strings slice for %s and it is required", c.fullName(name))
	}

	return res, nil
}

func (c *EnvsConsumer) Map(name string, required ...bool) (map[string]string, error) {
	name = c.fullName(name)

	if c.entryDelim == "" {
		return nil, fmt.Errorf("entries delimiter not passed for %s", name)
	}

	if c.valDelim == "" {
		return nil, fmt.Errorf("key/val delimiter not passed for %s", name)
	}

	if c.valDelim == c.entryDelim {
		return nil, fmt.Errorf("key/val and entries delimiters should different for %s", name)
	}

	res := make(map[string]string)

	envStr, err := c.consumeFull(name, required)
	if err != nil {
		return nil, err
	}

	if envStr == "" {
		return res, nil
	}

	for indx, entry := range strings.Split(envStr, c.entryDelim) {
		kv := strings.Split(entry, c.valDelim)
		l := len(kv)
		if l != 2 {
			return nil, fmt.Errorf("entry %d for %s has %d parts should be 2", indx, name, l)
		}

		k := kv[0]

		if k == "" {
			return nil, fmt.Errorf("entry %d for %s has empty key", indx, name)
		}

		if _, ok := res[k]; ok {
			return nil, fmt.Errorf("entry %d for %s already has key '%s'", indx, name, k)
		}

		res[k] = kv[1]
	}

	return res, nil
}

func (c *EnvsConsumer) fullName(name string) string {
	if c.prefix == "" {
		return name
	}

	return fmt.Sprintf("%s_%s", c.prefix, name)
}

func (c *EnvsConsumer) consumeFull(name string, required []bool) (string, error) {
	r := c.envConsume(name)

	if r == "" {
		if len(required) > 0 && required[0] {
			return "", fmt.Errorf("env %s is required", name)
		}
	}

	return r, nil
}
