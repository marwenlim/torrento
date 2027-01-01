# Welcome to Your New Wails3 Project!

Congratulations on generating your Wails3 application! This README will guide you through the next steps to get your project up and running.

## Getting Started

1. Navigate to your project directory in the terminal.

2. To run your application in development mode, use the following command:

   ```
   wails3 dev
   ```

   This will start your application and enable hot-reloading for both frontend and backend changes.

3. To build your application for production, use:

   ```
   wails3 build
   ```

   This will create a production-ready executable in the `build` directory.

## Persisted Data (Download Queue)

The download queue is persisted automatically, so it survives restarts and crashes —
no "Save" or "Load" action is required.

- **File location** (a single human-inspectable JSON file, no database):
  - macOS: `~/Library/Application Support/torrento/queue.json`
  - Windows: `%APPDATA%\torrento\queue.json`
  - Linux: `~/.config/torrento/queue.json`
- **Automatic**: the queue is saved after every state change (add, pause, resume,
  retry, delete) and on quit, and loaded on startup.
- **Crash safety**: each write goes to a temporary file that is atomically renamed,
  so an interrupted write never corrupts the saved queue.
- **Status on restart**: a torrent that was *Downloading* is restored as *Paused*
  (the connection cannot survive a restart); *Paused*, *Finished*, and *Failed*
  statuses are preserved with their progress.
- **Format versioning**: the file carries a `version` field. If the version does not
  match the running app (after an update), the old file is discarded and the app
  starts with an empty queue — no migration is performed.
- **No saved data or corrupted file**: the app shows an empty, usable queue and does
  not crash.

## Persisted Data (Torrent Metadata)

When a torrent is added, the application parses the `.torrent` file and stores its
complete metadata, so a future download feature can reach the trackers and download the
files without re-reading the file. No user action is required and no new UI is shown.

- **File location**: `torrento/metadata.json` in the same config directory as the queue
  above (e.g. `~/Library/Application Support/torrento/metadata.json` on macOS).
- **Contents**: the metadata for each active torrent, keyed by its information hash —
  name, piece length, pieces, file layout, trackers, web seeds, and optional fields
  (comment, created by, creation date, private).
- **Automatic**: metadata is stored when a torrent is added and removed when the torrent
  is deleted, so nothing is left behind.
- **Crash safety / format versioning**: the same atomic write-and-rename and `version`
  behaviour as the queue file.
- **Scope**: only v1 torrents are parsed; a v2 or hybrid torrent (an `info.metainfo`
  field) is rejected as an unsupported version. A tracker-less torrent is still parsed
  and stored, with no trackers recorded.

## Downloading Torrents

When a valid v1 torrent is added, the application **automatically** downloads it: it
contacts the torrent's tracker(s), connects to peers, retrieves and verifies the pieces
(SHA-1 against `info.pieces`), assembles the file(s) into the download folder, and drives
the queue row `Queued → Downloading → Finished` (or `Failed`). No second user action is
required.

- **Independent and parallel**: each torrent downloads in its own lane (a goroutine); one
  torrent's start, finish, failure, pause, or removal never stops, blocks, or slows the
  others.
- **Configurable concurrency cap**: a global cap bounds how many torrents download at once.
  The oldest waiting torrent is promoted as each slot frees. The cap is set from a control
  on the main queue screen and persists across restarts.
  - **Default**: `5` simultaneous downloads.
  - **Storage**: `torrento/settings.json` in the same config directory as the queue and
    metadata (e.g. `~/Library/Application Support/torrento/settings.json` on macOS), using
    the same atomic write-and-rename and `version` behaviour. A missing/corrupt/mismatched
    file falls back to the default without crashing.
- **Resume**: a download writes to a per-torrent `.part` file in the download folder.
  On pause, retry, or restart the `.part` is re-checked against `info.pieces` and valid
  pieces are skipped, so nothing already received is re-downloaded. On completion the
  `.part` is atomically renamed to the final file name(s).
- **No source to reach**: a torrent with neither a tracker nor a web seed is not launched;
  it stays `Queued` (a non-downloading state) with a clear indication, and the queue
  contract is unchanged (no new status or field).
- **No new dependency**: the download engine is built from the Go standard library
  (`net`, `net/http`, `crypto/sha1`) and the existing `internal/torrent` bencode codec —
  consistent with the project's zero-dependency direction.

## Exploring Wails3 Features

Now that you have your project set up, it's time to explore the features that Wails3 offers:

1. **Check out the examples**: The best way to learn is by example. Visit the `examples` directory in the `v3/examples` directory to see various sample applications.

2. **Run an example**: To run any of the examples, navigate to the example's directory and use:

   ```
   go run .
   ```

   Note: Some examples may be under development during the alpha phase.

3. **Explore the documentation**: Visit the [Wails3 documentation](https://v3.wails.io/) for in-depth guides and API references.

4. **Join the community**: Have questions or want to share your progress? Join the [Wails Discord](https://discord.gg/JDdSxwjhGf) or visit the [Wails discussions on GitHub](https://github.com/wailsapp/wails/discussions).

## Project Structure

Take a moment to familiarize yourself with your project structure:

- `frontend/`: Contains your frontend code (HTML, CSS, JavaScript/TypeScript)
- `main.go`: The entry point of your Go backend
- `app.go`: Define your application structure and methods here
- `wails.json`: Configuration file for your Wails project

## Next Steps

1. Modify the frontend in the `frontend/` directory to create your desired UI.
2. Add backend functionality in `main.go`.
3. Use `wails3 dev` to see your changes in real-time.
4. When ready, build your application with `wails3 build`.

Happy coding with Wails3! If you encounter any issues or have questions, don't hesitate to consult the documentation or reach out to the Wails community.
