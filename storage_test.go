package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOldSaveCannotOverwriteNewer(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tasks.json")
	st, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()

	var wg sync.WaitGroup
	for v := 1; v <= 50; v++ {
		wg.Go(func() {
			if err := st.save(v, []task{todo(fmt.Sprint(v))}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	wantFile(t, path, todo("50"))
}

func TestOnlyOneAppAtATime(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tasks.json")
	first, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := openStore(path); !errors.Is(err, errAlreadyOpen) {
		t.Fatalf("second open: got %v", err)
	}
	if err := first.close(); err != nil {
		t.Fatal(err)
	}
	again, _, err := openStore(path)
	if err != nil {
		t.Fatal("should open after the first one closes:", err)
	}
	again.close()
}

func TestBadFilesAreRejectedAndKept(t *testing.T) {
	t.Parallel()
	for _, content := range []string{"", "not json", `[{"title":"a"`, `[{"title":"  "}]`, `{"title":"a"}`} {
		path := filepath.Join(t.TempDir(), "tasks.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if st, _, err := openStore(path); err == nil {
			st.close()
			t.Errorf("%q should be rejected", content)
		}
		if got, _ := os.ReadFile(path); string(got) != content {
			t.Errorf("%q was changed to %q", content, got)
		}
	}
}

func TestInvalidTasksAreNotSaved(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tasks.json")
	st, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()
	if err := st.save(1, []task{todo("good")}); err != nil {
		t.Fatal(err)
	}
	if err := st.save(2, []task{todo(" ")}); err == nil {
		t.Fatal("a blank title should not be saved")
	}
	wantFile(t, path, todo("good"))
}

// TestCrash kills a copy of this program while it saves nonstop. The file
// must still be complete, and the lock must be free again.
func TestCrash(t *testing.T) {
	if path := os.Getenv("TODO_CRASH_PATH"); path != "" {
		saveForever(path)
	}

	path := filepath.Join(t.TempDir(), "tasks.json")
	for i := range 10 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCrash$")
		cmd.Env = append(os.Environ(), "TODO_CRASH_PATH="+path)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(150+i*17) * time.Millisecond)
		cmd.Process.Kill()
		cmd.Wait()

		st, tasks, err := openStore(path)
		if err != nil {
			t.Fatalf("after crash %d: %v", i+1, err)
		}
		st.close()
		if len(tasks) != 0 && len(tasks) != 500 {
			t.Fatalf("after crash %d: found %d tasks, want 500", i+1, len(tasks))
		}
		for _, tk := range tasks {
			if tk != tasks[0] {
				t.Fatalf("after crash %d: two saves are mixed together", i+1)
			}
		}
	}
	if tasks, _ := loadTasks(path); len(tasks) == 0 {
		t.Fatal("the program was killed before it saved anything")
	}
}

func saveForever(path string) {
	st, _, err := openStore(path)
	if err != nil {
		panic(err)
	}
	for v := 1; ; v++ {
		tasks := make([]task, 500)
		for i := range tasks {
			tasks[i] = todo(strings.Repeat(fmt.Sprint(v), 20))
		}
		if err := st.save(v, tasks); err != nil {
			panic(err)
		}
	}
}
