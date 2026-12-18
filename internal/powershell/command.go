package powershell

import (
	"encoding/base64"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

func Encode(script string) string {
	units := utf16.Encode([]rune(script))
	b := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(b[i*2:], unit)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func Command(script string) string {
	return "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand " + Encode(script)
}

func Quote(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }

const UTF8Input = `[Console]::InputEncoding=[Text.Encoding]::UTF8; [Console]::OutputEncoding=(New-Object Text.UTF8Encoding($false)); $OutputEncoding=[Console]::OutputEncoding; $ErrorActionPreference='Stop';`
