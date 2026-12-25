package main

import (
	"errors"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// run opens the saved tasks, starts the app and saves anything left at the end.
func run() error {
	path, err := tasksPath()
	if err != nil {
		return err
	}
	st, tasks, err := openStore(path)
	if err != nil {
		return err
	}
	defer st.close()

	final, err := tea.NewProgram(newModel(st, systemClipboard{}, tasks)).Run()

	// Safety net: the app can be stopped without going through model.quit,
	// for example when the terminal window is closed.
	if m, ok := final.(model); ok {
		err = errors.Join(err, m.saveRemaining())
	}
	return err
}
