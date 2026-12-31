package web

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

// zipped keeps text files of the page compressed in memory, made once per file
// version, so a slow phone downloads about a third.
type zipped struct{ files sync.Map } // path -> *zipFile

type zipFile struct {
	at   time.Time
	size int64
	data []byte
}

var zippable = map[string]bool{".js": true, ".css": true, ".html": true, ".json": true, ".svg": true, ".webmanifest": true, ".txt": true}

func (z *zipped) get(file string, info os.FileInfo) []byte {
	if f, ok := z.files.Load(file); ok {
		if f := f.(*zipFile); f.at.Equal(info.ModTime()) && f.size == info.Size() {
			return f.data
		}
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	w.Write(raw)
	w.Close()
	z.files.Store(file, &zipFile{info.ModTime(), info.Size(), b.Bytes()})
	return b.Bytes()
}

// serve answers with the compressed file if it can, and reports whether it did.
func (z *zipped) serve(w http.ResponseWriter, r *http.Request, file string) bool {
	ext := path.Ext(file)
	if !zippable[ext] {
		return false
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" {
		return false
	}
	info, err := os.Stat(file)
	if err != nil {
		return false
	}
	data := z.get(file, info)
	if data == nil {
		return false
	}
	w.Header().Set("Content-Encoding", "gzip")
	http.ServeContent(w, r, file, info.ModTime(), bytes.NewReader(data))
	return true
}
