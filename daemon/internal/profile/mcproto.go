package profile

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

const maxPacketSize = 1 << 20

func encodeVarInt(value int32) []byte {
	var out []byte
	uvalue := uint32(value)
	for {
		b := byte(uvalue & 0x7F)
		uvalue >>= 7
		if uvalue != 0 {
			b |= 0x80
		}
		out = append(out, b)
		if uvalue == 0 {
			break
		}
	}
	return out
}

func readVarInt(r io.Reader) (int32, error) {
	var numRead int
	var result int32
	for {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		value := b[0]
		result |= int32(value&0x7F) << (7 * numRead)
		numRead++
		if numRead > 5 {
			return 0, fmt.Errorf("varint too big")
		}
		if value&0x80 == 0 {
			break
		}
	}
	return result, nil
}

func appendString(buf []byte, s string) []byte {
	b := []byte(s)
	buf = append(buf, encodeVarInt(int32(len(b)))...)
	return append(buf, b...)
}

func readString(r io.Reader) (string, error) {
	length, err := readVarInt(r)
	if err != nil {
		return "", err
	}
	if length < 0 || length > 32767 {
		return "", fmt.Errorf("invalid string length %d", length)
	}
	b := make([]byte, length)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return string(b), nil
}

func appendPacket(packetID int32, payload []byte) []byte {
	idBytes := encodeVarInt(packetID)
	innerLen := len(idBytes) + len(payload)
	out := append(encodeVarInt(int32(innerLen)), idBytes...)
	return append(out, payload...)
}

func buildHandshake(host string, port uint16) []byte {
	var payload []byte
	payload = append(payload, encodeVarInt(-1)...)
	payload = appendString(payload, host)
	payload = append(payload, byte(port>>8), byte(port&0xFF))
	payload = append(payload, encodeVarInt(1)...)
	return appendPacket(0, payload)
}

func buildStatusRequest() []byte {
	return appendPacket(0, nil)
}

func buildPing(payload int64) []byte {
	p := make([]byte, 8)
	binary.BigEndian.PutUint64(p, uint64(payload))
	return appendPacket(1, p)
}

func readPacket(r io.Reader) (packetID int32, payload []byte, err error) {
	length, err := readVarInt(r)
	if err != nil {
		return 0, nil, err
	}
	if length <= 0 || length > maxPacketSize {
		return 0, nil, fmt.Errorf("invalid packet length %d", length)
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, nil, err
	}
	buf := bytes.NewReader(data)
	packetID, err = readVarInt(buf)
	if err != nil {
		return 0, nil, err
	}
	payload, err = io.ReadAll(buf)
	return packetID, payload, err
}

type statusResponseJSON struct {
	Players struct {
		Online int `json:"online"`
		Max    int `json:"max"`
	} `json:"players"`
}

func parseStatusPlayers(jsonStr string) (online, max int, err error) {
	var resp statusResponseJSON
	if err := json.Unmarshal([]byte(jsonStr), &resp); err != nil {
		return 0, 0, err
	}
	return resp.Players.Online, resp.Players.Max, nil
}

func parseStatusResponsePayload(payload []byte) (online, max int, err error) {
	jsonStr, err := readString(bytes.NewReader(payload))
	if err != nil {
		return 0, 0, err
	}
	return parseStatusPlayers(jsonStr)
}
