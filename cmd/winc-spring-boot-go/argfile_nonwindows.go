//go:build !windows

package main

import "errors"

func writeClasspathArgfile(path, cp string) error {
	return errors.New("Windows classpath argument files are not used on this platform")
}
