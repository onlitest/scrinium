package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// statusError is an answer other than 2xx.
type statusError struct {
	url  string
	code int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%s answers %d %s", e.url, e.code, http.StatusText(e.code))
}

func notFound(err error) bool {
	var s *statusError
	return errors.As(err, &s) && s.code == http.StatusNotFound
}

// temporary reports whether a wait should go on after err: network trouble and
// server errors pass, a refusal does not.
func temporary(err error) bool {
	var s *statusError
	if !errors.As(err, &s) {
		return true
	}
	return s.code >= 500 || s.code == http.StatusNotFound || s.code == http.StatusTooManyRequests || s.code == http.StatusRequestTimeout
}

// gitlab calls the API of one project. header and token authenticate; without
// a token it reads what is public.
type gitlab struct {
	api, project  string
	header, token string
}

var httpClient = &http.Client{
	Timeout: 30 * time.Minute, // the longest upload
	// Both sites send downloads to an object storage, and Go would send our
	// headers along: a token must not leave its site.
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.Host != via[0].URL.Host {
			req.Header.Del("PRIVATE-TOKEN")
			req.Header.Del("JOB-TOKEN")
			req.Header.Del("Authorization")
		}
		return nil
	},
}

func (g gitlab) do(ctx context.Context, method, address string, body io.Reader, size int64) (*http.Response, error) {
	header := http.Header{}
	if g.token != "" && strings.HasPrefix(address, g.api+"/") {
		header.Set(g.header, g.token)
	}
	return request(ctx, method, address, header, body, size)
}

// request sends a request; an answer other than 2xx is an error.
func request(ctx context.Context, method, address string, header http.Header, body io.Reader, size int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, err
	}
	req.Header = header
	if body != nil {
		req.ContentLength = size
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		res.Body.Close()
		return nil, &statusError{address, res.StatusCode}
	}
	return res, nil
}

func (g gitlab) read(ctx context.Context, address string) ([]byte, error) {
	res, err := g.do(ctx, http.MethodGet, address, nil, 0)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(res.Body)
}

func (g gitlab) readJSON(ctx context.Context, address string, into any) error {
	data, err := g.read(ctx, address)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", address, err)
	}
	return nil
}

// download copies a file into w and returns its SHA-256.
func (g gitlab) download(ctx context.Context, address string, w io.Writer) (string, error) {
	res, err := g.do(ctx, http.MethodGet, address, nil, 0)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(w, hash), res.Body); err != nil {
		return "", fmt.Errorf("%s: %w", address, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (g gitlab) projectURL() string { return g.api + "/projects/" + g.project }

// packageURL is where the files of a version live in the Package Registry.
func (g gitlab) packageURL(tag, file string) string {
	return g.projectURL() + "/packages/generic/scrinium/" + tag + "/" + file
}

func (g gitlab) upload(ctx context.Context, tag, file string, body io.Reader, size int64) error {
	res, err := g.do(ctx, http.MethodPut, g.packageURL(tag, file), body, size)
	if err != nil {
		return fmt.Errorf("upload of %s: %w", file, err)
	}
	return res.Body.Close()
}

func (g gitlab) uploadFile(ctx context.Context, tag, file, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	return g.upload(ctx, tag, file, f, info.Size())
}

type pipeline struct {
	Status string `json:"status"`
	WebURL string `json:"web_url"`
}

// lastPipeline returns the most recent pipeline of a ref on a commit, or nil.
func (g gitlab) lastPipeline(ctx context.Context, ref, commit string) (*pipeline, error) {
	var found []pipeline
	query := url.Values{"ref": {ref}, "sha": {commit}}
	if err := g.readJSON(ctx, g.projectURL()+"/pipelines?"+query.Encode(), &found); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return &found[0], nil
}
