// Package api holds the OpenAPI description of the AB Learning API.
package api

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// routePattern matches mux registrations such as mux.Handle("GET /api/v1/x", ...).
var routePattern = regexp.MustCompile(`mux\.Handle(?:Func)?\("(GET|POST|PUT|PATCH|DELETE) (/[^"]*)"`)

// registeredRoutes scans the API source (not tests or comments) for routes.
func registeredRoutes(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, root := range []string{"../cmd/api", "../internal"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, line := range strings.Split(string(b), "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "//") {
					continue
				}
				for _, m := range routePattern.FindAllStringSubmatch(line, -1) {
					p := m[2]
					if strings.HasSuffix(p, "/") && p != "/" { // subtree, e.g. GET /uploads/
						p += "{path}"
					}
					out[strings.ToLower(m[1])+" "+p] = true
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// documentedRoutes reads "method path" pairs from openapi.yaml (two-space
// indented paths, four-space indented methods).
func documentedRoutes(t *testing.T) map[string]bool {
	t.Helper()
	f, err := os.Open("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]bool{}
	inPaths, path := false, ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "paths:":
			inPaths = true
		case inPaths && line != "" && !strings.HasPrefix(line, " "):
			inPaths = false
		case inPaths && strings.HasPrefix(line, "  /"):
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
		case inPaths && regexp.MustCompile(`^    (get|post|put|patch|delete):$`).MatchString(line):
			out[strings.TrimSuffix(strings.TrimSpace(line), ":")+" "+path] = true
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func diff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// TestOpenAPIMatchesRoutes fails when a route is added or removed without
// updating openapi.yaml, so the spec cannot drift from the server again.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	routes, documented := registeredRoutes(t), documentedRoutes(t)
	if len(routes) < 100 {
		t.Fatalf("found only %d routes; did the registration style change?", len(routes))
	}
	if missing := diff(routes, documented); len(missing) > 0 {
		t.Errorf("routes missing from openapi.yaml:\n  %s", strings.Join(missing, "\n  "))
	}
	if stale := diff(documented, routes); len(stale) > 0 {
		t.Errorf("openapi.yaml documents routes the server does not register:\n  %s", strings.Join(stale, "\n  "))
	}
}

// Permissions passed to RequirePermission directly or via the admin adm() helper.
var permPattern = regexp.MustCompile(`(?:RequirePermission|adm)\("([a-z]+\.[a-z]+)"`)

// TestOpenAPIPermissionsExist checks that every x-permission in the spec is a
// permission the server actually checks somewhere.
func TestOpenAPIPermissionsExist(t *testing.T) {
	used := map[string]bool{}
	_ = filepath.WalkDir("../internal", func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			b, _ := os.ReadFile(path)
			for _, m := range permPattern.FindAllStringSubmatch(string(b), -1) {
				used[m[1]] = true
			}
		}
		return nil
	})
	if len(used) < 10 {
		t.Fatalf("found only %d permission checks; did the registration style change?", len(used))
	}
	spec, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`x-permission: ([a-z.]+)`).FindAllStringSubmatch(string(spec), -1) {
		if !used[m[1]] {
			t.Errorf("x-permission %s is not checked by any route", m[1])
		}
	}
}
