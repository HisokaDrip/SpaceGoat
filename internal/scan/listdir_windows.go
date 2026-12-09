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
		emitFind(&fd, fn)
		r, _, e := procFindNextFileW.Call(uintptr(handle), uintptr(unsafe.Pointer(&fd)))
		if r == 0 {
			if e == windows.ERROR_NO_MORE_FILES {
				return nil
			}
			return e
		}
	}
}

func emitFind(fd *findData, fn func(e entry)) {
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
	}
	fn(e)
}
