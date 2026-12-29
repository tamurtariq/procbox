package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed integration/procbox/SKILL.md
var embeddedSkill []byte

var skill = platformSkill()

func platformSkill() []byte {
	if runtime.GOOS != "linux" {
		return embeddedSkill
	}
	b := bytes.ReplaceAll(embeddedSkill, []byte("Windows dev server"), []byte("Linux or WSL2 dev server"))
	return bytes.ReplaceAll(b, []byte("procbox.exe"), []byte("procbox"))
}

type integration struct {
	Agent string `json:"agent"`
	Path  string `json:"path"`
	State string `json:"state"`
}

var skillDirs = []struct{ agent, dir string }{
	{"claude", ".claude"}, {"codex", ".agents"}, {"opencode", ".opencode"},
}

func integrate(dir string, args []string) (int, error) {
	if len(args) < 2 {
		return 1, errors.New("use integrate install|status|remove claude|codex|opencode|all [--json]")
	}
	action, target := args[0], args[1]
	if action != "install" && action != "remove" && action != "status" {
		return 1, errors.New("unknown integration action")
	}
	f := flag.NewFlagSet("integrate", flag.ContinueOnError)
	asJSON := f.Bool("json", false, "print an array of skill states")
	if err := f.Parse(args[2:]); err != nil {
		return 1, err
	}
	if f.NArg() != 0 {
		return 1, errors.New("unexpected integration arguments")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return 1, err
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		return 1, err
	}
	if strings.EqualFold(dir, resolved) || filepath.Dir(dir) == dir {
		return 1, errors.New("choose a project directory, outside the home or drive root")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 1, err
	}
	defer root.Close()
	var rows []integration
	code := 0
	for _, a := range skillDirs {
		if target != "all" && target != a.agent {
			continue
		}
		path := filepath.Join(a.dir, "skills", "procbox", "SKILL.md")
		state, err := skillState(root, path)
		if err != nil {
			return 1, err
		}
		if state == "conflict" {
			code = 2
		}
		rows = append(rows, integration{a.agent, path, state})
	}
	if len(rows) == 0 {
		return 1, errors.New("choose claude, codex, opencode or all")
	}
	// Inspect every target before changing any. Never claim user-written skills.
	if code == 0 {
		for i := range rows {
			row := &rows[i]
			switch {
			case action == "install" && row.State == "missing":
				if err := installSkill(root, row.Path); err != nil {
					return 1, err
				}
				row.State = "installed"
			case action == "remove" && row.State == "installed":
				if err := root.Remove(row.Path); err != nil {
					return 1, err
				}
				row.State = "missing"
			}
		}
	}
	if *asJSON {
		return code, json.NewEncoder(os.Stdout).Encode(rows)
	}
	for _, r := range rows {
		fmt.Printf("%-9s %-10s %s\n", r.Agent, r.State, r.Path)
	}
	if code != 0 {
		fmt.Fprintln(os.Stderr, "Conflict. Review the existing skill or linked path. No files changed.")
	}
	return code, nil
}

func skillState(root *os.Root, path string) (string, error) {
	var part string
	for _, name := range strings.Split(path, string(filepath.Separator)) {
		part = filepath.Join(part, name)
		info, err := root.Lstat(part)
		if errors.Is(err, os.ErrNotExist) {
			return "missing", nil
		}
		if err != nil {
			return "", err
		}
		if linked(info) || part != path && !info.IsDir() {
			return "conflict", nil
		}
		if part == path && (!info.Mode().IsRegular() || info.Size() > int64(len(skill)*2)) {
			return "conflict", nil
		}
	}
	f, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(len(skill)*2+1)))
	if err != nil {
		return "", err
	}
	normalize := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	if !bytes.Equal(normalize(data), normalize(skill)) {
		return "conflict", nil
	}
	return "installed", nil
}

func installSkill(root *os.Root, path string) error {
	var dir string
	for _, name := range strings.Split(filepath.Dir(path), string(filepath.Separator)) {
		dir = filepath.Join(dir, name)
		if err := root.Mkdir(dir, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		info, err := root.Lstat(dir)
		if err != nil {
			return err
		}
		if linked(info) || !info.IsDir() {
			return fmt.Errorf("unsafe skill directory %s", dir)
		}
	}
	f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(skill)
	return errors.Join(writeErr, f.Close())
}
