package backupbrowser

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const PreviewLimit = 1 << 20

var ErrPreviewTooLarge = errors.New("backup file exceeds the 1 MiB preview limit")

func PreviewText(content string) (string, error) {
	if len(content) > PreviewLimit {
		return "", ErrPreviewTooLarge
	}
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return "", errors.New("only text files can be previewed")
	}
	return content, nil
}
