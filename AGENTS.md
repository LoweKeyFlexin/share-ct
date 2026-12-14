# share-ct Agent Notes

## NextUp Tasks, Notes & Attachments

When the user points you to a NextUp link (`nextup://list/<uuid>`, `nextup://task/<uuid>`, or `nextup://space/<uuid>`), inspect and update it using the `nextup` CLI (`~/.local/bin/nextup`, on `PATH`) or the installed Mac app's `--cli` flag — **never** read or write NextUp's SwiftData `.store` files directly. `nextup` emits pure JSON automatically when stdout is piped/non-TTY (or with `--json`), and renders interactive/formatted output in a TTY:

```sh
nextup list nextup://list/<uuid> --json
nextup show nextup://task/<uuid> --json
nextup add "Fix layout do:today #ui" --list nextup://list/<uuid> --heading "UI" --subtask "Verify on device" --attach /Volumes/2TB/Documents/.cttmp/shot.png
```

- **Available commands**: `sync`, `spaces`, `lists`/`ls`, `list <list>`, `create-list <title>`, `show <task>`, `search <text> [--all]`, `add <text>` (`--list`, `--heading`, `--notes`, repeatable `--subtask`, repeatable `--attach`, `--stdin --name`), `subtask <task> <step>...`, `move <task> --list <list|inbox> [--heading <heading>]`, `plan <task> [when] [--due <date|clear>]`, `attach <task> <file>...`, `note <task> <text> [--as <name>]`, `done <task>`, `undone <task>`, `attachment <id>`, `export-attachments <task>`, and `background [on|off|status]`.
- **Attachments (screenshots, videos, PDFs, files)**: export attachments to external scratch storage on the 2TB drive (never internal SSD `/tmp`), and attach local files via `nextup add ... --attach <file>` or `nextup attach <task> <file>...` (the `nextup` CLI auto-stages files into NextUp's App Group `Automation/uploads/` folder past the App Sandbox; `--stdin --name <filename> < /path/to/file` also works):
  ```sh
  nextup export-attachments nextup://task/<uuid> --dir /Volumes/2TB/Documents/.cttmp/nextup-attachments
  nextup attach nextup://task/<uuid> /Volumes/2TB/Documents/.cttmp/nextup-attachments/<filename>
  ```
- **Low-overhead background sync**: `nextup` wakes NextUp windowless (`--background`) when closed; enable `nextup background on` (or Settings → Organization → "Hide Dock icon when all windows are closed") to keep NextUp syncing silently out of the Dock.
- **Standard completion procedure**: after landing the fix in a pull request, append a note recording the PR number and URL **without deleting any existing notes** (`note` appends under existing notes), then check the task off:
  ```sh
  nextup note <task-id> "Fixed in PR #<number> (<pr-url>): <concise summary>"
  nextup done <task-id>
  ```
