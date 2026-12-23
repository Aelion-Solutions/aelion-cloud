package profile

import (
	"bytes"
	"testing"
)

func TestEncodeReadVarInt(t *testing.T) {
	t.Parallel()
	cases := []int32{0, 1, 127, 128, 255, 300, -1}
	for _, want := range cases {
		buf := encodeVarInt(want)
		got, err := readVarInt(bytes.NewReader(buf))
		if err != nil {
			t.Fatalf("readVarInt(%d): %v", want, err)
		}
		if got != want {
			t.Fatalf("varint round-trip %d: got %d", want, got)
		}
	}
}

func TestParseStatusPlayers(t *testing.T) {
	t.Parallel()
	online, max, err := parseStatusPlayers(`{"players":{"online":7,"max":20},"description":{"text":"hi"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if online != 7 || max != 20 {
		t.Fatalf("got online=%d max=%d", online, max)
	}
}

func TestBuildStatusResponseRoundTrip(t *testing.T) {
	t.Parallel()
	jsonStr := `{"players":{"online":3,"max":10}}`
	payload := appendString(nil, jsonStr)
	packet := appendPacket(0, payload)

	packetID, rest, err := readPacket(bytes.NewReader(packet))
	if err != nil {
		t.Fatal(err)
	}
	if packetID != 0 {
		t.Fatalf("packet id %d", packetID)
	}
	online, max, err := parseStatusResponsePayload(rest)
	if err != nil {
		t.Fatal(err)
	}
	if online != 3 || max != 10 {
		t.Fatalf("got online=%d max=%d", online, max)
	}
}
