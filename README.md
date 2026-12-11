<p align="center">
  <img src="build/appicon.png" width="112" alt="SpaceGoat icon">
</p>

<h1 align="center">SpaceGoat</h1>
<p align="center"><b>See what is filling up your disk, then free the space.</b></p>

![Explore view](docs/screenshots/explore.png)

## The problem

Your disk is full, but you don't know why.
Big files hide deep inside folders.
Junk files pile up on their own.

## How SpaceGoat works

1. It reads every folder on your drive, very fast.
2. It adds up the size of each folder.
3. It shows the biggest folders first, as a list and as rings.
4. It finds junk files and copies of the same file.
5. You pick what to delete. It goes to the Recycle Bin, so you can still get it back.

## How to use it

1. Download **SpaceGoat.exe** from [Releases](../../releases/latest). No install needed.
2. Open it and pick a drive. Wait for the scan.
3. Open the biggest folders to see what is inside.
4. Tick what you don't need and press **Delete**.

Other tabs:
- **Clean up:** deletes junk like temp files and browser cache. Each item says if it's safe.
- **Duplicates:** finds the same file saved more than once.
- **Biggest files:** the 500 biggest files on the drive.
- **File types:** how much space videos, pictures, games and so on take.
- **Exclusions:** folders you never want scanned or touched.

Works with a screen reader and the keyboard. Press **F1** to see all shortcuts.

<p>
  <img src="docs/screenshots/cleanup.png" width="49%" alt="Clean up junk">
  <img src="docs/screenshots/duplicates.png" width="49%" alt="Duplicates">
  <img src="docs/screenshots/biggest.png" width="49%" alt="Biggest files">
  <img src="docs/screenshots/delete-done.png" width="49%" alt="Delete finished: freed 21.3 GB">
</p>

## Problems I faced

- **Speed.** Reading a big drive one folder at a time was slow. Now it reads many folders at the same time.
- **Counting twice.** Some folders are only shortcuts to other folders. They made sizes wrong, so SpaceGoat skips them.
- **Not breaking Windows.** Deleting the wrong file can break your PC. So Windows folders are locked, and files go to the Recycle Bin first.
- **Files in use.** Some junk files are open in other apps. SpaceGoat skips them instead of crashing.
- **OneDrive.** Some OneDrive files are only online. Opening them would download them, so SpaceGoat leaves them alone.
- **Real duplicates.** Two files with the same name are not always the same. SpaceGoat checks what is inside each file.
- **Screen readers.** Lists with thousands of rows were hard to read out loud. Each row is now read as one short sentence.

## License

MIT
