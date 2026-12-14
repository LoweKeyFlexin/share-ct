# share-ct Agent Notes

## NextUp Tasks, Notes & Attachments

When the user points you to a NextUp link (`nextup://list/<uuid>`, `nextup://task/<uuid>`, or `nextup://space/<uuid>`), inspect and update it using the installed Mac app's built-in CLI — **never** read or write NextUp's SwiftData `.store` files directly:

```sh
NEXTUP="/Applications/NextUp.app/Contents/MacOS/NextUp"
"$NEXTUP" --cli list nextup://list/<uuid>
"$NEXTUP" --cli show nextup://task/<uuid>
```

- **Attachments (screenshots, videos, PDFs, files)**: export attachments to external scratch storage on the 2TB drive (never internal SSD `/tmp`):
  ```sh
  mkdir -p /Volumes/2TB/Documents/.cttmp/nextup-attachments
  "$NEXTUP" --cli attachment <attachment-id> > /Volumes/2TB/Documents/.cttmp/nextup-attachments/<filename>
  ```
- **Standard completion procedure**: after landing the fix in a pull request, append a note recording the PR number and URL **without deleting any existing notes** (`--cli note` appends under existing notes), then check the task off:
  ```sh
  "$NEXTUP" --cli note <task-id> "Fixed in PR #<number> (<pr-url>): <concise summary>"
  "$NEXTUP" --cli done <task-id>
  ```
