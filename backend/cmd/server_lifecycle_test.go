package cmd

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeHTTPUntilShutdownDrainsInFlightRequest(t *testing.T) {
	t.Parallel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		close(requestStarted)
		<-releaseRequest
		_, _ = writer.Write([]byte("ok"))
	})}
	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- serveHTTPUntilShutdown(ctx, server, listener, 3*time.Second)
	}()

	responseDone := make(chan error, 1)
	go func() {
		response, err := http.Get("http://" + listener.Addr().String())
		if err != nil {
			responseDone <- err
			return
		}
		defer response.Body.Close()
		_, err = io.ReadAll(response.Body)
		responseDone <- err
	}()

	select {
	case <-requestStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not reach the HTTP server")
	}
	cancel()
	select {
	case err := <-serveDone:
		t.Fatalf("server returned before in-flight request drained: %v", err)
	case <-time.After(150 * time.Millisecond):
	}

	close(releaseRequest)
	select {
	case err := <-responseDone:
		if err != nil {
			t.Fatalf("in-flight request failed during shutdown: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight request did not finish")
	}
	select {
	case err := <-serveDone:
		if err != nil {
			t.Fatalf("serveHTTPUntilShutdown() error = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP server did not finish graceful shutdown")
	}
}
