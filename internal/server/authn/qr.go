package authn

import (
	"encoding/base64"

	qrcode "github.com/skip2/go-qrcode"
)

// QRDataURL renders content as a PNG QR code and returns it as a data URL.
// A non-positive size defaults to 240 pixels.
func QRDataURL(content string, size int) string {
	if size <= 0 {
		size = 240
	}
	png, err := qrcode.Encode(content, qrcode.Medium, size)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

// TOTPQRDataURL renders a TOTP provisioning URI as a 240px QR data URL.
func TOTPQRDataURL(uri string) string {
	return QRDataURL(uri, 240)
}
