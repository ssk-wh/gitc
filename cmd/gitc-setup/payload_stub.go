//go:build !installer_payload

package main

// embeddedPayload 在普通构建中为空；发布构建通过 installer_payload 标签嵌入。
var embeddedPayload []byte
