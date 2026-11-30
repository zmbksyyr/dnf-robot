package auctionapp

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"robot/internal/capability/marketapp"
	marketproto "robot/internal/protocol/market"
)

func TestExecutorDoesNotRepeatWriteAfterLostReply(t *testing.T) {
	for _, market := range []string{"auction", "cera"} {
		for _, operation := range []string{"register", "collect"} {
			t.Run(market+"/"+operation, func(t *testing.T) {
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer listener.Close()
				var writes atomic.Int32
				var connections atomic.Int32
				go func() {
					for {
						conn, err := listener.Accept()
						if err != nil {
							return
						}
						connections.Add(1)
						go func() {
							defer conn.Close()
							_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
							for {
								header := make([]byte, marketproto.DirectPacketHeaderSize)
								if _, err := io.ReadFull(conn, header); err != nil {
									return
								}
								size := binary.LittleEndian.Uint32(header[2:6])
								if size < uint32(len(header)) || size > 1024 {
									return
								}
								if _, err := io.CopyN(io.Discard, conn, int64(size)-int64(len(header))); err != nil {
									return
								}
								category := marketproto.DirectResultCategoryAG
								if market == "cera" {
									category = marketproto.DirectResultCategoryPG
								}
								var reply []byte
								if header[1] == marketproto.DirectPacketRegisterService {
									reply = make([]byte, 18)
								} else {
									// The service receives the first write, then its reply is lost.
									if writes.Add(1) == 1 {
										return
									}
									if operation == "collect" {
										reply = make([]byte, 32)
										reply[1], reply[30] = marketproto.DirectResultBiddingAG, 1
									} else {
										reply = make([]byte, 28)
										reply[1], reply[26] = marketproto.DirectResultRegisterItemAG, 1
									}
								}
								reply[0] = category
								binary.LittleEndian.PutUint32(reply[2:6], uint32(len(reply)))
								if _, err := conn.Write(reply); err != nil {
									return
								}
							}
						}()
					}
				}()
				port := listener.Addr().(*net.TCPAddr).Port
				executor := Factory{}.NewActionExecutor(marketapp.Config{
					AuctionHost: "127.0.0.1", AuctionPort: port,
					CeraHost: "127.0.0.1", CeraPort: port,
				})
				defer executor.Close()
				action := marketapp.Action{Market: market, Operation: operation, OwnerID: 1,
					ItemID: 3037, CountAddInfo: 1, StartPrice: -1, InstantPrice: 100, AuctionID: 1}
				if _, err := executor.Execute(context.Background(), action); err == nil {
					t.Fatal("lost reply must return an error without repeating the write")
				}
				if got := writes.Load(); got != 1 {
					t.Fatalf("writes after lost reply = %d, want 1", got)
				}
				result, err := executor.Execute(context.Background(), action)
				if err != nil || result.ResultOK == nil || !*result.ResultOK {
					t.Fatalf("next explicit action did not reconnect: result=%+v err=%v", result, err)
				}
				if writes.Load() != 2 || connections.Load() != 2 {
					t.Fatalf("next action writes=%d connections=%d, want 2 each", writes.Load(), connections.Load())
				}
			})
		}
	}
}
