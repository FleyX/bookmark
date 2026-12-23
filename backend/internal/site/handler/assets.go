package handler

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Vite emits assets/<name>-<8 URL-safe hash characters>.<extension>.
var hashedAsset = regexp.MustCompile(`^assets/[^/]+-[A-Za-z0-9_-]{8}\.[^/.]+$`)

// The embedded web tree is immutable for the lifetime of this process.
func gzipAssets(web fs.FS) (map[string][]byte, error) {
	assets := make(map[string][]byte)
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	err := fs.WalkDir(web, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		switch path.Ext(name) {
		case ".js", ".css":
		default:
			return nil
		}
		data, err := fs.ReadFile(web, name)
		if err != nil {
			return err
		}
		buf.Reset()
		writer.Reset(&buf)
		if _, err := writer.Write(data); err != nil {
			return err
		}
		if err := writer.Close(); err != nil {
			return err
		}
		assets[name] = bytes.Clone(buf.Bytes())
		return nil
	})
	return assets, err
}

func acceptsGzip(header http.Header) bool {
	var gzipQ, wildcard, identity float64
	explicit := false
	for _, line := range header.Values("Accept-Encoding") {
		for item := range strings.SplitSeq(line, ",") {
			coding, param, hasParam := strings.Cut(item, ";")
			q := 1.0
			if hasParam {
				key, value, ok := strings.Cut(param, "=")
				weight, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") || err != nil || !(weight >= 0 && weight <= 1) {
					return false
				}
				q = weight
			}
			switch strings.ToLower(strings.TrimSpace(coding)) {
			case "gzip", "x-gzip":
				explicit, gzipQ = true, q
			case "*":
				wildcard = q
			case "identity":
				identity = q
			}
		}
	}
	if !explicit {
		gzipQ = wildcard
	}
	return gzipQ > 0 && gzipQ >= identity
}
