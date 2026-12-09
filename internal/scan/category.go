package scan

// Category groups file extensions into plain-language buckets.
func Category(ext string) string {
	if c, ok := catByExt[ext]; ok {
		return c
	}
	return "other"
}

var catByExt = map[string]string{}

func init() {
	add := func(cat string, exts ...string) {
		for _, e := range exts {
			catByExt[e] = cat
		}
	}
	add("video", "mp4", "mkv", "avi", "mov", "wmv", "flv", "webm", "m4v", "mpg", "mpeg", "3gp", "ts", "m2ts", "mts", "vob", "ogv", "rmvb", "prproj", "veg", "braw", "r3d")
	add("image", "jpg", "jpeg", "png", "gif", "bmp", "tif", "tiff", "webp", "heic", "heif", "raw", "cr2", "cr3", "nef", "arw", "dng", "orf", "rw2", "psd", "psb", "ai", "svg", "ico", "xcf", "kra", "exr", "hdr", "tga", "avif", "jxl")
	add("audio", "mp3", "wav", "flac", "aac", "ogg", "opus", "m4a", "wma", "aiff", "aif", "alac", "mid", "midi", "flp", "als", "ptx", "aup3", "caf")
	add("document", "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp", "rtf", "txt", "md", "csv", "epub", "mobi", "pages", "numbers", "key", "one", "pst", "ost", "xps", "djvu", "tex")
	add("archive", "zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst", "lz", "lzma", "cab", "arj", "z", "jar", "apk", "aab", "xapk", "whl", "nupkg", "deb", "rpm", "dmg", "pkg")
	add("app", "exe", "msi", "msix", "msixbundle", "appx", "appxbundle", "dll", "drv", "ocx", "com", "scr", "cpl", "efi", "bat", "cmd", "ps1", "lnk", "appimage")
	add("disk", "iso", "img", "vhd", "vhdx", "vmdk", "vdi", "qcow2", "bin", "cue", "nrg", "mdf", "wim", "esd", "swm", "hdd", "ova", "ovf", "avhdx")
	add("code", "go", "js", "mjs", "cjs", "ts", "tsx", "jsx", "py", "pyc", "pyd", "ipynb", "java", "class", "kt", "c", "h", "cpp", "hpp", "cc", "cs", "rs", "rb", "php", "swift", "m", "lua", "r", "sql", "sh", "html", "htm", "css", "scss", "json", "yaml", "yml", "toml", "xml", "pdb", "obj", "o", "a", "lib", "so", "pyi", "map", "wasm", "node", "dart", "vue", "svelte", "gradle", "sln", "csproj")
	add("game", "pak", "ucas", "utoc", "vpk", "bsa", "ba2", "esm", "esp", "unity3d", "assets", "resource", "bundle", "forge", "rpf", "big", "wad", "dat", "arc", "pck", "sav", "gcf", "ncf")
	add("system", "nvph", "dxc", "glc", "vkc", "sys", "log", "tmp", "temp", "cache", "etl", "evtx", "dmp", "mdmp", "hdmp", "db", "sqlite", "sqlite3", "ldb", "dbf", "edb", "jfm", "chk", "bak", "old", "regtrans-ms", "blf", "cat", "mum", "manifest", "ini", "cfg", "dll_", "msp", "mui", "nls", "ttf", "otf", "ttc", "woff", "woff2", "fon", "pf", "pri", "dat_", "idx", "ost_", "pma", "ckpt", "safetensors", "gguf", "pt", "pth", "onnx", "h5", "pb", "tflite", "npy", "npz", "parquet")
	// AI model weights are big and worth calling out separately.
	add("model", "safetensors", "gguf", "pt", "pth", "onnx", "h5", "pb", "tflite", "ckpt")
	// "ts" is far more often a video stream than TypeScript on a typical PC.
	catByExt["ts"] = "video"
}
