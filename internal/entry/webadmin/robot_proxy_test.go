package webadmin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"robot/internal/foundation/config"
)

func TestCallRobotHonorsEncodedTCPRequestLimit(t *testing.T) {
	const limit = 204800
	const command = "systemStatus"
	overhead := len(`<tw><c>systemStatus</c><json>{"probe":""}</json></tw>`)
	payload := strings.Repeat("a", limit-overhead)
	server, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var calls atomic.Int32
	done := make(chan error, 1)
	go func() {
		conn, err := server.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		request := make([]byte, limit)
		if _, err := io.ReadFull(conn, request); err != nil {
			done <- err
			return
		}
		calls.Add(1)
		if !bytes.HasSuffix(request, []byte(`</json></tw>`)) {
			done <- fmt.Errorf("exact-size request frame was truncated")
			return
		}
		_, err = io.WriteString(conn, `<tw><result>{"ok":true}</result></tw>`)
		done <- err
	}()
	raw, err := callRobot(server.Addr().String(), command, map[string]interface{}{"probe": payload}, time.Second, 1024)
	if err != nil || raw != `<tw><result>{"ok":true}</result></tw>` {
		t.Fatalf("request exactly at TCP limit failed: raw=%q err=%v", raw, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("exact request dispatched %d times", calls.Load())
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"one byte over":                payload + "a",
		"JSON escaping expands packet": strings.Repeat("<", limit/6),
	} {
		t.Run(name, func(t *testing.T) {
			// Invalid address proves size validation precedes dialing the backend.
			_, err := callRobot("invalid-address", command, map[string]interface{}{"probe": value}, time.Second, 1024)
			if err == nil || !strings.Contains(err.Error(), "robot request exceeds 204800-byte limit") {
				t.Fatalf("expected explicit request limit error before dial, got %v", err)
			}
		})
	}
}

func TestHandleCallReportsOversizedTCPRequest(t *testing.T) {
	request, err := json.Marshal(callRequest{Command: "systemStatus", Payload: map[string]interface{}{"probe": strings.Repeat("a", 204800)}})
	if err != nil {
		t.Fatal(err)
	}
	s := New(&config.SysConfig{}, "invalid-address", "")
	response := httptest.NewRecorder()
	s.handleCall(response, httptest.NewRequest(http.MethodPost, "/api/call", bytes.NewReader(request)))
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || result.OK || result.Error != "robot request exceeds 204800-byte limit" {
		t.Fatalf("limit failure not preserved in Web response: status=%d body=%s", response.Code, response.Body.Bytes())
	}
}

func TestHandleCallPreservesSlowRobotResultPastHTTPWriteTimeout(t *testing.T) {
	for _, ok := range []bool{true, false} {
		t.Run(fmt.Sprint(ok), func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			var calls atomic.Int32
			backendDone := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					backendDone <- err
					return
				}
				defer conn.Close()
				calls.Add(1)
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				request := make([]byte, 1024)
				_, err = conn.Read(request)
				if err == nil {
					time.Sleep(80 * time.Millisecond)
					_, err = fmt.Fprintf(conn, `<tw><result>{"ok":%t,"error":"restart failed","result":{"synced":2}}</result></tw>`, ok)
				}
				backendDone <- err
			}()
			s := New(&config.SysConfig{}, listener.Addr().String(), "")
			server := httptest.NewUnstartedServer(s.withDiagnostics(http.HandlerFunc(s.handleCall)))
			server.Config.WriteTimeout = 20 * time.Millisecond
			server.Start()
			defer server.Close()
			client := server.Client()
			client.Timeout = 3 * time.Second
			response, err := client.Post(server.URL, "application/json", strings.NewReader(`{"command":"marketSyncItemInfo","payload":{}}`))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			data, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				OK    bool   `json:"ok"`
				Error string `json:"error"`
			}
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatalf("decode result: %v; body=%s", err, data)
			}
			if result.OK != ok || (!ok && result.Error != "restart failed") {
				t.Fatalf("robot result lost: %s", data)
			}
			if err := <-backendDone; err != nil {
				t.Fatal(err)
			}
			if calls.Load() != 1 {
				t.Fatalf("backend executed %d times", calls.Load())
			}
		})
	}
}
