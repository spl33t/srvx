//go:build linux || darwin

package main

import "errors"

func findCMake() (string, string, error) {
	return "", "", errors.New("для сборки установщика добавьте CMake и CPack в PATH")
}
