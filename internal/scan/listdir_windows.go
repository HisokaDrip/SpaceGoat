//go:build windows

package scan

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modkernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procFindFirstFileExW = modkernel32.NewProc("FindFirstFileExW")
	procFindNextFileW    = modkernel32.NewProc("FindNextFileW")
	procGetCompressedSz  = modkernel32.NewProc("GetCompressedFileSizeW")
)

// findData mirrors WIN32_FIND_DATAW exactly (592 bytes). The struct in
// x/sys/windows is one character short, so we keep our own.
type findData struct {
	FileAttributes    uint32
	CreationTime      windows.Filetime
	LastAccessTime    windows.Filetime
	LastWriteTime     windows.Filetime
	FileSizeHigh      uint32
	FileSizeLow       uint32
	Reserved0         uint32 // reparse tag when FILE_ATTRIBUTE_REPARSE_POINT is set
	Reserved1         uint32
	FileName          [260]uint16
	AlternateFileName [14]uint16
}

const (
	findExInfoBasic        = 1
	findExSearchNameMatch  = 0
	findFirstExLargeFetch  = 2
	attrDirectory          = 0x10
	attrSparse             = 0x200
	attrCompressed         = 0x800
	attrReparsePoint       = 0x400
	attrOffline            = 0x1000
	attrRecallOnOpen       = 0x40000
	attrRecallOnDataAccess = 0x400000
	tagMountPoint          = 0xA0000003
	tagSymlink             = 0xA000000C
	epochDiff              = 116444736000000000
)

// LongPath converts a normal Windows path into the \\?\ form so that very
// deep folders (longer than 260 characters) can still be read.
func LongPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}

func listDir(path string, fn func(e entry)) error {
	pattern := LongPath(strings.TrimRight(path, `\`) + `\*`)
	p, err := windows.UTF16PtrFromString(pattern)
	if err != nil {
		return err
	}
	var fd findData
	h, _, e1 := procFindFirstFileExW.Call(
		uintptr(unsafe.Pointer(p)),
		findExInfoBasic,
		uintptr(unsafe.Pointer(&fd)),
		findExSearchNameMatch,
		0,
		findFirstExLargeFetch,
	)
	handle := windows.Handle(h)
	if handle == windows.InvalidHandle {
		if e1 == windows.ERROR_FILE_NOT_FOUND {
			return nil
		}
		return e1
	}
	defer windows.FindClose(handle)
	for {
		emitFind(path, &fd, fn)
		r, _, e := procFindNextFileW.Call(uintptr(handle), uintptr(unsafe.Pointer(&fd)))
		if r == 0 {
			if e == windows.ERROR_NO_MORE_FILES {
				return nil
			}
			return e
		}
	}
}

func emitFind(dir string, fd *findData, fn func(e entry)) {
	name := windows.UTF16ToString(fd.FileName[:])
	if name == "." || name == ".." || name == "" {
		return
	}
	a := fd.FileAttributes
	e := entry{name: name}
	ft := int64(fd.LastWriteTime.HighDateTime)<<32 | int64(fd.LastWriteTime.LowDateTime)
	if ft > epochDiff {
		e.mod = (ft - epochDiff) / 10000000
	}
	if a&attrReparsePoint != 0 && (fd.Reserved0 == tagMountPoint || fd.Reserved0 == tagSymlink) {
		e.skip = true // junctions and symlinks point at data counted elsewhere
		fn(e)
		return
	}
	cloudOnly := a&(attrOffline|attrRecallOnOpen|attrRecallOnDataAccess) != 0
	if a&attrDirectory != 0 {
		e.isDir = true
		e.noRecurse = a&attrRecallOnOpen != 0 // opening would make OneDrive download the listing
		fn(e)
		return
	}
	if !cloudOnly {
		e.size = int64(fd.FileSizeHigh)<<32 | int64(fd.FileSizeLow)
		// A sparse or compressed file can say 500 GB but really use 10 MB.
		// Count what it really takes on the disk.
		if a&(attrSparse|attrCompressed) != 0 {
			if real, ok := onDisk(strings.TrimRight(dir, `\`) + `\` + name); ok && real < e.size {
				e.size = real
			}
		}
	}
	fn(e)
}

// onDisk asks Windows how much space a file really takes on the disk.
func onDisk(path string) (int64, bool) {
	p, err := windows.UTF16PtrFromString(LongPath(path))
	if err != nil {
		return 0, false
	}
	var high uint32
	low, _, e := procGetCompressedSz.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xFFFFFFFF && e != nil && e != windows.ERROR_SUCCESS {
		return 0, false
	}
	return int64(high)<<32 | int64(uint32(low)), true
}
