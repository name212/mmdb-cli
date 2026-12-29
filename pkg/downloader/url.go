// Copyright 2026
// license that can be found in the LICENSE file.

package downloader

import (
	"bytes"
	"fmt"
	"net/url"
	"text/template"

	"github.com/name212/mmdb-cli/pkg/utils/env"
)

const (
	URLHeadersSeparator = ";;"
	URLHeaderSeparator  = "="

	URLTemplateEnvName  = "DOWNLOADER_URL"
	URLTokenEnvName     = "DOWNLOADER_TOKEN"
	URLInsecureEnvName  = "DOWNLOADER_INSECURE"
	URLHeadersEnvName   = "DOWNLOADER_HEADERS"
	URLUserAgentEnvName = "DOWNLOADER_USER_AGENT"
)

var (
	ErrEmptyEnvURL = fmt.Errorf("empty url")
)

type URL struct {
	// URL template use {{token}} for set token
	Template string
	// Access token to download
	Token    string
	Insecure bool

	UserAgent string

	// If passed add add headers to request
	// for add token use {{token}}
	HeadersTemplates map[string]string

	preparedURL     *url.URL
	preparedHeaders map[string]string
	err             error
}

func ExtractURLFromEnvs(prefix string) (*URL, error) {
	c := env.NewEnvsConsumer(prefix).WithMapDelimiter(URLHeadersSeparator, URLHeaderSeparator)

	uStr, err := c.Str(URLTemplateEnvName, true)
	if err != nil {
		return nil, fmt.Errorf("%w for for downloader url with prefix '%s' %w", ErrEmptyEnvURL, prefix, err)
	}

	headers, err := c.Map(URLHeadersEnvName)
	if err != nil {
		return nil, fmt.Errorf("cannot extract headers for downloader url with prefix '%s': %w", prefix, err)
	}

	insecure, _ := c.Bool(URLInsecureEnvName)
	token, _ := c.Str(URLTokenEnvName)
	userAgent, _ := c.Str(URLUserAgentEnvName)

	u := &URL{
		Template:         uStr,
		HeadersTemplates: headers,
		Insecure:         insecure,
		Token:            token,
		UserAgent:        userAgent,
	}

	if err := u.InitAndValidate(); err != nil {
		return nil, fmt.Errorf("incorrect downloader url with prefix '%s': %w", prefix, err)
	}

	return u, nil
}

func (u *URL) InitAndValidate() error {
	if u.err != nil {
		return u.err
	}

	if u.preparedURL != nil && u.preparedHeaders != nil {
		return nil
	}

	urlStr := u.Template
	token := u.Token

	if urlStr == "" {
		return u.setErr("destination url template not passed")
	}

	var err error
	urlStr, err = executeTokenTemplate("url", urlStr, token)
	if err != nil {
		return u.setErr("%s", err.Error())
	}

	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return u.setErr("Cannot parse url: %v", err)
	}

	headers := make(map[string]string)

	for k, v := range u.HeadersTemplates {
		v, err = executeTokenTemplate(
			fmt.Sprintf("header: %s", k),
			v,
			token,
		)

		if err != nil {
			return u.setErr("cannot execute token template value for header '%s': %v", k, err)
		}

		headers[k] = v
	}

	u.preparedURL = parsedURL
	u.preparedHeaders = headers

	return nil
}

func (u *URL) setErr(f string, args ...any) error {
	u.err = fmt.Errorf(f, args...)

	return u.err
}

func executeTokenTemplate(name, tplStr, token string) (string, error) {
	if token == "" {
		return tplStr, nil
	}

	var err error

	tpl := template.New("tt-token")
	tpl, err = tpl.Parse(tplStr)
	if err != nil {
		return "", fmt.Errorf("cannot parse %s template: %v", name, err)
	}

	data := map[string]any{
		"token": token,
	}

	out := new(bytes.Buffer)

	err = tpl.Execute(out, data)
	if err != nil {
		return "", fmt.Errorf("cannot execute %s template: %v", name, err)
	}

	return out.String(), nil
}
