package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var launchOptionFields = [...]string{"jvmArgs", "profiles", "args"}

// addAppOptionFields inserts missing keys directly into apps' JSON objects.
// Do not round-trip through app: that would normalize defaults, and a formatter
// would rewrite material unrelated to the explicit completion action.
func addAppOptionFields(data []byte) ([]byte, bool, error) {
	body := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	bomSize := len(data) - len(body)
	project := json.NewDecoder(bytes.NewReader(body))
	if token, err := project.Token(); err != nil || token != json.Delim('{') {
		return nil, false, errors.New("configuration must contain a JSON object")
	}
	var apps []byte
	var start int
	for project.More() {
		key, err := project.Token()
		if err != nil {
			return nil, false, err
		}
		var raw json.RawMessage
		if err := project.Decode(&raw); err != nil {
			return nil, false, err
		}
		if str, ok := key.(string); ok && strings.EqualFold(str, "apps") {
			if apps != nil {
				return nil, false, errors.New("configuration contains more than one apps key; remove the duplicate before completing fields")
			}
			apps = raw
			start = bomSize + int(project.InputOffset()) - len(apps)
		}
	}
	entries := json.NewDecoder(bytes.NewReader(apps))
	if token, err := entries.Token(); err != nil || token != json.Delim('[') {
		return nil, false, errors.New("configuration must contain an apps array")
	}
	var out bytes.Buffer
	previous := 0
	for entries.More() {
		var raw json.RawMessage
		if err := entries.Decode(&raw); err != nil {
			return nil, false, err
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil || len(fields) == 0 {
			return nil, false, errors.New("each app must be a nonempty JSON object")
		}
		var missing []string
		for _, key := range launchOptionFields {
			// The runtime's struct decoder accepts case variants, so adding
			// a second key would override rather than complete their value.
			exists := false
			for field := range fields {
				if strings.EqualFold(field, key) {
					exists = true
					break
				}
			}
			if !exists {
				missing = append(missing, key)
			}
		}
		if len(missing) == 0 {
			continue
		}
		withoutBrace := raw[:len(raw)-1]
		insert := len(bytes.TrimRight(withoutBrace, " \t\r\n"))
		at := start + int(entries.InputOffset()) - len(raw) + insert
		out.Write(data[previous:at])
		separator := " "
		ending := withoutBrace[insert:]
		if i := bytes.LastIndexByte(ending, '\n'); i >= 0 {
			newline := "\n"
			if i > 0 && ending[i-1] == '\r' {
				newline = "\r\n"
			}
			indent := string(ending[i+1:])
			unit := "  "
			if strings.Contains(indent, "\t") {
				unit = "\t"
			}
			separator = newline + indent + unit
		}
		for _, key := range missing {
			fmt.Fprintf(&out, ",%s%q: null", separator, key)
		}
		previous = at
	}
	if previous == 0 {
		return data, false, nil
	}
	out.Write(data[previous:])
	return out.Bytes(), true, nil
}

// Winc passes the open document on stdin but also logs stdout, so only a
// status message may go there. Require active editor text to match the saved
// file before adding fields on disk. No automatic editor save is needed.
func completeProjectOptions(root, file string, editor io.Reader, out io.Writer) error {
	if file == "" {
		return fmt.Errorf("open the workspace's %s first", configFile)
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	path, info, err := editableLaunchConfig(root)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	active, err := filepath.EvalSymlinks(file)
	if err != nil || !samePath(path, active) {
		return fmt.Errorf("open the workspace's %s first", configFile)
	}
	_, gate, err := sessionGate(root)
	if err != nil {
		return err
	}
	defer gate.Close()
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// The editor may omit the UTF-8 BOM or normalize CRLF.
	current, err := io.ReadAll(io.LimitReader(editor, 2*int64(len(old))+4))
	if err != nil {
		return err
	}
	normalize := func(s []byte) []byte {
		return bytes.ReplaceAll(bytes.TrimPrefix(s, []byte{0xef, 0xbb, 0xbf}), []byte("\r\n"), []byte("\n"))
	}
	if !bytes.Equal(normalize(old), normalize(current)) {
		return errors.New("the open configuration differs from the saved file; save or reload it before completing fields")
	}
	if _, err := readProject(root); err != nil {
		return err
	}
	data, changed, err := addAppOptionFields(old)
	if err != nil {
		return err
	}
	if !changed {
		_, err = fmt.Fprintln(out, "The configuration already has all app option fields. Nothing changed.")
		return err
	}
	if err := replaceLaunchConfig(path, info, old, data); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Added missing app option fields as null. If the open editor still shows the old file, reload it before editing.")
	return err
}
