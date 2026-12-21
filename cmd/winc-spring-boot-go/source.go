package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const identifier = `[\pL_$][\pL\pN\pM_$]*`
const qualifiedName = identifier + `(?:\.` + identifier + `)*`

var (
	className    = regexp.MustCompile(`^` + qualifiedName + `$`)
	pkgName      = regexp.MustCompile(`\bpackage\s+(` + qualifiedName + `)`)
	javaIgnored  = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\r\n]*|""".*?"""|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
	entryPattern = regexp.MustCompile(`\b(?:class|interface|enum|record|object)\s+(` + identifier + `)|` +
		`@(?:kotlin\.jvm\.)?JvmStatic\b|\bcompanion\s+object\b|\bfun\s+main\s*\(|[{}]`)
)

func isSource(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".java" || ext == ".kt"
}

func readSource(path string) (string, error) {
	b, err := os.ReadFile(path)
	// A configured Java subclass can inherit main without naming it here.
	if err != nil || (!bytes.Contains(b, []byte("main")) && !bytes.Contains(b, []byte("extends"))) {
		return "", err
	}
	if strings.EqualFold(filepath.Ext(path), ".kt") {
		return kotlinCode(string(b)), nil
	}
	return javaIgnored.ReplaceAllString(string(b), " "), nil
}

// shortcut: use a language parser if support expands beyond conventional
// top-level classes, Kotlin file facades and companion objects.
func mainClasses(path string, code string) []string {
	return entryClasses(path, code, false)
}

func entryClasses(path, code string, allowInherited bool) []string {
	if strings.EqualFold(filepath.Ext(path), ".java") {
		return javaEntries(code, allowInherited, false)
	}
	var pkg, owner string
	if m := pkgName.FindStringSubmatch(code); m != nil {
		pkg = m[1] + "."
	}
	var mains []string
	depth, jvmStatic, companion := 0, false, false
	for _, token := range entryPattern.FindAllStringSubmatch(code, -1) {
		switch {
		case token[0] == "{":
			depth++
		case token[0] == "}":
			depth--
			if depth <= 1 {
				companion, jvmStatic = false, false
			}
			if depth == 0 {
				owner = ""
			}
		case token[1] != "":
			if depth == 0 {
				owner = token[1]
			}
		case token[0][0] == '@':
			jvmStatic = true
		case strings.HasPrefix(token[0], "companion"):
			companion = depth == 1
		case strings.HasPrefix(token[0], "fun"):
			if depth == 0 {
				stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
				if stem != "" && stem[0] >= 'a' && stem[0] <= 'z' {
					stem = strings.ToUpper(stem[:1]) + stem[1:]
				}
				name := stem + "Kt"
				if m := fileName.FindStringSubmatch(code); m != nil {
					name = m[1]
				}
				mains = append(mains, pkg+name)
			} else if jvmStatic && owner != "" && (depth == 1 || depth == 2 && companion) {
				mains = append(mains, pkg+owner)
			}
			jvmStatic = false
		}
	}
	return mains
}

