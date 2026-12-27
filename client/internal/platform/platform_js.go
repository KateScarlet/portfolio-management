//go:build js && wasm

package platform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"syscall/js"
)

func getStoragePlatform(key string) string {
	ls := js.Global().Get("localStorage")
	if ls.IsUndefined() || ls.IsNull() {
		return ""
	}
	v := ls.Call("getItem", key)
	if v.IsNull() || v.IsUndefined() {
		return ""
	}
	return v.String()
}

func setStoragePlatform(key, value string) {
	ls := js.Global().Get("localStorage")
	if ls.IsUndefined() || ls.IsNull() {
		return
	}
	if value == "" {
		ls.Call("removeItem", key)
		return
	}
	ls.Call("setItem", key, value)
}

func isDesktopPlatform() bool {
	return false
}

func navigateOIDCPlatform(baseURL string) {
	loc := js.Global().Get("window").Get("location")
	if loc.IsUndefined() || loc.IsNull() {
		return
	}
	loc.Call("assign", strings.TrimRight(baseURL, "/")+"/api/auth/oidc")
}

func isWebAuthnSupportedPlatform() bool {
	return !js.Global().Get("PublicKeyCredential").IsUndefined()
}

type webAuthnRequestOptions struct {
	PublicKey struct {
		Challenge        string `json:"challenge"`
		Timeout          int    `json:"timeout,omitempty"`
		RPID             string `json:"rpId,omitempty"`
		UserVerification string `json:"userVerification,omitempty"`
		AllowCredentials []struct {
			Type       string   `json:"type"`
			ID         string   `json:"id"`
			Transports []string `json:"transports,omitempty"`
		} `json:"allowCredentials,omitempty"`
	} `json:"publicKey"`
}

func authenticatePasskeyPlatform(ctx context.Context, optionsJSON json.RawMessage) (json.RawMessage, error) {
	if !isWebAuthnSupportedPlatform() {
		return nil, errors.New("当前浏览器不支持 Passkey")
	}

	var opts webAuthnRequestOptions
	if err := json.Unmarshal(optionsJSON, &opts); err != nil {
		return nil, fmt.Errorf("解析 WebAuthn 参数失败: %w", err)
	}
	if opts.PublicKey.Challenge == "" {
		// Support flat PublicKeyCredentialRequestOptionsJSON without outer "publicKey" wrapper.
		if err := json.Unmarshal(optionsJSON, &opts.PublicKey); err != nil {
			return nil, fmt.Errorf("解析 WebAuthn 参数失败: %w", err)
		}
	}

	challengeBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(opts.PublicKey.Challenge, "="))
	if err != nil {
		return nil, fmt.Errorf("解码 challenge 失败: %w", err)
	}

	pk := js.Global().Get("Object").New()
	pk.Set("challenge", bytesToUint8Array(challengeBytes))
	if opts.PublicKey.Timeout > 0 {
		pk.Set("timeout", opts.PublicKey.Timeout)
	}
	if opts.PublicKey.RPID != "" {
		pk.Set("rpId", opts.PublicKey.RPID)
	}
	if opts.PublicKey.UserVerification != "" {
		pk.Set("userVerification", opts.PublicKey.UserVerification)
	}
	if len(opts.PublicKey.AllowCredentials) > 0 {
		arr := js.Global().Get("Array").New(len(opts.PublicKey.AllowCredentials))
		for i, cred := range opts.PublicKey.AllowCredentials {
			idBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(cred.ID, "="))
			if err != nil {
				continue
			}
			item := js.Global().Get("Object").New()
			item.Set("type", cred.Type)
			item.Set("id", bytesToUint8Array(idBytes))
			if len(cred.Transports) > 0 {
				transports := js.Global().Get("Array").New(len(cred.Transports))
				for j, tr := range cred.Transports {
					transports.SetIndex(j, tr)
				}
				item.Set("transports", transports)
			}
			arr.SetIndex(i, item)
		}
		pk.Set("allowCredentials", arr)
	}

	getArgs := js.Global().Get("Object").New()
	getArgs.Set("publicKey", pk)

	promise := js.Global().Get("navigator").Get("credentials").Call("get", getArgs)
	cred, err := awaitPromise(ctx, promise)
	if err != nil {
		return nil, err
	}
	if cred.IsNull() || cred.IsUndefined() {
		return nil, errors.New("未获取到 Passkey 凭据")
	}

	respObj := cred.Get("response")
	payload := map[string]any{
		"id":    cred.Get("id").String(),
		"rawId": arrayBufferToBase64URL(cred.Get("rawId")),
		"type":  cred.Get("type").String(),
		"response": map[string]any{
			"authenticatorData": arrayBufferToBase64URL(respObj.Get("authenticatorData")),
			"clientDataJSON":    arrayBufferToBase64URL(respObj.Get("clientDataJSON")),
			"signature":         arrayBufferToBase64URL(respObj.Get("signature")),
		},
	}
	if userHandle := respObj.Get("userHandle"); !userHandle.IsNull() && !userHandle.IsUndefined() {
		if encoded := arrayBufferToBase64URL(userHandle); encoded != "" {
			payload["response"].(map[string]any)["userHandle"] = encoded
		}
	}
	return json.Marshal(payload)
}

