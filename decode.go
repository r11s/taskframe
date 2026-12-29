// decode.go: the output of a task as text. Most programs write UTF-8. The programs of Windows (cmd, ping, ...)
// write in the code page 850 of the console: those bytes are not valid UTF-8, so they are read as code page 850.
// Elsewhere such bytes are read as Latin-1. A character may be cut in two by the end of a read: the start waits.

package main

import "unicode/utf8"

// cp850 is the upper half (0x80-0xFF) of code page 850.
var cp850 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜø£Ø×ƒáíóúñÑªº¿®¬½¼¡«»░▒▓│┤ÁÂÀ©╣║╗╝¢¥┐└┴┬├─┼ãÃ╚╔╩╦╠═╬¤ðÐÊËÈıÍÎÏ┘┌█▄¦Ì▀ÓßÔÒõÕµþÞÚÛÙýÝ¯´\u00ad±‗¾¶§÷¸°¨·¹³²■\u00a0")

type decoder struct {
	oem   bool // invalid bytes are code page 850, not Latin-1
	carry []byte
}

// write turns the next bytes into text.
func (d *decoder) write(b []byte) string {
	data := append(d.carry, b...)
	d.carry = nil
	// A character that is not finished stays for the next call.
	for cut := 1; cut < utf8.UTFMax && cut <= len(data); cut++ {
		tail := data[len(data)-cut:]
		if tail[0] >= 0xC0 && !utf8.FullRune(tail) {
			d.carry = append([]byte(nil), tail...)
			data = data[:len(data)-cut]
			break
		}
	}
	return d.text(data)
}

// finish gives what is left at the end.
func (d *decoder) finish() string {
	rest := d.carry
	d.carry = nil
	return d.text(rest)
}

func (d *decoder) text(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	out := make([]rune, 0, len(data))
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size <= 1 {
			c := data[0]
			switch {
			case c < 0x80:
				out = append(out, rune(c))
			case d.oem:
				out = append(out, cp850[c-0x80])
			default:
				out = append(out, rune(c))
			}
			data = data[1:]
			continue
		}
		out = append(out, r)
		data = data[size:]
	}
	return string(out)
}
