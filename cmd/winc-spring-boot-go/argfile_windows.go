package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32Argfile = syscall.NewLazyDLL("kernel32.dll")
	wideToMultiByte = kernel32Argfile.NewProc("WideCharToMultiByte")
	getACP          = kernel32Argfile.NewProc("GetACP")
)

func codePageBytes(value string, codePage uintptr) ([]byte, error) {
	if codePage == 65001 {
		return []byte(value), nil
	}
	input := utf16.Encode([]rune(value))
	if len(input) == 0 {
		return nil, nil
	}
	const noBestFit = 0x400
	var substituted int32
	convert := func(out *byte, size int) (int, error) {
		n, _, err := wideToMultiByte.Call(codePage, noBestFit, uintptr(unsafe.Pointer(&input[0])), uintptr(len(input)), uintptr(unsafe.Pointer(out)), uintptr(size), 0, uintptr(unsafe.Pointer(&substituted)))
		if n == 0 {
			return 0, err
		}
		if substituted != 0 {
			return 0, fmt.Errorf("classpath cannot be represented in Windows ANSI code page %d; choose a compatible path or UTF-8 system locale", codePage)
		}
		return int(n), nil
	}
	n, err := convert(nil, 0)
	if err != nil {
		return nil, err
	}
	b := make([]byte, n)
	_, err = convert(&b[0], n)
	return b, err
}

func writeClasspathArgfile(path, cp string) error {
	acp, _, _ := getACP.Call()
	if acp == 0 {
		return errors.New("cannot determine Windows ANSI code page")
	}
	b, err := codePageBytes(cp, acp)
	if err != nil {
		return err
	}
	// The launcher scans argument-file escapes as bytes. A backslash can also
	// occur as a trail byte of a multibyte character (e.g. CP936).
	escape := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\r", "\\r", "\n", "\\n", "\t", "\\t")
	return os.WriteFile(path, []byte("-classpath\n\""+escape.Replace(string(b))+"\"\n"), 0600)
}
