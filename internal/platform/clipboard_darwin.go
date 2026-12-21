package platform

import (
	"context"
	"os/exec"
	"strings"
)

func clipboardFiles(ctx context.Context, files []string) error {
	js := `function run(argv) { ObjC.import('AppKit'); const p = $.NSPasteboard.generalPasteboard; p.clearContents; const items = $.NSMutableArray.alloc.init; for (const path of argv) items.addObject($.NSURL.fileURLWithPath(path)); if (!p.writeObjects(items)) throw Error('clipboard'); }`
	args := append([]string{"-l", "JavaScript", "-e", js, "--"}, files...)
	return exec.CommandContext(ctx, "osascript", args...).Run()
}

func clipboardText(ctx context.Context, text string) error {
	cmd := exec.CommandContext(ctx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
