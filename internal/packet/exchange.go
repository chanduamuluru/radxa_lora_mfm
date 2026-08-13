package packet

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"time"
)

const binaryVersion2 = 2

// Exchange is one Modbus request plus its full RTU response, sent as one LoRa frame.
type Exchange struct {
	SiteID    string
	Seq       uint32
	Timestamp int64
	Slave     byte
	Func      byte
	Addr      uint16
	Count     uint16
	Req       []byte
	Resp      []byte
}

func NewExchange(siteID string, seq uint32, slave, fn byte, addr, count uint16, req, resp []byte) Exchange {
	return Exchange{
		SiteID:    siteID,
		Seq:       seq,
		Timestamp: time.Now().Unix(),
		Slave:     slave,
		Func:      fn,
		Addr:      addr,
		Count:     count,
		Req:       append([]byte(nil), req...),
		Resp:      append([]byte(nil), resp...),
	}
}

// EncodeExchange packs the full response so nothing is truncated.
// Layout (little endian):
//
//	magic[4] ver=2[1] seq[4] unix[4] sidLen[1] sid
//	slave[1] func[1] addr[2] count[2]
//	reqLen[1] req  respLen[1] resp
func EncodeExchange(e Exchange) ([]byte, error) {
	if len(e.SiteID) > 255 || len(e.Req) > 255 || len(e.Resp) > 255 {
		return nil, fmt.Errorf("field too long for LoRa frame")
	}
	buf := bytes.NewBuffer(make([]byte, 0, 32+len(e.Req)+len(e.Resp)))
	buf.WriteString(binaryMagic)
	buf.WriteByte(binaryVersion2)
	_ = binary.Write(buf, binary.LittleEndian, e.Seq)
	_ = binary.Write(buf, binary.LittleEndian, uint32(e.Timestamp))
	buf.WriteByte(byte(len(e.SiteID)))
	buf.WriteString(e.SiteID)
	buf.WriteByte(e.Slave)
	buf.WriteByte(e.Func)
	_ = binary.Write(buf, binary.LittleEndian, e.Addr)
	_ = binary.Write(buf, binary.LittleEndian, e.Count)
	buf.WriteByte(byte(len(e.Req)))
	buf.Write(e.Req)
	buf.WriteByte(byte(len(e.Resp)))
	buf.Write(e.Resp)
	out := buf.Bytes()
	if len(out) > maxLoRaBytes {
		return nil, fmt.Errorf("exchange %d bytes exceeds LoRa limit %d", len(out), maxLoRaBytes)
	}
	return out, nil
}

func DecodeExchange(raw []byte) (Exchange, error) {
	if len(raw) < 16 || string(raw[:4]) != binaryMagic || raw[4] != binaryVersion2 {
		return Exchange{}, fmt.Errorf("not a v2 exchange")
	}
	off := 5
	seq := binary.LittleEndian.Uint32(raw[off:])
	off += 4
	ts := binary.LittleEndian.Uint32(raw[off:])
	off += 4
	if off >= len(raw) {
		return Exchange{}, fmt.Errorf("truncated")
	}
	sidLen := int(raw[off])
	off++
	if off+sidLen+8 > len(raw) {
		return Exchange{}, fmt.Errorf("truncated site")
	}
	sid := string(raw[off : off+sidLen])
	off += sidLen
	slave := raw[off]
	fn := raw[off+1]
	off += 2
	addr := binary.LittleEndian.Uint16(raw[off:])
	off += 2
	count := binary.LittleEndian.Uint16(raw[off:])
	off += 2
	reqLen := int(raw[off])
	off++
	if off+reqLen+1 > len(raw) {
		return Exchange{}, fmt.Errorf("truncated req")
	}
	req := append([]byte(nil), raw[off:off+reqLen]...)
	off += reqLen
	respLen := int(raw[off])
	off++
	if off+respLen > len(raw) {
		return Exchange{}, fmt.Errorf("truncated resp")
	}
	resp := append([]byte(nil), raw[off:off+respLen]...)
	return Exchange{
		SiteID:    sid,
		Seq:       seq,
		Timestamp: int64(ts),
		Slave:     slave,
		Func:      fn,
		Addr:      addr,
		Count:     count,
		Req:       req,
		Resp:      resp,
	}, nil
}

func (e Exchange) String() string {
	return fmt.Sprintf("sid=%s seq=%d slave=%d fc=%02X addr=%d cnt=%d req=%s resp=%s",
		e.SiteID, e.Seq, e.Slave, e.Func, e.Addr, e.Count,
		hex.EncodeToString(e.Req), hex.EncodeToString(e.Resp))
}

func Decode(raw []byte) (Reading, error) {
	if len(raw) >= 5 && string(raw[:4]) == binaryMagic {
		switch raw[4] {
		case binaryVersion2:
			return Reading{}, fmt.Errorf("v2 exchange frame; use DecodeExchange")
		case binaryVersion:
			return DecodeBinary(raw)
		}
	}
	return DecodeJSON(raw)
}
