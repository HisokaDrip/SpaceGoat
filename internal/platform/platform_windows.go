//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32                = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOperationW   = shell32.NewProc("SHFileOperationW")
	procSHQueryRecycleBinW = shell32.NewProc("SHQueryRecycleBinW")
	procSHEmptyRecycleBinW = shell32.NewProc("SHEmptyRecycleBinW")
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procSetErrorMode       = kernel32.NewProc("SetErrorMode")
)

// Setup is called once at start-up.
func Setup() {
	// Don't pop "There is no disk in the drive" dialogs while probing drives.
	const semFailCriticalErrors, semNoOpenFileErrorBox = 0x0001, 0x8000
	procSetErrorMode.Call(semFailCriticalErrors | semNoOpenFileErrorBox)
}

// Drives lists the mounted volumes with their sizes.
func Drives() []Drive {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []Drive
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		rp, _ := windows.UTF16PtrFromString(root)
		var kind string
		switch windows.GetDriveType(rp) {
		case windows.DRIVE_FIXED:
			kind = "fixed"
		case windows.DRIVE_REMOVABLE:
			kind = "removable"
		case windows.DRIVE_REMOTE:
			kind = "network"
		case windows.DRIVE_CDROM:
			kind = "cdrom"
		case windows.DRIVE_RAMDISK:
			kind = "ram"
		default:
			continue
		}
		var free, total, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(rp, &free, &total, &totalFree); err != nil || total == 0 {
			continue // e.g. card reader with no card
		}
		var label, fs [windows.MAX_PATH + 1]uint16
		_ = windows.GetVolumeInformation(rp, &label[0], uint32(len(label)), nil, nil, nil, &fs[0], uint32(len(fs)))
		out = append(out, Drive{
			Path: root, Label: windows.UTF16ToString(label[:]), FS: windows.UTF16ToString(fs[:]),
			Kind: kind, Total: int64(total), Free: int64(free),
		})
	}
	return out
}

type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

const (
	foDelete           = 3
	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoErrorUI       = 0x0400
	fofWantNukeWarning = 0x4000
)

var shellMu sync.Mutex

// MoveToTrash sends a file or folder to the Recycle Bin.
func MoveToTrash(path string) error {
	shellMu.Lock()
	defer shellMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil {
		defer windows.CoUninitialize()
	}
	from, err := windows.UTF16FromString(filepath.Clean(path))
	if err != nil {
		return err
	}
	from = append(from, 0) // list must end with two NULs
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarning,
	}
	r, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if op.fAnyOperationsAborted != 0 {
		return errors.New("cancelled")
	}
	if r != 0 {
		return shellError(r)
	}
	if _, err := os.Lstat(path); err == nil {
		return errors.New("Windows could not move it to the Recycle Bin (it may be open in another app)")
	}
	return nil
}

func shellError(code uintptr) error {
	switch code {
	case 0x5, 0x78:
		return errors.New("access denied, try running as administrator")
	case 0x20:
		return errors.New("it's open in another app")
	case 0x2, 0x3, 0x7C:
		return errors.New("it no longer exists")
	case 0xB7:
		return errors.New("name too long for the Recycle Bin, use permanent delete")
	}
	return fmt.Errorf("Windows refused (code 0x%X)", code)
}

// DeletePermanently removes a file or folder without the Recycle Bin.
func DeletePermanently(path string) error {
	return os.RemoveAll(path)
}

// Reveal opens Explorer with the item selected.
func Reveal(path string) error {
	path = filepath.Clean(path)
	cmd := exec.Command("explorer.exe")
	vol := filepath.VolumeName(path)
	if strings.EqualFold(strings.TrimRight(path, `\`), vol) {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe "` + vol + `\"`}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	}
	return cmd.Start()
}

// OpenFolder opens a folder in Explorer.
func OpenFolder(path string) error {
	path = filepath.Clean(path)
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return errors.New("that folder no longer exists")
	}
	cmd := exec.Command("explorer.exe")
	p := strings.TrimRight(path, `\`)
	if vol := filepath.VolumeName(path); strings.EqualFold(p, vol) {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe ` + vol + `\`}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe "` + p + `"`}
	}
	return cmd.Start()
}

// IsAdmin reports whether the process runs elevated.
func IsAdmin() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// RelaunchAsAdmin starts a new elevated copy of the program. The caller
// should quit afterwards.
func RelaunchAsAdmin() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err := windows.ShellExecute(0, verb, file, nil, dir, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("the administrator prompt was declined")
		}
		return err
	}
	return nil
}

// OpenURI opens a URI or program through the shell (ms-settings:, cleanmgr...).
func OpenURI(target string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	t, _ := windows.UTF16PtrFromString(target)
	return windows.ShellExecute(0, verb, t, nil, nil, windows.SW_SHOWNORMAL)
}

type shQueryRBInfo struct {
	cbSize      uint32
	i64Size     int64
	i64NumItems int64
}