func bytesToUint8Array(b []byte) js.Value {
	arr := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(arr, b)
	return arr
}

func arrayBufferToBase64URL(buf js.Value) string {
	if buf.IsNull() || buf.IsUndefined() {
		return ""
	}
	u8 := js.Global().Get("Uint8Array").New(buf)
	n := u8.Get("byteLength").Int()
	if n == 0 {
		return ""
	}
	out := make([]byte, n)
	js.CopyBytesToGo(out, u8)
	return base64.RawURLEncoding.EncodeToString(out)
}

func awaitPromise(ctx context.Context, promise js.Value) (js.Value, error) {
	type result struct {
		val js.Value
		err error
	}
	ch := make(chan result, 1)

	var onFulfilled, onRejected js.Func
	onFulfilled = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer onFulfilled.Release()
		defer onRejected.Release()
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		ch <- result{val: v}
		return nil
	})
	onRejected = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer onFulfilled.Release()
		defer onRejected.Release()
		msg := "Passkey 认证失败"
		if len(args) > 0 {
			if m := args[0].Get("message"); !m.IsUndefined() && !m.IsNull() && m.String() != "" {
				msg = m.String()
			}
		}
		ch <- result{err: errors.New(msg)}
		return nil
	})

	promise.Call("then", onFulfilled, onRejected)

	select {
	case <-ctx.Done():
		return js.Undefined(), ctx.Err()
	case res := <-ch:
		return res.val, res.err
	}
}

func registerPasskeyPlatform(ctx context.Context, optionsJSON json.RawMessage) (json.RawMessage, error) {
	if !isWebAuthnSupportedPlatform() {
		return nil, errors.New("当前浏览器不支持 Passkey")
	}

	var wrapper struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
			RP        struct {
				ID   string `json:"id,omitempty"`
				Name string `json:"name"`
			} `json:"rp"`
			User struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				DisplayName string `json:"displayName"`
			} `json:"user"`
			PubKeyCredParams []struct {
				Type string `json:"type"`
				Alg  int    `json:"alg"`
			} `json:"pubKeyCredParams"`
			Timeout int `json:"timeout,omitempty"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(optionsJSON, &wrapper); err != nil {
		return nil, fmt.Errorf("解析 Passkey 注册参数失败: %w", err)
	}
	if wrapper.PublicKey.Challenge == "" {
		if err := json.Unmarshal(optionsJSON, &wrapper.PublicKey); err != nil {
			return nil, fmt.Errorf("解析 Passkey 注册参数失败: %w", err)
		}
	}

	chalBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(wrapper.PublicKey.Challenge, "="))
	if err != nil {
		return nil, fmt.Errorf("解码 challenge 失败: %w", err)
	}
	userIDBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(wrapper.PublicKey.User.ID, "="))
	if err != nil {
		userIDBytes = []byte(wrapper.PublicKey.User.ID)
	}

	pk := js.Global().Get("Object").New()
	pk.Set("challenge", bytesToUint8Array(chalBytes))
	rp := js.Global().Get("Object").New()
	rp.Set("name", wrapper.PublicKey.RP.Name)
	if wrapper.PublicKey.RP.ID != "" {
		rp.Set("id", wrapper.PublicKey.RP.ID)
	}
	pk.Set("rp", rp)

	u := js.Global().Get("Object").New()
	u.Set("id", bytesToUint8Array(userIDBytes))
	u.Set("name", wrapper.PublicKey.User.Name)
	u.Set("displayName", wrapper.PublicKey.User.DisplayName)
	pk.Set("user", u)

	params := js.Global().Get("Array").New(len(wrapper.PublicKey.PubKeyCredParams))
	for i, p := range wrapper.PublicKey.PubKeyCredParams {
		obj := js.Global().Get("Object").New()
		obj.Set("type", p.Type)
		obj.Set("alg", p.Alg)
		params.SetIndex(i, obj)
	}
	pk.Set("pubKeyCredParams", params)
	if wrapper.PublicKey.Timeout > 0 {
		pk.Set("timeout", wrapper.PublicKey.Timeout)
	}

	createArgs := js.Global().Get("Object").New()
	createArgs.Set("publicKey", pk)
	cred, err := awaitPromise(ctx, js.Global().Get("navigator").Get("credentials").Call("create", createArgs))
	if err != nil {
		return nil, err
	}
	respObj := cred.Get("response")
	payload := map[string]any{
		"id":    cred.Get("id").String(),
		"rawId": arrayBufferToBase64URL(cred.Get("rawId")),
		"type":  cred.Get("type").String(),
		"response": map[string]any{
			"attestationObject": arrayBufferToBase64URL(respObj.Get("attestationObject")),
			"clientDataJSON":    arrayBufferToBase64URL(respObj.Get("clientDataJSON")),
		},
	}
	return json.Marshal(payload)
}
