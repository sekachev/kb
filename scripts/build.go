// Run from the repository root with go run ./scripts/build.go.
package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if err := os.MkdirAll("dist", 0755); err != nil {
		log.Fatal(err)
	}
	var sums strings.Builder
	for _, system := range []string{"darwin", "linux", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := "kb-" + system + "-" + arch
			if system == "windows" {
				name += ".exe"
			}
			dest := filepath.Join("dist", name)
			fmt.Println(dest)
			cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", dest, "./cmd/kb")
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+system, "GOARCH="+arch)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				log.Fatal(err)
			}
			data, err := os.ReadFile(dest)
			if err != nil {
				log.Fatal(err)
			}
			fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
		}
	}
	if err := os.WriteFile(filepath.Join("dist", "SHA256SUMS"), []byte(sums.String()), 0644); err != nil {
		log.Fatal(err)
	}
}
