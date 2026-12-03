package auction

import (
	"encoding/binary"
	"encoding/hex"
	"net"
	"testing"
	"time"

	marketproto "robot/internal/protocol/market"
)

func TestReadDirectRegisterAuctionID(t *testing.T) {
	raw, err := hex.DecodeString("130b3600000000000000c700000000000000e24c5d05001500000000000000e24c5d05ffffffff91d22800000100000000000000000013041c00000000000000c800000000000000e24c5d05e24c5d050100")
	if err != nil {
		t.Fatal(err)
	}
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		_, _ = server.Write(raw)
	}()

	var result MarketDirectAuctionResult
	if err := readDirectAuctionPackets(client, time.Now().Add(time.Second), &result, marketproto.DirectResultRegisterItemAG); err != nil {
		t.Fatal(err)
	}
	if result.AuctionID != 21 {
		t.Fatalf("auction id = %d, want 21", result.AuctionID)
	}
	if result.ResultOK == nil || !*result.ResultOK {
		t.Fatalf("result ok = %#v", result.ResultOK)
	}
}

func TestReadDirectRegisterAuctionIDForAuctionService(t *testing.T) {
	raw, err := hex.DecodeString("010b3700000000000000421f000000000000814a5d05000000000000000000814a5d05672d6339cb65000000f40100000000f40100000001041c00000000000000431f000000000000814a5d05814a5d050100")
	if err != nil {
		t.Fatal(err)
	}
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		_, _ = server.Write(raw)
	}()

	var result MarketDirectAuctionResult
	if err := readDirectAuctionPackets(client, time.Now().Add(time.Second), &result, marketproto.DirectResultRegisterItemAG); err != nil {
		t.Fatal(err)
	}
	// This older notification has no listing ID. Its leading 8002 is the
	// response sequence, followed by sequence 8003 in the acknowledgement.
	if result.AuctionID != 0 {
		t.Fatalf("auction id = %d, want 0 (sequence is not a listing)", result.AuctionID)
	}
	if result.ResultOK == nil || !*result.ResultOK {
		t.Fatalf("result ok = %#v", result.ResultOK)
	}
}

func TestReadDirectAuctionListingIDMatchesCapturedDatabaseRow(t *testing.T) {
	// Real Linux single-item registration: sequence 3/4, owner 90000001,
	// listing 1, item 3036, quantity 2000. Independently read auction_main
	// contained auction_id=1; using the sequence incorrectly reported 3.
	raw, err := hex.DecodeString("010b37000000000000000300000000000000814a5d05000100000000000000814a5d05ffffffffdc0b000000d00700000000d00700000001041c000000000000000400000000000000814a5d05814a5d050100")
	if err != nil {
		t.Fatal(err)
	}
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		_, _ = server.Write(raw)
	}()
	var result MarketDirectAuctionResult
	if err := readDirectAuctionPackets(client, time.Now().Add(time.Second), &result, marketproto.DirectResultRegisterItemAG); err != nil {
		t.Fatal(err)
	}
	if result.AuctionID != 1 || result.ResultOK == nil || !*result.ResultOK {
		t.Fatalf("captured registration = %#v, want confirmed listing 1", result)
	}
	var truncated MarketDirectAuctionResult
	parseDirectResult(raw[:30], &truncated)
	if truncated.AuctionID != 0 {
		t.Fatalf("truncated listing used sequence as auction id: %d", truncated.AuctionID)
	}
}

func TestReadDirectAuctionPacketsRejectsOversizedFrame(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		header := make([]byte, marketproto.DirectPacketHeaderSize)
		binary.LittleEndian.PutUint32(header[2:6], maxDirectAuctionPacketSize+1)
		_, _ = server.Write(header)
	}()

	var result MarketDirectAuctionResult
	if err := readDirectAuctionPackets(client, time.Now().Add(time.Second), &result, marketproto.DirectResultRegisterItemAG); err == nil {
		t.Fatal("oversized direct auction frame unexpectedly accepted")
	}
}

func TestReadDirectAuctionPacketsRejectsOversizedAggregateResponse(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		packet := make([]byte, marketproto.DirectPacketHeaderSize)
		packet[1] = 1
		binary.LittleEndian.PutUint32(packet[2:6], uint32(len(packet)))
		_, _ = server.Write(packet)
	}()

	result := MarketDirectAuctionResult{Packets: []MarketDirectAuctionPacket{{
		PacketID: 2,
		Size:     uint32(maxDirectAuctionResponseBytes - 1),
	}}}
	if err := readDirectAuctionPackets(client, time.Now().Add(time.Second), &result, 0xff); err == nil {
		t.Fatal("oversized aggregate direct auction response unexpectedly accepted")
	}
}

func TestBuildDirectRegisterPacketPreservesEquipFields(t *testing.T) {
	packet, err := buildDirectRegisterPacket(MarketDirectRegisterItemRequest{
		CID:            90000001,
		OwnerID:        90000001,
		ItemID:         10068,
		CountOrAddInfo: 0,
		ItemAttr:       12,
		Endurance:      345,
		HasEndurance:   true,
		ExtraAddInfo:   6,
		StartPrice:     999,
		InstantPrice:   1000,
		UnitPrice:      123,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := packet[0x35]; got != 12 {
		t.Fatalf("item attr = %d, want 12", got)
	}
	if got := binary.LittleEndian.Uint16(packet[0x3a:0x3c]); got != 345 {
		t.Fatalf("endurance = %d, want 345", got)
	}
	if got := int32(binary.LittleEndian.Uint32(packet[0x3c:0x40])); got != 6 {
		t.Fatalf("extra add info = %d, want 6", got)
	}
	if got := int32(binary.LittleEndian.Uint32(packet[0x95:0x99])); got != 123 {
		t.Fatalf("unit price = %d, want 123", got)
	}
}

func TestBuildDirectRegisterPacketWritesSealFlag(t *testing.T) {
	packet, err := buildDirectRegisterPacket(MarketDirectRegisterItemRequest{
		CID:            90000001,
		OwnerID:        90000001,
		ItemID:         2001,
		CountOrAddInfo: 210000000,
		ItemType:       1,
		StartPrice:     999,
		InstantPrice:   1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := packet[0x30]; got != 1 {
		t.Fatalf("seal flag = %d, want 1", got)
	}
}
