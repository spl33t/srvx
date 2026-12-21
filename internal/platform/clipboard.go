package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Clipboard tries every native file provider before falling back to plain text.
func Clipboard(ctx context.Context, feedback io.Writer, files []string, text string) (bool, error) {
	return copyClipboard(ctx, feedback, files, text, clipboardFiles, clipboardText)
}

func copyClipboard(ctx context.Context, feedback io.Writer, files []string, text string,
	copyFiles func(context.Context, []string) error, copyText func(context.Context, string) error) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if len(files) != 0 {
		fmt.Fprintln(feedback, "[*] Копируем файлы комплекта в буфер обмена...")
		if err := copyFiles(ctx, files); err == nil {
			return true, nil
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		fmt.Fprintln(feedback, "[!] Не удалось скопировать файлы в буфер обмена.")
	}
	if text == "" {
		return false, errors.New("нет текста для буфера обмена")
	}
	fmt.Fprintln(feedback, "[*] Копируем текст сценария в буфер обмена...")
	return false, copyText(ctx, text)
}
