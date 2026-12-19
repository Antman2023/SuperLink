# SuperLink

SuperLink frees space on a Windows drive by relocating a data folder to another drive and creating a directory junction at the original path. Apps can continue using that path after the move.

## Desktop app

Download the package for your Windows architecture from the [latest release](https://github.com/Antman2023/SuperLink/releases/latest) and open **superlink-gui.exe**. The Wails window uses the Microsoft Edge WebView2 Runtime.

Use the settings button beside the version number to change **Appearance** (light or dark) and **Language** (简体中文 or English). Both follow Windows by default. Chinese display languages use Simplified Chinese, and other languages use English. SuperLink remembers your choices on this device. Select **System default** to follow Windows again.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/superlink-dark.png">
  <img src="docs/images/superlink.png" alt="SuperLink showing the destination path, copy progress, and cancel button during a sample folder migration">
</picture>

1. Browse for a source folder or drag it onto the source field.
2. Choose a folder on the drive that will store the data. The executable's folder is the default.
3. Check the paths and review the full generated destination. Close any apps using the source folder, then confirm the move.
4. Keep SuperLink open while it copies, checks and links the folder. The app shows the number and size of files copied and displays any errors and recovery paths. You can cancel during copying. SuperLink discards the temporary copy on cancellation, and the original path remains available.

## Command line

1. Place the matching Windows executable on the drive that will store the data. The source must be on an NTFS volume, and the destination needs enough free space for the entire folder.
2. Close all apps and background processes that use the folder. Use SuperLink for ordinary data folders with a backup of any important files.
3. Drag one folder onto the executable, or run the following in a terminal.

   ```powershell
   .\superlink.exe "C:\Data\Photos"
   ```

4. Review the source and destination on screen and enter **Y**. The destination mirrors the original drive letter and path under the executable's folder. With the executable in **D:\Tools**, the example above moves to **D:\Tools\C\Data\Photos**.

Use an account with write access to both directories and the source's parent. If Windows denies access, check the folder permissions and use an administrator terminal if necessary.

## Migration and recovery

SuperLink copies into a temporary directory and renames the source to a temporary backup while it checks the original files. It publishes the copy and installs the junction after those checks pass. The original path is unavailable during this final step.

Before copying, SuperLink scans the tree during preview and again after confirmation. It checks the source, final destination, temporary copy and backup paths, reserving space for temporary names. Paths over 260 characters are supported. The limits are 255 UTF-16 code units per name, 32,762 per full path and 4,089 for the junction target itself. Windows or a particular volume may impose stricter limits. If a check fails, shorten the reported name or choose a shorter destination and check again.

SuperLink refuses existing destinations, drive roots, hidden or system source folders, and reparse points in the source tree or along either path. Files are copied using Windows’ native file copy, and directory timestamps are preserved. Review permissions at the destination if the original folder used custom access rules.

An open write handle can block copying. If the final check detects a source change, SuperLink aborts publication and attempts to restore the original path. It also attempts to restore that path if junction installation fails. Any copy already published remains at the destination for inspection. If the program is interrupted during the swap, look for the **.superlink-backup-…\original** folder next to the source and check both copies before retrying. The printed backup path identifies the original directory. If the original path is free, rename or move that backup back to the original path. If backup cleanup fails after a successful move, the junction already points to the destination and the error reports the remaining backup path.

## Build and test

Use Go 1.26 or later. GNU Make defaults to Windows ARM64. The **cli** target builds **superlink.exe**, and **gui** embeds the frontend in **superlink-gui.exe**.

```sh
make cli gui GOARCH=amd64
make cli gui GOARCH=arm64
```

Run **go test -tags "gui,desktop,production" ./...** on Windows to exercise migration and desktop state handling. On other platforms, use Make to cross-compile both executables.

[WizTree](https://diskanalyzer.com/) can help find large folders to relocate.

## Publish a release

Tag the commit you want to ship with a new stable version in `vMAJOR.MINOR.PATCH` format. For example, from an up-to-date main branch, replace `v0.2.1` with the intended version and run

```sh
git tag -a v0.2.1 -m "SuperLink v0.2.1"
git push origin refs/tags/v0.2.1
```

GitHub Actions runs Windows tests and vet, then publishes a GitHub Release with generated notes once both builds and all checks pass. Each x64 and ARM64 ZIP contains the CLI and GUI with the tag embedded as their version. Download both ZIPs and `SHA256SUMS.txt` into one directory and run `sha256sum -c SHA256SUMS.txt` to verify them.

Branch and pull request builds use `dev` and never publish. For a local versioned build, use `make cli gui GOARCH=amd64 VERSION=v0.2.1`. If a run fails, check Actions and any existing draft before retrying. The workflow does not overwrite published releases.
