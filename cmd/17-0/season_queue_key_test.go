package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestQueueSigningKeyConcurrentStartup(t *testing.T) {
	root := t.TempDir()
	var keys [12][32]byte
	var wg sync.WaitGroup
	for i := range keys {
		wg.Go(func() {
			key, err := loadQueueSigningKey(root)
			if err != nil {
				t.Error(err)
			}
			keys[i] = key
		})
	}
	wg.Wait()
	for _, key := range keys {
		if key != keys[0] || key == ([32]byte{}) {
			t.Fatal("concurrent startup did not preserve the same key")
		}
	}
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 1 || files[0].Name() != seasonKeyFile {
		t.Fatalf("unexpected files: %v %v", files, err)
	}
}

func TestQueueSigningKeyRejectsCorruption(t *testing.T) {
	for _, mode := range []os.FileMode{0600, 0644} {
		root := t.TempDir()
		path := filepath.Join(root, seasonKeyFile)
		if err := os.WriteFile(path, []byte("bad"), mode); err != nil {
			t.Fatal(err)
		}
		if _, err := loadQueueSigningKey(root); err == nil {
			t.Fatal("corrupt key accepted")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "bad" {
			t.Fatal("corrupt file modified")
		}
	}
}