// RecycleBin returns the total size and item count across all drives.
func RecycleBin() (size, items int64, err error) {
	info := shQueryRBInfo{}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, _ := procSHQueryRecycleBinW.Call(0, uintptr(unsafe.Pointer(&info)))
	if r != 0 {
		return 0, 0, fmt.Errorf("could not read the Recycle Bin (0x%X)", r)
	}
	return info.i64Size, info.i64NumItems, nil
}

// EmptyRecycleBin empties the Recycle Bin on every drive.
func EmptyRecycleBin() error {
	const noConfirm, noProgress, noSound = 0x1, 0x2, 0x4
	r, _, _ := procSHEmptyRecycleBinW.Call(0, 0, noConfirm|noProgress|noSound)
	if r != 0 && r != 0x8000FFFF { // E_UNEXPECTED means it was already empty
		return fmt.Errorf("could not empty the Recycle Bin (0x%X)", r)
	}
	return nil
}

// FileKey returns an identity for the file's data so hard links to the same
// file are not reported as duplicates.
func FileKey(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x:%x:%x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}

func longPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}

var (
	protOnce          sync.Once
	protExact, protTr []string
)

func buildProtected() {
	env := func(k string) string { return os.Getenv(k) }
	sysDrive := env("SystemDrive")
	if sysDrive == "" {
		sysDrive = "C:"
	}
	profile := env("USERPROFILE")
	exact := []string{
		profile, filepath.Join(sysDrive+`\`, "Users"), env("ProgramFiles"), env("ProgramFiles(x86)"),
		env("ProgramW6432"), env("ProgramData"), env("PUBLIC"), filepath.Join(sysDrive+`\`, "Users", "Default"),
		filepath.Join(profile, "AppData"), env("LOCALAPPDATA"), env("APPDATA"),
		filepath.Join(profile, "Desktop"), filepath.Join(profile, "Documents"), filepath.Join(profile, "Downloads"),
		filepath.Join(profile, "Pictures"), filepath.Join(profile, "Music"), filepath.Join(profile, "Videos"),
		filepath.Join(profile, "OneDrive"), filepath.Join(env("LOCALAPPDATA"), "Microsoft"),
		filepath.Join(env("APPDATA"), "Microsoft"), filepath.Join(env("LOCALAPPDATA"), "Packages"),
		filepath.Join(env("ProgramFiles"), "WindowsApps"),
	}
	tree := []string{
		env("SystemRoot"), env("windir"),
		filepath.Join(sysDrive+`\`, "Boot"), filepath.Join(sysDrive+`\`, "Recovery"),
		filepath.Join(sysDrive+`\`, "EFI"),
		filepath.Join(env("ProgramFiles"), "Windows Defender"), filepath.Join(env("ProgramFiles"), "Common Files"),
		filepath.Join(env("ProgramFiles(x86)"), "Common Files"),
		filepath.Join(env("ProgramData"), "Microsoft"),
		filepath.Join(env("LOCALAPPDATA"), "Microsoft", "Windows"),
		filepath.Join(env("APPDATA"), "Microsoft", "Windows"),
	}
	for _, e := range exact {
		if e != "" && filepath.IsAbs(e) {
			protExact = append(protExact, normalize(e))
		}
	}
	for _, e := range tree {
		if e != "" && filepath.IsAbs(e) {
			protTr = append(protTr, normalize(e))
		}
	}
}

func protectedExact() []string { protOnce.Do(buildProtected); return protExact }
func protectedTree() []string  { protOnce.Do(buildProtected); return protTr }

// IsUnderSystemFolders reports whether a path is inside folders the duplicate
// finder skips by default (system and installed apps).
func SystemFolderNames() []string {
	return []string{"windows", "program files", "program files (x86)", "programdata", "appdata",
		"$recycle.bin", "system volume information", "recovery", "windowsapps", "winsxs",
		"node_modules", ".git", ".svn", "site-packages", ".venv", "venv", "__pycache__", ".gradle",
		".m2", ".nuget", ".cargo", ".rustup", "steamapps", "$windows.~bt", "$windows.~ws", "windows.old",
		"msocache", "intel", "amd", "nvidia", "perflogs"}
}

// CaseInsensitive is true on Windows.
const CaseInsensitive = true

var procGetCompressedFileSizeW = kernel32.NewProc("GetCompressedFileSizeW")

// DiskSize is how much space a file really takes on the disk. Sparse and
// compressed files can say 500 GB but use only 10 MB; files that live only
// in the cloud (OneDrive) take nothing here.
func DiskSize(path string, info os.FileInfo) int64 {
	size := info.Size()
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return size
	}
	const sparse, compressed, offline, recallOpen, recallData = 0x200, 0x800, 0x1000, 0x40000, 0x400000
	a := d.FileAttributes
	if a&(offline|recallOpen|recallData) != 0 {
		return 0
	}
	if a&(sparse|compressed) == 0 {
		return size
	}
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return size
	}
	var high uint32
	low, _, e := procGetCompressedFileSizeW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xFFFFFFFF && e != nil && e != windows.ERROR_SUCCESS {
		return size
	}
	if real := int64(high)<<32 | int64(uint32(low)); real < size {
		return real
	}
	return size
}
