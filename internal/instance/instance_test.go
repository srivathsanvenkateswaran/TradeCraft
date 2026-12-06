package instance

import (
	"os"
	"testing"
)

func TestWriteReadRemove(t *testing.T) {
	dir := t.TempDir()
	if _, ok := Read(dir); ok {
		t.Fatal("no file yet")
	}
	info := Info{PID: os.Getpid(), Port: 3991, URL: "http://127.0.0.1:3991", DataDir: dir}
	if err := Write(dir, info); err != nil {
		t.Fatal(err)
	}
	if got, ok := Read(dir); !ok || got != info {
		t.Fatalf("Read = %+v %v", got, ok)
	}
	Remove(dir, os.Getpid()+1) // someone else's: kept
	if _, ok := Read(dir); !ok {
		t.Fatal("Remove deleted another pid's file")
	}
	Remove(dir, os.Getpid())
	if _, ok := Read(dir); ok {
		t.Fatal("Remove left our file")
	}
}

func TestAlive(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Error("this process should be alive")
	}
	if Alive(0) || Alive(-1) {
		t.Error("pid 0 and -1 aren't processes")
	}
	if Alive(1 << 30) {
		t.Error("pid 1<<30 shouldn't exist")
	}
}
