// Package ingest turns a web page or an uploaded document into plain text for
// the corpus. Everything it returns is untrusted data: it is shown to the
// planner inside <source> tags and never treated as instructions.
package ingest

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const maxPage = 5 << 20

var (
	reDrop   = regexp.MustCompile(`(?is)<(script|style|noscript|svg|template|iframe)[^>]*>.*?</(script|style|noscript|svg|template|iframe)>`)
	reBlock  = regexp.MustCompile(`(?i)</?(p|div|section|article|header|footer|li|ul|ol|h[1-6]|br|tr|table|main|nav|aside|blockquote)[^>]*>`)
	reHead   = regexp.MustCompile(`(?is)<h([1-3])[^>]*>(.*?)</h[1-3]>`)
	reTag    = regexp.MustCompile(`(?s)<[^>]+>`)
	reTitle  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reMeta   = regexp.MustCompile(`(?is)<meta[^>]+name=["']description["'][^>]+content=["']([^"']+)["']`)
	reSpaces = regexp.MustCompile(`[ \t\f\r]+`)
	reBlank  = regexp.MustCompile(`\n\s*\n+`)
)

// HTMLToText keeps headings (as markdown) and visible text.
func HTMLToText(src string) (title, text string) {
	if m := reTitle.FindStringSubmatch(src); m != nil {
		title = strings.TrimSpace(html.UnescapeString(reTag.ReplaceAllString(m[1], "")))
	}
	s := reDrop.ReplaceAllString(src, " ")
	s = reHead.ReplaceAllStringFunc(s, func(h string) string {
		m := reHead.FindStringSubmatch(h)
		return "\n" + strings.Repeat("#", len(m[1])) + " " + reTag.ReplaceAllString(m[2], " ") + "\n"
	})
	s = reBlock.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
	}
	text = strings.TrimSpace(reBlank.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
	if m := reMeta.FindStringSubmatch(src); m != nil {
		text = strings.TrimSpace(html.UnescapeString(m[1])) + "\n\n" + text
	}
	return title, text
}

// FetchURL downloads a page and returns its title and text.
func FetchURL(ctx context.Context, raw string) (title, text string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", errors.New("give a full http(s) address, like https://example.com")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	req.Header.Set("User-Agent", "FortnixRemotionWrap/0.1 (+self-hosted)")
	req.Header.Set("Accept", "text/html,text/plain;q=0.9,*/*;q=0.5")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("could not fetch %s: %w", u.Host, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		return "", "", fmt.Errorf("%s answered %s", u.Host, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxPage))
	if err != nil {
		return "", "", err
	}
	ct := res.Header.Get("Content-Type")
	if strings.Contains(ct, "html") || strings.Contains(strings.ToLower(string(b[:min(len(b), 512)])), "<html") {
		title, text = HTMLToText(string(b))
	} else {
		text = string(b)
	}
	if title == "" {
		title = u.Host + u.Path
	}
	if strings.TrimSpace(text) == "" {
		return "", "", errors.New("the page had no readable text (it may need JavaScript); paste the text instead")
	}
	return title, text, nil
}

// IsText reports whether an uploaded file should become source text.
func IsText(name string) bool {
	if strings.HasSuffix(strings.ToLower(name), ".lottie.json") {
		return false // a Lottie animation, kept as an asset
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".txt", ".csv", ".json", ".html", ".htm", ".rst", ".yaml", ".yml":
		return true
	}
	return false
}

// FileToText converts an uploaded text file.
func FileToText(name string, data []byte) (string, error) {
	if !utf8.Valid(data) {
		return "", errors.New("file is not UTF-8 text")
	}
	s := string(data)
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html", ".htm":
		_, s = HTMLToText(s)
	}
	return s, nil
}

// DotLottieJSON returns the first animation inside a .lottie (dotLottie) zip.
func DotLottieJSON(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("not a valid .lottie file")
	}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "animations/") && strings.HasSuffix(f.Name, ".json") {
			if f.UncompressedSize64 > 20<<20 {
				return nil, errors.New("the animation inside is too large")
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			b, err := io.ReadAll(io.LimitReader(rc, 20<<20))
			if err != nil {
				return nil, err
			}
			if !json.Valid(b) {
				return nil, errors.New("the animation inside is not valid JSON")
			}
			return b, nil
		}
	}
	return nil, errors.New("no animation found inside the .lottie file")
}
