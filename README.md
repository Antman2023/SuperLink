# SuperLink

SuperLink frees space on a Windows drive by relocating a data folder to another drive and creating a directory junction at the original path. Apps can continue using that path after the move.

## Usage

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

SuperLink refuses existing destinations, drive roots, hidden or system source folders, and reparse points in the source tree or along either path. Files are copied using Windows’ native file copy, and directory timestamps are preserved. Review permissions at the destination if the original folder used custom access rules.

An open write handle can block copying. If the final check detects a source change, SuperLink aborts publication and attempts to restore the original path. It also attempts to restore that path if junction installation fails. Any copy already published remains at the destination for inspection. If the program is interrupted during the swap, look for the **.superlink-backup-…\original** folder next to the source and check both copies before retrying. The printed backup path identifies the original directory. If the original path is free, rename or move that backup back to the original path. If backup cleanup fails after a successful move, the junction already points to the destination and the error reports the remaining backup path.

## Build and test

Use Go 1.21 or later. GNU Make builds **superlink.exe**. The default is Windows ARM64. Choose the architecture to match the target machine.

```sh
make GOARCH=amd64
make GOARCH=arm64
```

Run **go test ./...** on Windows to exercise the migration and junctions. On other platforms, use Make to cross-compile the executable.

[WizTree](https://diskanalyzer.com/) can help find large folders to relocate.
