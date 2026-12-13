package filepick

import (
	"os/exec"
	"strings"
	"syscall"
)

func command(title string, f Filter) (*exec.Cmd, error) {
	ps := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	filter := "All files|*.*"
	if len(f.Exts) > 0 {
		pats := make([]string, len(f.Exts))
		for i, e := range f.Exts {
			pats[i] = "*." + e
		}
		filter = f.Name + "|" + strings.Join(pats, ";") + "|" + filter
	}
	initial := "[Environment]::GetFolderPath('MyDocuments')"
	if f.Name == "Images" {
		initial = "[Environment]::GetFolderPath('MyPictures')"
	}
	script := "Add-Type -AssemblyName System.Windows.Forms;" +
		"Add-Type @'\nusing System;\nusing System.Runtime.InteropServices;\npublic class DpiHelper {\n  [DllImport(\"user32.dll\")] public static extern bool SetProcessDpiAwarenessContext(IntPtr value);\n  [DllImport(\"user32.dll\")] public static extern bool SetProcessDPIAware();\n  public static void Enable() { try { if (!SetProcessDpiAwarenessContext(new IntPtr(-4))) SetProcessDPIAware(); } catch { SetProcessDPIAware(); } }\n}\n'@;" +
		"[DpiHelper]::Enable() | Out-Null;" +
		"[System.Windows.Forms.Application]::EnableVisualStyles();" +
		"$d = New-Object System.Windows.Forms.OpenFileDialog;" +
		"$d.Title = " + ps(title) + ";" +
		"$d.Filter = " + ps(filter) + ";" +
		"$d.InitialDirectory = " + initial + ";" +
		"$d.RestoreDirectory = $true;" +
		"$d.AutoUpgradeEnabled = $true;" +
		"$d.CheckFileExists = $true;" +
		"$d.DereferenceLinks = $true;" +
		"if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.Write($d.FileName) } else { exit 1 }"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	// The app is a GUI build: keep PowerShell's console window from flashing.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return cmd, nil
}