// Check after compile so that generated sources exist. Incremental builds may
// leave the old .class behind even after the file, class or package is renamed.
func validateMainSource(module string, app app) error {
	for _, rel := range app.sourcePaths() {
		path := filepath.Join(module, rel)
		code, err := readSource(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read main source: %w", err)
		}
		if slices.Contains(entryClasses(path, code, true), app.MainClass) {
			return nil
		}
	}
	// @file:JvmName can give a facade a name unrelated to its filename. Search
	// just the two package directories, never an entire project or custom path.
	if app.MainSource == "" {
		pkg := filepath.Dir(strings.ReplaceAll(app.MainClass, ".", "/"))
		for _, root := range kotlinRoots {
			dir := filepath.Join(module, root, pkg)
			entries, err := os.ReadDir(dir)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			for _, entry := range entries {
				if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".kt" {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				code, err := readSource(path)
				if err != nil {
					return err
				}
				if fileName.MatchString(code) && slices.Contains(mainClasses(path, code), app.MainClass) {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("no matching main source for %s in %s; check mainClass or set mainSource", app.MainClass, module)
}

// Check presence, not freshness: Maven may legitimately reuse existing bytecode.
func validateMainOutput(classes string, app app) error {
	path := filepath.Join(classes, strings.ReplaceAll(app.MainClass, ".", "/")+".class")
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("missing compiled main class %s: %s", app.MainClass, path)
	}
	return nil
}

var (
	javaDeclaration = `\b(?:class|interface|enum|record)\s+(` + identifier + `)`
	javaTokens      = regexp.MustCompile(javaDeclaration + `|\bvoid\s+main\s*\(|[;(){}]`)
	// Accept both array declarator positions and varargs, but require exactly
	// one String-array parameter. A type parameter list belongs to the prefix.
	javaMainArg         = regexp.MustCompile(`^\s*(?:final\s+)?(?:java\s*\.\s*lang\s*\.\s*)?String(?:\s*(\[\s*\]|\.\.\.)\s*|\s+)` + identifier + `\s*(\[\s*\])?\s*$`)
	javaParamAnnotation = regexp.MustCompile(`^@\s*` + identifier + `(?:\s*\.\s*` + identifier + `)*\s*`)
	javaModifiers       = regexp.MustCompile(`\b(public|static|private)\b`)
	javaExtends         = regexp.MustCompile(`^(?:\s*<[^;{}]*>)?\s+extends\b`)
)

// s starts immediately after main's opening parenthesis. Comments and
// literals have already been stripped, so annotation values only need
// balanced parentheses, not a second Java lexer.
func javaMainParameter(s string) bool {
	var parameter strings.Builder
	for i := 0; i < len(s); {
		switch s[i] {
		case ')':
			m := javaMainArg.FindStringSubmatch(parameter.String())
			return m != nil && (m[1] != "") != (m[2] != "")
		case '@':
			name := javaParamAnnotation.FindStringIndex(s[i:])
			if name == nil {
				return false
			}
			i += name[1]
			if i < len(s) && s[i] == '(' {
				depth := 1
				for i++; i < len(s) && depth != 0; i++ {
					switch s[i] {
					case '(':
						depth++
					case ')':
						depth--
					case ';':
						return false
					}
				}
				if depth != 0 {
					return false
				}
			}
			parameter.WriteByte(' ')
		case ';', '{', '}', '(', ',':
			return false
		default:
			parameter.WriteByte(s[i])
			i++
		}
	}
	return false
}

// Track top-level owners and their direct members, not an entire compilation
// unit's Spring marker. This is a conventional-entry check, not a Java parser.
func javaEntries(code string, inherited, springOnly bool) []string {
	pkg := ""
	if m := pkgName.FindStringSubmatch(code); m != nil {
		pkg = m[1] + "."
	}
	var mains []string
	var owner string
	var declared, inherits, iface bool
	var depth, parens, top, member, typeEnd int
	for _, tok := range javaTokens.FindAllStringSubmatchIndex(code, -1) {
		start, end := tok[0], tok[1]
		switch code[start:end] {
		case "(":
			parens++
		case ")":
			parens--
		case "{":
			if parens != 0 {
				continue
			}
			if depth == 0 {
				inherits = inherits && javaExtends.MatchString(code[typeEnd:start])
				member = end
			}
			depth++
		case "}":
			if parens != 0 {
				continue
			}
			depth--
			if depth == 0 {
				if owner != "" && (declared || inherited && inherits) && (!springOnly || springBoot.MatchString(code[top:end])) {
					mains = append(mains, pkg+owner)
				}
				owner, declared, inherits, iface, top = "", false, false, false, end
			} else if depth == 1 {
				member = end
			}
		case ";":
			if parens == 0 {
				if depth == 0 {
					top = end
				} else if depth == 1 {
					member = end
				}
			}
		default:
			if tok[2] >= 0 {
				if depth == 0 && parens == 0 {
					owner, typeEnd = code[tok[2]:tok[3]], end
					inherits = strings.HasPrefix(code[start:end], "class")
					iface = strings.HasPrefix(code[start:end], "interface")
				}
				continue
			}
			if depth == 1 && parens == 0 && owner != "" {
				if javaMainParameter(code[end:]) {
					var public, static, private bool
					for _, mod := range javaModifiers.FindAllString(code[member:start], -1) {
						public = public || mod == "public"
						static = static || mod == "static"
						private = private || mod == "private"
					}
					declared = declared || static && (public || iface && !private)
				}
			}
			parens++ // The void-main token includes the opening parenthesis.
		}
	}
	return mains
}
