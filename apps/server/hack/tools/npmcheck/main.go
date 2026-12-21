// Command npmcheck 在本地核对 pnpm 锁文件与 OSV npm 快照，不向第三方服务发送依赖清单。
package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
	"gopkg.in/yaml.v3"
)

type event struct {
	Introduced   string
	Fixed        string
	LastAffected string `json:"last_affected"`
	Limit        string
}

type affectedRange struct {
	Type   string
	Events []event
}

type advisory struct {
	ID        string
	Withdrawn string
	Affected  []struct {
		Package  struct{ Ecosystem, Name string }
		Versions []string
		Ranges   []affectedRange
	}
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: npmcheck pnpm-lock.yaml npm.zip")
		os.Exit(2)
	}
	hits, err := check(os.Args[1], os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, hit := range hits {
		fmt.Println(hit)
	}
	fmt.Printf("package/advisory pairs: %d\n", len(hits))
	if len(hits) > 0 {
		os.Exit(1)
	}
}

func check(lockPath, dbPath string) ([]string, error) {
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return nil, err
	}
	var lock struct{ Packages map[string]any }
	if err = yaml.Unmarshal(raw, &lock); err != nil {
		return nil, err
	}
	if len(lock.Packages) == 0 {
		return nil, errors.New("empty pnpm package list")
	}
	packages := make(map[string][]string)
	for id := range lock.Packages {
		pos := strings.LastIndexByte(id, '@')
		if pos <= 0 || !semver.IsValid("v"+id[pos+1:]) {
			return nil, fmt.Errorf("unsupported package version %q", id)
		}
		packages[id[:pos]] = append(packages[id[:pos]], id[pos+1:])
	}
	db, err := zip.OpenReader(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	hits := make(map[string]struct{})
	records := 0
	for _, file := range db.File {
		if !strings.HasSuffix(file.Name, ".json") {
			continue
		}
		a, err := readRecord(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Name, err)
		}
		if a.Withdrawn != "" {
			continue
		}
		for _, item := range a.Affected {
			if item.Package.Ecosystem != "npm" {
				continue
			}
			records++
			for _, version := range packages[item.Package.Name] {
				found := slices.Contains(item.Versions, version)
				for _, r := range item.Ranges {
					if r.Type == "GIT" && len(item.Versions) > 0 {
						continue
					}
					ok, err := r.matches(version)
					if err != nil {
						return nil, fmt.Errorf("%s %s: %w", a.ID, item.Package.Name, err)
					}
					found = found || ok
				}
				if found {
					hits[item.Package.Name+"@"+version+" "+a.ID] = struct{}{}
				}
			}
		}
	}
	if records == 0 {
		return nil, errors.New("no active npm records in OSV snapshot")
	}
	fmt.Printf("locked packages: %d, npm records: %d\n", len(lock.Packages), records)
	return slices.Sorted(maps.Keys(hits)), nil
}

func readRecord(file *zip.File) (advisory, error) {
	var a advisory
	if file.UncompressedSize64 > 32<<20 {
		return a, errors.New("oversized OSV record")
	}
	reader, err := file.Open()
	if err != nil {
		return a, err
	}
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	if err != nil {
		return a, err
	}
	if err = json.Unmarshal(raw, &a); err != nil {
		return a, err
	}
	if a.ID == "" {
		return a, errors.New("missing OSV ID")
	}
	return a, nil
}

// OSV 区间从 introduced 到 fixed（不含）或 last_affected（含）。同一条公告可以包含多个区间。
func (r affectedRange) matches(version string) (bool, error) {
	if r.Type != "SEMVER" && r.Type != "ECOSYSTEM" || len(r.Events) == 0 {
		return false, fmt.Errorf("unsupported OSV range %q", r.Type)
	}
	v := "v" + version
	active := false
	for _, e := range r.Events {
		boundary := "v" + e.Introduced + e.Fixed + e.LastAffected + e.Limit
		if !semver.IsValid(boundary) {
			return false, fmt.Errorf("invalid boundary %q", boundary)
		}
		cmp := semver.Compare(v, boundary)
		switch {
		case e.Introduced != "":
			active = e.Introduced == "0" || cmp >= 0
		case e.LastAffected != "":
			if active && cmp <= 0 {
				return true, nil
			}
			active = false
		default:
			if active && cmp < 0 {
				return true, nil
			}
			active = false
		}
	}
	return active, nil
}
