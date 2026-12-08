# Rendered workspace states

Frames of the native workspace drawn by MyGO's render plugin, not a screenshot
tool: the real view, at 2x, with no window around it. Each state appears in the
light and the dark palette, so the two can be compared side by side. Every frame
shows the card system: one 12 DIP corner, an 8 DIP gap on the window edges and
between panes, and three levels of lift — the rail flat, the list softly raised,
the editor the strongest.

| File | State |
| --- | --- |
| `workspace-*.png` | Three panes: notebook rail, note list, note preview with a link in the body |
| `long-title-*.png` | A notebook and a note title longer than the list and the pane |
| `deep-nesting-*.png` | A notebook tree ten levels deep, with the tenth level chosen |
| `empty-notebook-*.png` | A notebook with no notes, and no note open |
| `no-results-*.png` | A vault-wide search with no matches |
| `sync-error-*.png` | The footer's sync failure, with Details |
| `many-notes-*.png` | 36 notes across four days: day labels, the bottom fade, the cut-off last row |
| `narrow-*.png` | The single-pane layout below the 1024 DIP breakpoint |

They were made with the CPU renderer, so they are repeatable and need no GPU:

```
cd shell
RENDER_DIR=../tmp/frames CGO_ENABLED=0 go test -run TestRenderScreens .
```

Write the stills somewhere outside the repository when you only want to look at
them; copy the ones worth keeping here. The frames at 2x are wider than the
files committed here, which are downscaled to 1440 px (1200 px for `narrow`).

These are presentation fixtures. They show layout and tone, not live macOS or
Windows rendering, and they cannot prove window chrome, Mica or vibrancy.
