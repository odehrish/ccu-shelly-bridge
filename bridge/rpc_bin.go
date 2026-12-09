//go:build !hcu

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net"
	"sort"
	"time"
)

// BIN-RPC: das schnelle Binaerprotokoll der Zentrale (Rueckmeldungen an ReGaHss).

func binString(buf *bytes.Buffer, s string) {
	b := toLatin1(s)
	binary.Write(buf, binary.BigEndian, int32(len(b)))
	buf.Write(b)
}

func binEncode(buf *bytes.Buffer, v any) {
	be := func(x any) { binary.Write(buf, binary.BigEndian, x) }
	switch x := v.(type) {
	case nil:
		be(int32(3))
		binString(buf, "")
	case bool:
		be(int32(2))
		if x {
			buf.WriteByte(1)
		} else {
			buf.WriteByte(0)
		}
	case int:
		be(int32(1))
		be(int32(x))
	case int64:
		be(int32(1))
		be(int32(x))
	case float64:
		be(int32(4))
		var man, exp int32
		if x != 0 && !math.IsNaN(x) && !math.IsInf(x, 0) {
			e := math.Floor(math.Log2(math.Abs(x))) + 1
			exp = int32(e)
			man = int32(math.Floor(x * math.Pow(2, -e) * (1 << 30)))
		}
		be(man)
		be(exp)
	case string:
		be(int32(3))
		binString(buf, x)
	case []any:
		be(int32(0x100))
		be(int32(len(x)))
		for _, e := range x {
			binEncode(buf, e)
		}
	case []string:
		be(int32(0x100))
		be(int32(len(x)))
		for _, e := range x {
			binEncode(buf, e)
		}
	case []map[string]any:
		be(int32(0x100))
		be(int32(len(x)))
		for _, e := range x {
			binEncode(buf, e)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		be(int32(0x101))
		be(int32(len(x)))
		for _, k := range keys {
			binString(buf, k)
			binEncode(buf, x[k])
		}
	default:
		be(int32(3))
		binString(buf, fmt.Sprint(x))
	}
}

func binDecode(r *bytes.Reader) (any, error) {
	var t int32
	if err := binary.Read(r, binary.BigEndian, &t); err != nil {
		return nil, err
	}
	readInt := func() int32 { var n int32; binary.Read(r, binary.BigEndian, &n); return n }
	readStr := func() string {
		n := readInt()
		if n <= 0 {
			return ""
		}
		b := make([]byte, n)
		io.ReadFull(r, b)
		return fromLatin1(b)
	}
	switch t {
	case 1:
		return int(readInt()), nil
	case 2:
		b, _ := r.ReadByte()
		return b == 1, nil
	case 3:
		return readStr(), nil
	case 4:
		man := readInt()
		exp := readInt()
		return float64(man) / (1 << 30) * math.Pow(2, float64(exp)), nil
	case 0x100:
		n := int(readInt())
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			v, err := binDecode(r)
			if err != nil {
				return out, err
			}
			out = append(out, v)
		}
		return out, nil
	case 0x101:
		n := int(readInt())
		out := map[string]any{}
		for i := 0; i < n; i++ {
			k := readStr()
			v, err := binDecode(r)
			if err != nil {
				return out, err
			}
			out[k] = v
		}
		return out, nil
	}
	return nil, fmt.Errorf("BIN-RPC: unbekannter Typ %#x", t)
}

func binCall(hostport, method string, params ...any) (any, error) {
	var body bytes.Buffer
	binString(&body, method)
	binary.Write(&body, binary.BigEndian, int32(len(params)))
	for _, p := range params {
		binEncode(&body, p)
	}
	var msg bytes.Buffer
	msg.WriteString("Bin\x00")
	binary.Write(&msg, binary.BigEndian, int32(body.Len()))
	msg.Write(body.Bytes())

	conn, err := net.DialTimeout("tcp", hostport, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	if _, err := conn.Write(msg.Bytes()); err != nil {
		return nil, err
	}
	hdr := make([]byte, 8)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[4:8])
	data := make([]byte, n)
	if _, err := io.ReadFull(conn, data); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	v, err := binDecode(bytes.NewReader(data))
	if hdr[3] == 0xff {
		return nil, fmt.Errorf("BIN-RPC fault: %v", v)
	}
	return v, err
}
