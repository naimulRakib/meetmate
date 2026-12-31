// Command package makes one file with everything a Linux server needs, so the
// server itself needs neither Go nor Node:
//
//	go run ./tools/package            # ARM, such as Oracle's free server
//	go run ./tools/package -arch amd64
//
// It never contains .env or the database.
package main

import (
	"archive/tar"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	log.SetFlags(0)
	arch := flag.String("arch", "arm64", "arm64 or amd64")
	flag.Parse()
	if *arch != "arm64" && *arch != "amd64" {
		log.Fatal("-arch must be arm64 or amd64")
	}
	if _, err := os.Stat("go.mod"); err != nil {
		log.Fatal("run this from the project folder")
	}
	if _, err := os.Stat("web/node_modules"); err != nil {
		run("web", nil, "npm", "ci")
	}
	run("web", nil, "npm", "run", "build")
	tmp, err := os.MkdirTemp("", "meetmate-package-")
	must(err)
	defer os.RemoveAll(tmp)
	target := []string{"GOOS=linux", "GOARCH=" + *arch, "CGO_ENABLED=0"}
	run(".", target, "go", "build", "-trimpath", "-o", filepath.Join(tmp, "meetmate"), "./cmd/meetmate")
	run(".", target, "go", "build", "-trimpath", "-o", filepath.Join(tmp, "admin-password"), "./tools/admin-password")

	must(os.MkdirAll("dist", 0o755))
	name := filepath.Join("dist", "meetmate-linux-"+*arch+".tar.gz")
	f, err := os.Create(name)
	must(err)
	zip := gzip.NewWriter(f)
	out := tar.NewWriter(zip)
	add(out, filepath.Join(tmp, "meetmate"), "meetmate/app/meetmate", 0o755)
	add(out, filepath.Join(tmp, "admin-password"), "meetmate/app/admin-password", 0o755)
	addAll(out, "web/dist", "meetmate/app/web")
	addAll(out, "config", "meetmate/app/config")
	add(out, "deploy/install.sh", "meetmate/install.sh", 0o755)
	add(out, "deploy/meetmate.service", "meetmate/meetmate.service", 0o644)
	add(out, "deploy/Caddyfile", "meetmate/Caddyfile", 0o644)
	must(out.Close())
	must(zip.Close())
	must(f.Close())
	fmt.Printf("\nMade %s. Next: deploy/GUIDE.md, step 5.\n", name)
}

func addAll(out *tar.Writer, from, to string) {
	must(filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err == nil {
			add(out, p, to+"/"+filepath.ToSlash(rel), 0o644)
		}
		return err
	}))
}

func add(out *tar.Writer, from, to string, mode int64) {
	f, err := os.Open(from)
	must(err)
	defer f.Close()
	info, err := f.Stat()
	must(err)
	must(out.WriteHeader(&tar.Header{Name: to, Mode: mode, Size: info.Size(), ModTime: info.ModTime(), Format: tar.FormatPAX}))
	_, err = io.Copy(out, f)
	must(err)
}

func run(dir string, env []string, name string, args ...string) {
	c := exec.Command(name, args...)
	c.Dir, c.Env, c.Stdout, c.Stderr = dir, append(os.Environ(), env...), os.Stdout, os.Stderr
	must(c.Run())
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
