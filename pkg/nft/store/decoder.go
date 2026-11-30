// Copyright 2026
// license that can be found in the LICENSE file.

package store

import (
	"fmt"

	mmdb "github.com/oschwald/maxminddb-golang/v2"
)

type countryRecord struct {
	ISOCode string `maxminddb:"country_code"`
}

type mmdbRecord struct {
	Country struct {
		ISOCode string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
}

type mmdbEntryDecoder struct {
	country   *countryRecord
	mmdb      *mmdbRecord
	asCountry bool
}

func newDecoder() *mmdbEntryDecoder {
	return &mmdbEntryDecoder{
		country: &countryRecord{},
		mmdb:    &mmdbRecord{},
	}
}

func (d *mmdbEntryDecoder) next(i int, entry *mmdb.Result) error {
	if !entry.Found() {
		d.mmdb.Country.ISOCode = ""
		d.country.ISOCode = ""
		return nil
	}

	d.asCountry = false

	countryErr := entry.Decode(d.country)
	if countryErr == nil {
		d.asCountry = true
		return nil
	}

	mmdbErr := entry.Decode(d.mmdb)
	if mmdbErr == nil {
		return nil
	}

	return fmt.Errorf("cannot decode %d mmdb network entry country record err: '%w' mmdb record err: '%w'", i, countryErr, mmdbErr)
}

func (d *mmdbEntryDecoder) curCountry() string {
	if d.asCountry {
		return d.country.ISOCode
	}

	return d.mmdb.Country.ISOCode
}
