// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

const repo = "alexknip-producer/pitchmaschine"
const moduleName = "pitch-engine-win64.dll"
const limit = 16 << 20

var tagPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,100}$")

type engineVersion struct {
	Tag    string
	ABI    int
	SHA256 string
	Size   int
}
type history struct {
	Current  engineVersion
	Previous engineVersion
}
type updater struct {
	cache, api, raw string
	client          *http.Client
	probe           func(string) error
}

func (v engineVersion) validate() error {
	h, err := hex.DecodeString(v.SHA256)
	if err != nil || len(h) != 32 || !tagPattern.MatchString(v.Tag) || v.ABI != 1 || v.Size <= 0 || v.Size > limit {
		return fmt.Errorf("несовместимое описание движка")
	}
	return nil
}
func (v engineVersion) verify(b []byte) bool {
	return v.validate() == nil && len(b) == v.Size && fmt.Sprintf("%x", sha256.Sum256(b)) == v.SHA256
}
func (u updater) path(v engineVersion) string { return filepath.Join(u.cache, v.SHA256+".dll") }
func (u updater) valid(v engineVersion) bool {
	if v.validate() != nil {
		return false
	}
	b, e := os.ReadFile(u.path(v))
	return e == nil && v.verify(b)
}
func (u updater) saved() history {
	var h history
	b, _ := os.ReadFile(filepath.Join(u.cache, "versions.json"))
	if json.Unmarshal(b, &h) != nil {
		return history{}
	}
	if !u.valid(h.Previous) {
		h.Previous = engineVersion{}
	}
	if !u.valid(h.Current) {
		h.Current = h.Previous
		h.Previous = engineVersion{}
	}
	return h
}
func atomicFile(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func (u updater) fetch(ctx context.Context, url string, n int) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "Pitchmaschine-Live/1")
	res, e := u.client.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, int64(n)+1))
	if len(b) > n {
		return nil, fmt.Errorf("файл превышает лимит размера")
	}
	return b, e
}
func (u updater) install(h history, v engineVersion, b []byte) (history, error) {
	if !v.verify(b) {
		return h, fmt.Errorf("ошибка размера или SHA-256")
	}
	if !u.valid(v) {
		if e := atomicFile(u.path(v), b); e != nil {
			return h, e
		}
	}
	if e := u.probe(u.path(v)); e != nil {
		return h, fmt.Errorf("проверка аудиодвижка: %w", e)
	}
	next := history{Current: v, Previous: h.Current}
	if h.Current.SHA256 == v.SHA256 {
		next.Previous = h.Previous
	}
	data, _ := json.Marshal(next)
	if e := atomicFile(filepath.Join(u.cache, "versions.json"), data); e != nil {
		return h, e
	}
	return next, nil
}
func (u updater) latest(ctx context.Context, h history) (history, error) {
	b, e := u.fetch(ctx, u.api+"/repos/"+repo+"/releases/latest", 1<<20)
	if e != nil {
		return h, e
	}
	var r struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if json.Unmarshal(b, &r) != nil || !tagPattern.MatchString(r.Tag) || r.Draft || r.Prerelease {
		return h, fmt.Errorf("неподходящий релиз")
	}
	base := u.raw + "/" + repo + "/" + r.Tag + "/tools/live/release/"
	b, e = u.fetch(ctx, base+"manifest.json", 8192)
	if e != nil {
		return h, e
	}
	var v engineVersion
	if json.Unmarshal(b, &v) != nil || v.validate() != nil || v.Tag != r.Tag {
		return h, fmt.Errorf("релиз не содержит совместимый движок")
	}
	if v == h.Current && u.valid(v) {
		return h, nil
	}
	b, e = u.fetch(ctx, base+moduleName, v.Size)
	if e != nil {
		return h, e
	}
	return u.install(h, v, b)
}
