package main

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestClock(t *testing.T) {
	for _, year := range []int{2026, 2037, 2099} {
		p := make([]byte, 48)
		p[0] = 0x24
		p[1] = 2
		nonce := []byte("12345678")
		copy(p[24:], nonce)
		want := time.Date(year, 1, 1, 0, 0, 0, 500000000, time.UTC)
		binary.BigEndian.PutUint32(p[40:], uint32(want.Unix()+2208988800))
		p[44] = 128
		if got, e := decode(p, nonce); e != nil || !got.Equal(want) {
			t.Fatal(got, e)
		}
		for _, i := range []int{0, 1, 24} {
			v := p[i]
			p[i] = 0
			if _, e := decode(p, nonce); e == nil {
				t.Fatal(i)
			}
			p[i] = v
		}
	}
}
func TestConsensus(t *testing.T) {
	if _, e := consensus([]time.Duration{time.Hour, 0}); e == nil {
		t.Fatal("disagreement")
	}
	if _, e := consensus([]time.Duration{0}); e == nil {
		t.Fatal("single response")
	}
	if d, e := consensus([]time.Duration{time.Hour, 0, 2 * time.Millisecond}); e != nil || d != time.Millisecond {
		t.Fatal(d, e)
	}
}
