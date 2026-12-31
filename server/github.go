package server

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// github reads and writes files in one branch of a repository through the
// contents API, so the files live in the repository rather than on this
// machine: each write is a commit, and nothing written is ever only here.
type github struct {
	client *http.Client
	// api is the API's base URL, which tests point at a fake.
	api    string
	repo   string // owner/name
	branch string
	token  string
}

// remoteFile is a file as last read from or written to the branch.
type remoteFile struct {
	data []byte
	// sha is the git blob hash of data, which a write has to name to say
	// which version of the file it replaces.
	sha string
	// etag lets a later read ask whether the file has changed, which a
	// conditional request answers without costing any of the rate limit.
	etag string
}

var (
	errNotModified = errors.New("not modified")
	// errConflict means the file changed on the branch since it was read, so
	// the write was refused and has to be made again on top of the new
	// version.
	errConflict = errors.New("the file changed on GitHub since it was read")
)

func (g *github) url(path string) string {
	return fmt.Sprintf("%s/repos/%s/contents/%s", g.api, g.repo, path)
}

func (g *github) request(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	return req, nil
}

// get reads a file. Given the etag of the copy already held, it answers
// errNotModified if the file hasn't changed since.
//
// The file is asked for raw rather than as the usual JSON with the contents
// inlined, since the JSON form leaves the contents out of any file over 1 MB
// and the card catalog is twice that. The raw form carries no blob hash, so
// it is worked out here instead.
func (g *github) get(ctx context.Context, path, etag string) (remoteFile, error) {
	req, err := g.request(ctx, http.MethodGet, g.url(path)+"?ref="+g.branch, nil)
	if err != nil {
		return remoteFile{}, fmt.Errorf("failed to build the request for %s: %w", path, err)
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := g.client.Do(req)
	if err != nil {
		return remoteFile{}, fmt.Errorf("failed to read %s from GitHub: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return remoteFile{}, errNotModified
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return remoteFile{}, fmt.Errorf("failed to read %s from GitHub: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		return remoteFile{}, fmt.Errorf("reading %s from GitHub: %s: %s", path, resp.Status, apiMessage(data))
	}
	return remoteFile{data: data, sha: blobSHA(data), etag: resp.Header.Get("ETag")}, nil
}

// put commits new contents for a file, replacing the version whose blob hash
// is sha, and returns the hash of what it wrote. If the file has moved on
// since that version it answers errConflict and writes nothing.
func (g *github) put(ctx context.Context, path string, data []byte, sha, message string) (string, error) {
	body, err := json.Marshal(map[string]string{
		"message": message,
		"content": base64.StdEncoding.EncodeToString(data),
		"sha":     sha,
		"branch":  g.branch,
	})
	if err != nil {
		return "", fmt.Errorf("failed to encode the commit for %s: %w", path, err)
	}
	req, err := g.request(ctx, http.MethodPut, g.url(path), bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to build the request for %s: %w", path, err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to commit %s to GitHub: %w", path, err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read GitHub's answer to committing %s: %w", path, err)
	}

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
	case http.StatusConflict:
		return "", errConflict
	default:
		return "", fmt.Errorf("committing %s to GitHub: %s: %s", path, resp.Status, apiMessage(out))
	}

	var written struct {
		Content struct {
			SHA string `json:"sha"`
		} `json:"content"`
	}
	if err := json.Unmarshal(out, &written); err != nil {
		return "", fmt.Errorf("failed to parse GitHub's answer to committing %s: %w", path, err)
	}
	return written.Content.SHA, nil
}

// blobSHA is the hash git files a blob under, which is what the contents API
// means by a file's sha.
func blobSHA(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// apiMessage pulls the explanation out of an API error, which is usually more
// use than the status line alone, e.g. "Bad credentials".
func apiMessage(body []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return e.Message
	}
	return strings.TrimSpace(string(body))
}
