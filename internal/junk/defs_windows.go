//go:build windows

package junk

import "time"

func chromium(base string) []Target {
	subs := []string{`\User Data\*\Cache`, `\User Data\*\Code Cache`, `\User Data\*\GPUCache`,
		`\User Data\*\DawnCache`, `\User Data\*\DawnGraphiteCache`, `\User Data\*\DawnWebGPUCache`,
		`\User Data\ShaderCache`, `\User Data\GrShaderCache`, `\User Data\GraphiteDawnCache`,
		`\User Data\component_crx_cache`}
	var t []Target
	for _, s := range subs {
		t = append(t, Target{Pattern: base + s})
	}
	return t
}

func dirs(patterns ...string) []Target {
	t := make([]Target, 0, len(patterns))
	for _, p := range patterns {
		t = append(t, Target{Pattern: p})
	}
	return t
}

func platformDefs() []Def {
	const twoHours = 2 * time.Hour
	return []Def{
		// ---------------- System ----------------
		{ID: "user_temp", Name: "Your temporary files", Group: "System", Safety: "safe", Default: true,
			Desc: "Leftovers apps write to %TEMP% and forget about. Files touched in the last 2 hours are kept in case an installer is still using them.",
			Targets: []Target{{Pattern: `%TEMP%`, MinAge: twoHours}, {Pattern: `%LOCALAPPDATA%\Temp`, MinAge: twoHours}}},
		{ID: "win_temp", Name: "Windows temporary files", Group: "System", Safety: "safe", Default: true, Admin: true,
			Desc:    "The system-wide temp folder (C:\\Windows\\Temp). Needs administrator rights.",
			Targets: []Target{{Pattern: `%SystemRoot%\Temp`, MinAge: twoHours}}},
		{ID: "recycle", Name: "Recycle Bin", Group: "System", Safety: "caution", Special: "recyclebin",
			Desc: "Things you deleted earlier. Once emptied they can't be restored."},
		{ID: "thumbs", Name: "Thumbnail & icon cache", Group: "System", Safety: "safe", Default: true,
			Desc: "Picture previews Explorer saved. Windows rebuilds them as you browse. Files Explorer is using right now are skipped.",
			Targets: []Target{{Pattern: `%LOCALAPPDATA%\Microsoft\Windows\Explorer\thumbcache_*.db`, Files: true},
				{Pattern: `%LOCALAPPDATA%\Microsoft\Windows\Explorer\iconcache_*.db`, Files: true}}},
		{ID: "inetcache", Name: "Windows web cache", Group: "System", Safety: "safe", Default: true,
			Desc:    "Downloaded web content cached by Windows components and old Internet Explorer.",
			Targets: dirs(`%LOCALAPPDATA%\Microsoft\Windows\INetCache`)},
		{ID: "wer", Name: "Error reports", Group: "System", Safety: "safe", Default: true,
			Desc: "Reports Windows collected when apps crashed. They are only useful to Microsoft.",
			Targets: dirs(`%LOCALAPPDATA%\Microsoft\Windows\WER\ReportArchive`, `%LOCALAPPDATA%\Microsoft\Windows\WER\ReportQueue`,
				`%LOCALAPPDATA%\Microsoft\Windows\WER\Temp`, `%ProgramData%\Microsoft\Windows\WER\ReportArchive`,
				`%ProgramData%\Microsoft\Windows\WER\ReportQueue`, `%ProgramData%\Microsoft\Windows\WER\Temp`)},
		{ID: "dumps", Name: "Crash dumps", Group: "System", Safety: "safe", Default: true,
			Desc: "Memory snapshots saved when an app or Windows crashed. Can be several GB each.",
			Targets: []Target{{Pattern: `%LOCALAPPDATA%\CrashDumps`}, {Pattern: `%SystemRoot%\Minidump`},
				{Pattern: `%SystemRoot%\LiveKernelReports`}, {Pattern: `%SystemRoot%\MEMORY.DMP`, Files: true}}},
		{ID: "wu", Name: "Windows Update downloads", Group: "System", Safety: "safe", Default: true, Admin: true,
			Desc:    "Update files that were already installed. Windows downloads again anything it still needs.",
			Targets: dirs(`%SystemRoot%\SoftwareDistribution\Download`)},
		{ID: "dosvc", Name: "Delivery Optimization cache", Group: "System", Safety: "safe", Default: true, Admin: true,
			Desc:    "Update pieces Windows keeps to share with other PCs.",
			Targets: dirs(`%SystemRoot%\ServiceProfiles\NetworkService\AppData\Local\Microsoft\Windows\DeliveryOptimization\Cache`)},
		{ID: "winlogs", Name: "Windows log files", Group: "System", Safety: "safe", Default: true, Admin: true,
			Desc: "Old setup and servicing logs. The one Windows is writing to right now is skipped.",
			Targets: []Target{{Pattern: `%SystemRoot%\Logs\CBS\*.log`, Files: true, MinAge: 24 * time.Hour},
				{Pattern: `%SystemRoot%\Logs\CBS\*.cab`, Files: true}, {Pattern: `%SystemRoot%\Logs\DISM\*.log`, Files: true, MinAge: 24 * time.Hour},
				{Pattern: `%SystemRoot%\Logs\MoSetup\*.log`, Files: true, MinAge: 24 * time.Hour}}},
		{ID: "winold", Name: "Previous Windows installation", Group: "System", Safety: "caution", Special: "info",
			Desc:    "Windows.old holds your old Windows after an upgrade. Only Windows' own Disk Cleanup can remove it safely, so SpaceGoat opens that for you.",
			Targets: dirs(`%SystemDrive%\Windows.old`)},

		// ---------------- Browsers ----------------
		{ID: "chrome", Name: "Google Chrome cache", Group: "Browsers", Safety: "safe", Default: true,
			Desc: "Saved copies of websites. Pages may load a little slower the first time. Close Chrome first for the best result.",
			Targets: chromium(`%LOCALAPPDATA%\Google\Chrome`)},
		{ID: "edge", Name: "Microsoft Edge cache", Group: "Browsers", Safety: "safe", Default: true,
			Desc: "Saved copies of websites. Close Edge first for the best result.", Targets: chromium(`%LOCALAPPDATA%\Microsoft\Edge`)},
		{ID: "brave", Name: "Brave cache", Group: "Browsers", Safety: "safe", Default: true,
			Desc: "Saved copies of websites. Close Brave first for the best result.", Targets: chromium(`%LOCALAPPDATA%\BraveSoftware\Brave-Browser`)},
		{ID: "vivaldi", Name: "Vivaldi cache", Group: "Browsers", Safety: "safe", Default: true,
			Desc: "Saved copies of websites.", Targets: chromium(`%LOCALAPPDATA%\Vivaldi`)},
		{ID: "opera", Name: "Opera / Opera GX cache", Group: "Browsers", Safety: "safe", Default: true,
			Desc: "Saved copies of websites.",
			Targets: dirs(`%LOCALAPPDATA%\Opera Software\Opera*Stable\Cache`, `%LOCALAPPDATA%\Opera Software\Opera*Stable\*\Cache`,
				`%APPDATA%\Opera Software\Opera*Stable\Code Cache`, `%APPDATA%\Opera Software\Opera*Stable\GPUCache`,
				`%APPDATA%\Opera Software\Opera*Stable\*\Code Cache`, `%APPDATA%\Opera Software\Opera*Stable\*\GPUCache`,
				`%APPDATA%\Opera Software\Opera*Stable\ShaderCache`)},
		{ID: "firefox", Name: "Firefox cache", Group: "Browsers", Safety: "safe", Default: true,
			Desc:    "Saved copies of websites. Close Firefox first for the best result.",
			Targets: dirs(`%LOCALAPPDATA%\Mozilla\Firefox\Profiles\*\cache2`, `%LOCALAPPDATA%\Mozilla\Firefox\Profiles\*\startupCache`, `%LOCALAPPDATA%\Mozilla\Firefox\Profiles\*\thumbnails`)},

		// ---------------- Apps ----------------
		{ID: "discord", Name: "Discord cache", Group: "Apps", Safety: "safe", Default: true,
			Desc:    "Images and videos Discord saved from chats. They download again when you scroll back.",
			Targets: dirs(`%APPDATA%\discord\Cache`, `%APPDATA%\discord\Code Cache`, `%APPDATA%\discord\GPUCache`, `%APPDATA%\discordptb\Cache`, `%APPDATA%\discordcanary\Cache`)},
		{ID: "code", Name: "VS Code & Cursor caches", Group: "Apps", Safety: "safe", Default: true,
			Desc: "Editor caches, old logs and extension installers.",
			Targets: dirs(`%APPDATA%\Code\Cache`, `%APPDATA%\Code\CachedData`, `%APPDATA%\Code\Code Cache`, `%APPDATA%\Code\GPUCache`,
				`%APPDATA%\Code\CachedExtensionVSIXs`, `%APPDATA%\Code\logs`, `%APPDATA%\Cursor\Cache`, `%APPDATA%\Cursor\CachedData`,
				`%APPDATA%\Cursor\Code Cache`, `%APPDATA%\Cursor\GPUCache`, `%APPDATA%\Cursor\logs`)},
		{ID: "teams", Name: "Microsoft Teams cache", Group: "Apps", Safety: "safe", Default: true,
			Desc:    "Cached chat images and app files from classic Teams.",
			Targets: dirs(`%APPDATA%\Microsoft\Teams\Cache`, `%APPDATA%\Microsoft\Teams\Code Cache`, `%APPDATA%\Microsoft\Teams\GPUCache`, `%APPDATA%\Microsoft\Teams\tmp`)},
		{ID: "steam", Name: "Steam web cache", Group: "Apps", Safety: "safe", Default: true,
			Desc:    "Store pages and images Steam saved. Your games are not touched.",
			Targets: dirs(`%LOCALAPPDATA%\Steam\htmlcache`, `%ProgramFiles(x86)%\Steam\appcache\httpcache`)},
		{ID: "spotify", Name: "Spotify cache", Group: "Apps", Safety: "caution",
			Desc:    "Songs Spotify cached while streaming. Downloaded playlists may need downloading again.",
			Targets: dirs(`%LOCALAPPDATA%\Spotify\Data`, `%LOCALAPPDATA%\Spotify\Browser\Cache`)},
		{ID: "shaders", Name: "Graphics shader caches", Group: "Apps", Safety: "caution",
			Desc: "Precompiled graphics from NVIDIA, AMD, Intel and DirectX. Games may stutter for a minute while they rebuild them.",
			Targets: dirs(`%LOCALAPPDATA%\D3DSCache`, `%LOCALAPPDATA%\NVIDIA\DXCache`, `%LOCALAPPDATA%\NVIDIA\GLCache`,
				`%LOCALAPPDATA%\NVIDIA Corporation\NV_Cache`, `%ProgramData%\NVIDIA Corporation\NV_Cache`, `%LOCALAPPDATA%\AMD\DxCache`,
				`%LOCALAPPDATA%\AMD\DxcCache`, `%LOCALAPPDATA%\AMD\GLCache`, `%LOCALAPPDATA%\AMD\VkCache`, `%LOCALAPPDATA%\Intel\ShaderCache`)},

		// ---------------- Developer & AI ----------------
		{ID: "npm", Name: "npm & Yarn caches", Group: "Developer & AI", Safety: "caution",
			Desc:    "Package downloads kept by npm and Yarn. Projects keep working; installs re-download what they need.",
			Targets: dirs(`%LOCALAPPDATA%\npm-cache`, `%APPDATA%\npm-cache`, `%LOCALAPPDATA%\Yarn\Cache`)},
		{ID: "pip", Name: "pip cache", Group: "Developer & AI", Safety: "caution",
			Desc: "Python package downloads. Installed packages keep working.", Targets: dirs(`%LOCALAPPDATA%\pip\Cache`)},
		{ID: "gobuild", Name: "Go, Cargo & Gradle caches", Group: "Developer & AI", Safety: "caution",
			Desc:    "Build caches and downloaded archives. Next build is slower while they refill.",
			Targets: dirs(`%LOCALAPPDATA%\go-build`, `%USERPROFILE%\.cargo\registry\cache`, `%USERPROFILE%\.gradle\caches`, `%LOCALAPPDATA%\NuGet\v3-cache`, `%LOCALAPPDATA%\NuGet\plugins-cache`)},
		{ID: "hf", Name: "Downloaded AI models", Group: "Developer & AI", Safety: "caution",
			Desc:    "Hugging Face and PyTorch model downloads. Often many GB. Your code will download a model again the next time it needs it.",
			Targets: dirs(`%USERPROFILE%\.cache\huggingface`, `%USERPROFILE%\.cache\torch`)},
	}
}
