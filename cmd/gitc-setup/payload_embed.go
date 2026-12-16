//go:build installer_payload

package main

import _ "embed"

//go:embed payload/gitc.exe.gz
var embeddedPayload []byte
