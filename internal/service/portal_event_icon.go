package service

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
)

const eventIconEdge = 20
const eventIconMaxBytes = 32 * 1024

func cleanEventIcon(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	buf, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(buf) == 0 || len(buf) > eventIconMaxBytes {
		return nil, errEventIcon
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(buf))
	if err != nil || cfg.Width != eventIconEdge || cfg.Height != eventIconEdge {
		return nil, errEventIcon
	}
	if _, err := png.Decode(bytes.NewReader(buf)); err != nil {
		return nil, errEventIcon
	}
	return buf, nil
}

func encodeIcon(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(raw)
}
