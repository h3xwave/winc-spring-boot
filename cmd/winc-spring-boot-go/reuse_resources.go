package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var errRemovedResource = errors.New("a previously copied Maven resource was removed but remains on the active classpath; run Maven clean separately, then run again")

// A receipt is evidence of a plain resource copied into a particular output.
// Keep receipts for other output directories when the same app switches profiles.
type resourceRecord struct {
	Source, Relative string
	Digest           [sha256.Size]byte
}

type resourceReceipts map[string][]resourceRecord

const resourceReceiptLimit = 16 << 20

func (c reuseCache) readResources() (resourceReceipts, error) {
	path := c.file + ".resources"
	recover := fmt.Errorf("cannot read Maven resource receipts; after cleaning the affected build, remove only %q to restore fast restart", path)
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return make(resourceReceipts), nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > resourceReceiptLimit {
		return nil, recover
	}
	b, err := os.ReadFile(path)
	var records resourceReceipts
	if err != nil || json.Unmarshal(b, &records) != nil || records == nil {
		return nil, recover
	}
	return records, nil
}

func outputKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// Resolve existent classpath entries before deciding whether they are in the
// workspace. In particular Windows Maven and Go can use different 8.3 aliases.
func (c reuseCache) activeOutputs(cp string) map[string]string {
	outputs := make(map[string]string)
	for _, path := range filepath.SplitList(cp) {
		if !filepath.IsAbs(path) {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil &&
			outputKey(resolved) != outputKey(c.root) && within(c.root, resolved) {
			if st, err := os.Stat(resolved); err == nil && st.IsDir() {
				outputs[outputKey(resolved)] = resolved
			}
		}
	}
	return outputs
}

func (c reuseCache) guardRemovedResources(cp string, receipts, current resourceReceipts) error {
	if len(receipts) == 0 {
		return nil
	}
	for key, output := range c.activeOutputs(cp) {
	records:
		for _, record := range uniqueResourceProducers(receipts[key]) {
			if !filepath.IsAbs(record.Source) || !within(c.root, record.Source) ||
				!filepath.IsLocal(record.Relative) {
				continue
			}
			if _, err := os.Lstat(record.Source); !errors.Is(err, fs.ErrNotExist) {
				continue
			}
			// Another profile or producer may already have replaced this
			// destination. Only the exact previously copied bytes are evidence.
			dst := filepath.Join(output, record.Relative)
			if digest, err := plainDigest(dst); err == nil && digest == record.Digest {
				// The just-built effective model can have a new source for
				// this target, even though the old receipt was unambiguous.
				for _, source := range current[key] {
					if outputKey(source.Relative) == outputKey(record.Relative) && source.Digest == digest {
						continue records
					}
				}
				return fmt.Errorf("%w: %s", errRemovedResource, dst)
			}
		}
	}
	return nil
}

func plainDigest(path string) ([sha256.Size]byte, error) {
	var digest [sha256.Size]byte
	st, err := os.Lstat(path)
	if err != nil {
		return digest, err
	}
	if !st.Mode().IsRegular() {
		return digest, errors.New("not a regular resource")
	}
	f, err := os.Open(path)
	if err != nil {
		return digest, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err == nil && n != st.Size() {
		err = errors.New("resource changed while read")
	}
	copy(digest[:], h.Sum(nil))
	return digest, err
}

func (c reuseCache) recordResources(cp string, appResources []mavenResource, receipts resourceReceipts) error {
	paths := filepath.SplitList(cp)
	outputs := c.activeOutputs(cp)
	current := make(resourceReceipts)
	for i, path := range paths {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		key := outputKey(resolved)
		output, present := outputs[key]
		if _, seen := current[key]; !present || seen {
			continue
		}
		resources := appResources
		if i != 0 {
			if filepath.Base(output) != "classes" || filepath.Base(filepath.Dir(output)) != "target" {
				continue
			}
			src, err := c.siblingInputs(filepath.Dir(filepath.Dir(output)))
			if err != nil {
				continue // No effective resource mapping for custom dependencies.
			}
			resources = []mavenResource{{Directory: filepath.Join(src, "resources")}}
		}
		var records []resourceRecord
		for _, resource := range resources {
			matched, err := c.copiedResources(output, resource)
			if err != nil {
				return err
			}
			records = append(records, matched...)
		}
		current[key] = records
	}
	if err := c.guardRemovedResources(cp, receipts, current); err != nil {
		return err
	}
	for key, records := range current {
		records = uniqueResourceProducers(records)
		if len(records) == 0 {
			delete(receipts, key)
		} else {
			receipts[key] = records
		}
	}
	data, err := json.Marshal(receipts)
	if err != nil {
		return err
	}
	if len(data) > resourceReceiptLimit {
		return errors.New("Maven resource receipts are too large")
	}
	return writeCache(c.file+".resources", string(data))
}

// A byte match from two distinct sources cannot prove which one Maven copied.
func uniqueResourceProducers(records []resourceRecord) []resourceRecord {
	producers := make(map[string]string, len(records))
	for _, record := range records {
		target := outputKey(filepath.Clean(record.Relative))
		source := outputKey(filepath.Clean(record.Source))
		if previous, found := producers[target]; !found {
			producers[target] = source
		} else if previous != source {
			producers[target] = ""
		}
	}
	var unique []resourceRecord
	for _, record := range records {
		target := outputKey(filepath.Clean(record.Relative))
		if producers[target] != "" {
			unique = append(unique, record)
			delete(producers, target)
		}
	}
	return unique
}

// Maven applies includes and excludes to the path relative to the resource
// root, before adding targetPath. Match Ant by path segment, not OS case rules.
func (resource mavenResource) includesResource(relative string) bool {
	relative = filepath.ToSlash(relative)
	included := len(resource.Includes) == 0
	for _, pattern := range resource.Includes {
		included = included || antResourceMatch(pattern, relative)
	}
	for _, pattern := range resource.Excludes {
		if antResourceMatch(pattern, relative) {
			return false
		}
	}
	return included
}

func antResourceMatch(pattern, relative string) bool {
	pattern = strings.ReplaceAll(pattern, "\\", "/")
	if strings.HasSuffix(pattern, "/") {
		pattern += "**"
	}
	parts := strings.Split(relative, "/")
	matched := make([]bool, len(parts)+1)
	matched[0] = true
	for _, segment := range strings.Split(pattern, "/") {
		if segment == "**" {
			for i := 1; i < len(matched); i++ {
				matched[i] = matched[i] || matched[i-1]
			}
		} else {
			for i := len(parts); i > 0; i-- {
				matched[i] = matched[i-1] && antResourceSegment(segment, parts[i-1])
			}
			matched[0] = false
		}
	}
	return matched[len(parts)]
}

func antResourceSegment(pattern, name string) bool {
	if !strings.ContainsAny(pattern, "*?") {
		return pattern == name
	}
	chars := []rune(name)
	matched := make([]bool, len(chars)+1)
	matched[0] = true
	for _, ch := range pattern {
		if ch == '*' {
			for i := 1; i < len(matched); i++ {
				matched[i] = matched[i] || matched[i-1]
			}
		} else {
			for i := len(chars); i > 0; i-- {
				matched[i] = matched[i-1] && (ch == '?' || ch == chars[i-1])
			}
			matched[0] = false
		}
	}
	return matched[len(chars)]
}

func (c reuseCache) copiedResources(output string, resource mavenResource) ([]resourceRecord, error) {
	if resource.Filtering || resource.Directory == "" || !filepath.IsAbs(resource.Directory) ||
		resource.TargetPath != "" && !filepath.IsLocal(resource.TargetPath) {
		return nil, nil
	}
	root, err := filepath.EvalSymlinks(resource.Directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if outputKey(root) == outputKey(c.root) || !within(c.root, root) || within(root, output) || within(output, root) {
		return nil, nil
	}
	var records []resourceRecord
	err = filepath.WalkDir(root, func(source string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(root, source)
		if err != nil {
			return err
		}
		if !resource.includesResource(rel) {
			return nil
		}
		target := filepath.Join(resource.TargetPath, rel)
		dst := filepath.Join(output, target)
		st, err := os.Lstat(dst)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !st.Mode().IsRegular() {
			return nil
		}
		if err != nil {
			return err
		}
		srcStat, err := d.Info()
		if err != nil || srcStat.Size() != st.Size() {
			return err
		}
		srcDigest, err := plainDigest(source)
		if err != nil {
			return err
		}
		dstDigest, err := plainDigest(dst)
		if err == nil && srcDigest == dstDigest {
			records = append(records, resourceRecord{Source: source, Relative: target, Digest: srcDigest})
		}
		return err
	})
	return records, err
}
