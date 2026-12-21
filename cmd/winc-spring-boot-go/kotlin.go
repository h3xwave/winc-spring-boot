package main

import (
	"regexp"
	"strings"
)

var (
	fileName    = regexp.MustCompile(`@file:\s*(?:kotlin\.jvm\.)?JvmName\s*\(\s*"([\pL_$][\pL\pN\pM_$]*)"\s*\)`)
	kotlinToken = regexp.MustCompile(`(?s)` + fileName.String() + `|/\*|//[^\r\n]*|""".*?"""|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
)

// Kotlin comments nest. Inside a block, even quotes and // are comment text.
// Outside it, skip literals but keep the argument to a real @file:JvmName.
func kotlinCode(src string) string {
	var code strings.Builder
	for {
		pos := kotlinToken.FindStringIndex(src)
		if pos == nil {
			code.WriteString(src)
			return code.String()
		}
		code.WriteString(src[:pos[0]])
		token := src[pos[0]:pos[1]]
		src = src[pos[1]:]
		if token[0] == '@' {
			code.WriteString(token)
		} else {
			code.WriteByte(' ')
		}
		if token == "/*" {
			for depth := 1; depth > 0 && len(src) > 0; {
				switch {
				case strings.HasPrefix(src, "/*"):
					depth++
					src = src[2:]
				case strings.HasPrefix(src, "*/"):
					depth--
					src = src[2:]
				default:
					src = src[1:]
				}
			}
		}
	}
}
