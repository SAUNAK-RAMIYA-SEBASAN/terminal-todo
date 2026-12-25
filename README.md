<div align="center">

<img src="assets/banner.svg" alt="todo" width="800">

**A small, fast to-do app for the terminal.**

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white&labelColor=0E0B1A)
![Bubble Tea](https://img.shields.io/badge/Bubble_Tea-v2-E05CFF?style=for-the-badge&labelColor=0E0B1A)
![Lip Gloss](https://img.shields.io/badge/Lip_Gloss-v2-7D56F4?style=for-the-badge&labelColor=0E0B1A)
![Windows](https://img.shields.io/badge/Platform-Windows-5CF2FF?style=for-the-badge&labelColor=0E0B1A)
[![License: MIT](https://img.shields.io/badge/License-MIT-3DDC97?style=for-the-badge&labelColor=0E0B1A)](LICENSE)

[Setup](#setup) • [Keys](#keys) • [Data safety](#data-safety-acid) • [How the code works](#how-the-code-works)

</div>

![The task list](assets/todo.webp)

- Add, edit, reorder and search tasks without leaving the keyboard
- Undo and redo
- Copy and paste lists to and from other apps
- Saves after every change, and the same tasks open from every folder

## Setup

> [!IMPORTANT]
> **Install Git before installing anything with Scoop.** Scoop needs it to update itself and its app lists, and you need it to clone this project. Check with `git --version`. If that fails, run `winget install --id Git.Git -e` or download it from [git-scm.com](https://git-scm.com), then open a new terminal.

<details>
<summary><b>Show the setup steps</b> (click to open)</summary>

<br>

Run everything in a normal PowerShell window, **not** as administrator. Already have Go? Skip to step 3.

### 1. Install Scoop

[Scoop](https://scoop.sh) installs programs from the command line.

```powershell
Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser
Invoke-RestMethod -Uri https://get.scoop.sh | Invoke-Expression
```

The first line lets PowerShell run the installer. Answer `Y` if it asks.

### 2. Install Go

```powershell
scoop install go
go version
```

`go version` should print 1.27.5 or newer.

### 3. Clone this project

```powershell
git clone https://github.com/SAUNAK-RAMIYA-SEBASAN/terminal-todo.git
cd terminal-todo
```

### 4. Install the app

```powershell
go install -trimpath -ldflags="-s -w" .
```

This builds `todo.exe` into `$HOME\go\bin`, which Scoop added to your PATH in step 2.

### 5. Run it

Open a new terminal in any folder and type:

```powershell
todo
```

If `todo` is not found, add `$HOME\go\bin` to your PATH and open a new terminal.

</details>

<details>
<summary><b>Update or uninstall</b></summary>

<br>

**Update:** close the app, then run this in the project folder:

```powershell
git pull
go install -trimpath -ldflags="-s -w" .
```

**Uninstall** (your tasks are kept):

```powershell
Remove-Item "$HOME\go\bin\todo.exe"
```

</details>

## Keys

| Key | Does |
|---|---|
| `↑` `↓` or `k` `j` | select |
| `g` / `G` (or `home` / `end`) | first / last task |
| `shift+↑` `shift+↓` or `K` `J` | move the task |
| `space` or `enter` | toggle done |
| `a` / `e` / `d` | add / edit / delete |
| `u` / `ctrl+r` | undo / redo |
| `y` / `Y` | copy the task / all tasks |
| `x` / `p` | cut / paste below |
| `c` / `C` | clear completed / clear all (asks first) |
| `/`, then `n` / `N` | search, then next / previous match |
| `esc` | cancel, or end the search |
| `?` | help |
| `q` or `ctrl+c` | quit |

While typing: `enter` saves, `esc` cancels. A blank title changes nothing.

Pasting text from other apps makes one task per line. Lists like `- [x] title` keep their done mark.

<details>
<summary><b>Show the help screen</b></summary>

<br>

![The help screen, opened with ?](assets/help.webp)

</details>

## Where tasks are saved

`%AppData%\go-learn-todo\tasks.json`, after every change. To back up, copy this file.

- The same tasks open from every folder.
- If the file is damaged, the app shows an error and leaves the file alone.
- `tasks.json.lock` next to it is normal. It stops two windows from opening the tasks at once.

## Data safety (ACID)

| | Meaning | How |
|---|---|---|
| **Atomic** | all or nothing | writes a temp file, then renames it over the old one |
| **Consistent** | data always follows the rules | tasks without a title are rejected when saving and loading |
| **Isolated** | nothing interferes | a lock allows one window at a time, and an old save can't overwrite a newer one |
| **Durable** | saved stays saved | data is forced onto the disk, and quitting waits for the save |

If a save fails, the error is shown in red and the app stays open the first time you quit during it.

## How the code works

Key press → `Update` changes the state → `View` draws it.

| File | Job |
|---|---|
| `main.go` | starts the app |
| `model.go` | state, keys and every change to the tasks |
| `history.go` | undo and redo |
| `clipboard.go` | copy, cut and paste |
| `search.go` | search |
| `storage.go` | loading, saving and locking |
| `layout.go` | sizes and scrolling |
| `view.go` / `styles.go` | drawing / colors |

Rules to keep when changing the code:

1. Change tasks only through `apply()`. It handles undo and saving.
2. Never edit `m.tasks` in place, build a new slice. Undo and background saves share the old ones.
3. Slow work (files, clipboard) goes in a command, never directly in `Update` or `View`.
4. Use the v2 packages (`charm.land/...`), not the old `github.com/charmbracelet/bubbletea`.

## Tests

```powershell
go test ./...
go test -race ./...   # finds data races, needs gcc
```

They cover every feature, many window sizes, random key presses, failed saves, and killing the app during a save. They never touch your real tasks or clipboard.

## Limits

- Undo keeps up to 100 steps, fewer for very long lists, and is gone after you quit.
- One paste can add up to 1,000 tasks or 1 MB of text.
- A crash or power cut right after a change can lose that last change.
- Needs a window at least 38 columns wide.

## License

[MIT](LICENSE)
