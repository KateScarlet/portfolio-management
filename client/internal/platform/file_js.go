//go:build js && wasm

package platform

import (
	"context"
	"errors"
	"syscall/js"
)

func downloadBytesPlatform(filename, mimeType string, data []byte) error {
	doc := js.Global().Get("document")
	if doc.IsUndefined() || doc.IsNull() {
		return errors.New("当前环境不支持文件下载")
	}
	u8 := bytesToUint8Array(data)
	parts := js.Global().Get("Array").New(1)
	parts.SetIndex(0, u8)
	opts := js.Global().Get("Object").New()
	if mimeType != "" {
		opts.Set("type", mimeType)
	}
	blob := js.Global().Get("Blob").New(parts, opts)
	urlObj := js.Global().Get("URL")
	objURL := urlObj.Call("createObjectURL", blob)

	a := doc.Call("createElement", "a")
	a.Set("href", objURL)
	a.Set("download", filename)
	doc.Get("body").Call("appendChild", a)
	a.Call("click")
	a.Call("remove")
	urlObj.Call("revokeObjectURL", objURL)
	return nil
}

func pickTextFilePlatform(ctx context.Context, accept string) (string, string, error) {
	doc := js.Global().Get("document")
	if doc.IsUndefined() || doc.IsNull() {
		return "", "", errors.New("当前环境不支持文件选择")
	}

	type fileResult struct {
		name    string
		content string
		err     error
	}
	ch := make(chan fileResult, 1)

	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	if accept != "" {
		input.Set("accept", accept)
	}

	var onChange js.Func
	onChange = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		defer onChange.Release()
		files := input.Get("files")
		if files.IsUndefined() || files.IsNull() || files.Length() == 0 {
			ch <- fileResult{err: errors.New("未选择文件")}
			return nil
		}
		file := files.Index(0)
		fileName := file.Get("name").String()
		go func() {
			textVal, err := awaitPromise(ctx, file.Call("text"))
			if err != nil {
				ch <- fileResult{err: err}
				return
			}
			ch <- fileResult{name: fileName, content: textVal.String()}
		}()
		return nil
	})

	input.Call("addEventListener", "change", onChange)
	input.Call("click")

	select {
	case <-ctx.Done():
		return "", "", ctx.Err()
	case res := <-ch:
		return res.name, res.content, res.err
	}
}
