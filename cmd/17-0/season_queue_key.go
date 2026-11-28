package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
)

const seasonKeyFile = ".17-0-draft-signing-v1"

var errSeasonKey = errors.New("volume signing key unavailable")

// Persist only a server signing secret, never a token or draft. Link publishes
// a fully written key without replacing one installed by another startup.
func loadQueueSigningKey(mount string) ([32]byte, error) {
	return loadVolumeSigningKey(mount, seasonKeyFile)
}

func loadVolumeSigningKey(mount, filename string) ([32]byte, error) {
	var zero [32]byte
	if mount == "" {
		return zero, errSeasonKey
	}
	root, err := os.OpenRoot(mount)
	if err != nil {
		return zero, errSeasonKey
	}
	defer root.Close()
	read := func() ([32]byte, error) {
		var key [32]byte
		info, err := root.Lstat(filename)
		if err != nil {
			return zero, err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() != int64(len(key)) {
			return zero, errSeasonKey
		}
		f, err := root.Open(filename)
		if err != nil {
			return zero, errSeasonKey
		}
		defer f.Close()
		actual, err := f.Stat()
		if err != nil || !os.SameFile(info, actual) {
			return zero, errSeasonKey
		}
		if _, err := io.ReadFull(f, key[:]); err != nil || key == zero {
			return zero, errSeasonKey
		}
		return key, nil
	}
	if key, err := read(); err == nil {
		return key, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return zero, errSeasonKey
	}
	var key [32]byte
	var nonce [16]byte
	rand.Read(key[:])
	rand.Read(nonce[:])
	name := fmt.Sprintf("%s.%x.tmp", filename, nonce)
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return zero, errSeasonKey
	}
	defer root.Remove(name)
	_, writeErr := f.Write(key[:])
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return zero, errSeasonKey
	}
	if err := root.Link(name, filename); err != nil && !errors.Is(err, os.ErrExist) {
		return zero, errSeasonKey
	}
	key, err = read()
	if err != nil {
		return zero, errSeasonKey
	}
	return key, nil
}
