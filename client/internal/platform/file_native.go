//go:build !js

package platform

import (
	"context"
	"errors"
	"os"

	"github.com/egoist/mygo"
)

func downloadBytesPlatform(filename, _ string, data []byte) error {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		DefaultPath: filename,
	})
	if err != nil {
		return err
	}
	if path == "" {
		return errors.New("已取消保存")
	}
	return os.WriteFile(path, data, 0o600)
}

func pickTextFilePlatform(_ context.Context, _ string) (string, string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{})
	if err != nil {
		return "", "", err
	}
	if len(paths) == 0 || paths[0] == "" {
		return "", "", errors.New("已取消选择文件")
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil {
		return "", "", err
	}
	return paths[0], string(raw), nil
}
